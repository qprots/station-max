import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothDevice;
import android.bluetooth.BluetoothGatt;
import android.bluetooth.BluetoothGattCallback;
import android.bluetooth.BluetoothGattCharacteristic;
import android.bluetooth.BluetoothGattDescriptor;
import android.bluetooth.BluetoothGattService;
import android.bluetooth.le.BluetoothLeScanner;
import android.bluetooth.le.ScanCallback;
import android.bluetooth.le.ScanFilter;
import android.bluetooth.le.ScanRecord;
import android.bluetooth.le.ScanResult;
import android.bluetooth.le.ScanSettings;
import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelUuid;
import android.os.SystemClock;
import android.view.InputDevice;
import android.view.KeyEvent;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import org.json.JSONObject;

public class BleHidDaemon {
    static final String HID_UUID = "00001812-0000-1000-8000-00805f9b34fb";
    static final String CCD_UUID = "00002902-0000-1000-8000-00805f9b34fb";
    static final String BATTERY_CHAR_UUID = "00002a19-0000-1000-8000-00805f9b34fb";
    static final String MAP_PATH = "/data/adb/blehid-map.json";
    static final String STATE_PATH = "/data/adb/blehid.state";
    static final String BATTERY_PATH = "/data/adb/blehid.battery";
    static BluetoothLeScanner scanner;
    static ScanCallback scanCb;
    static Handler main;
    static Context ctx;
    static BluetoothGatt gatt;
    static BluetoothDevice device;
    static boolean scanning = false;
    static boolean connecting = false;
    static List<BluetoothGattCharacteristic> queue = new ArrayList<BluetoothGattCharacteristic>();
    static int qi = 0;
    static int subsGen = 0;
    static long lastKeyAt = 0;
    static int lastUsage = -1;
    static long lastVolAt = 0;
    static int lastVolUsage = 0;
    static Map<Integer, Integer> mapping = new HashMap<Integer, Integer>();
    static long mapMtime = -1;
    static Object inputManager;
    static Method injectInputEvent;
    static long scanStartedAt = 0;
    static final long SCAN_REFRESH_MS = 60000;
    static BluetoothGattCharacteristic batteryChar = null;
    static boolean batteryWantNotify = false;
    static boolean batteryCccdPending = false;

    static void log(String s) { System.out.println(s); }

    static synchronized void writeState(String s) {
        try {
            FileOutputStream out = new FileOutputStream(STATE_PATH);
            out.write(s.getBytes("UTF-8"));
            out.write('\n');
            out.close();
        } catch (Throwable ignored) {}
    }

    static synchronized void updateBattery(byte[] value) {
        if (value == null || value.length < 1) return;
        int pct = value[0] & 0xff;
        if (pct > 100) pct = 100;
        log("BATTERY " + pct + "%");
        try {
            File tmp = new File(BATTERY_PATH + ".tmp");
            FileOutputStream out = new FileOutputStream(tmp);
            out.write((pct + "\n").getBytes("UTF-8"));
            out.close();
            File dst = new File(BATTERY_PATH);
            if (!tmp.renameTo(dst)) {
                FileOutputStream out2 = new FileOutputStream(dst);
                out2.write((pct + "\n").getBytes("UTF-8"));
                out2.close();
                tmp.delete();
            }
        } catch (Throwable t) {
            log("BATTERY_WRITE_ERR " + t);
        }
    }

    static void enableBatteryNotify() {
        if (gatt == null || batteryChar == null) return;
        int props = batteryChar.getProperties();
        boolean notify = (props & 0x10) != 0;
        boolean indicate = (props & 0x20) != 0;
        if (!notify && !indicate) return;
        BluetoothGattDescriptor d = batteryChar.getDescriptor(java.util.UUID.fromString(CCD_UUID));
        if (d == null) {
            log("BATTERY_NO_CCCD");
            return;
        }
        boolean ok1 = gatt.setCharacteristicNotification(batteryChar, true);
        d.setValue(new byte[]{(byte) (indicate && !notify ? 0x02 : 0x01), 0x00});
        batteryCccdPending = true;
        boolean ok2 = gatt.writeDescriptor(d);
        log("BATTERY_NOTIFY set=" + ok1 + " write=" + ok2 + " indicate=" + indicate);
        if (!ok2) batteryCccdPending = false;
    }

    static void startBatteryRead() {
        if (gatt == null || batteryChar == null) {
            log("BATTERY unavailable (no 2A19 characteristic)");
            return;
        }
        int props = batteryChar.getProperties();
        batteryWantNotify = ((props & 0x10) != 0) || ((props & 0x20) != 0);
        if ((props & 0x02) != 0) {
            boolean ok = gatt.readCharacteristic(batteryChar);
            log("BATTERY_READ request=" + ok + " props=" + props);
            if (ok) return;
        }
        if (batteryWantNotify) enableBatteryNotify();
    }

    static void initDefaultMapping() {
        mapping = new HashMap<Integer, Integer>();
        mapping.put(0x0041, 23);  // OK / MenuPick -> DPAD_CENTER
        mapping.put(0x0042, 19);  // Up
        mapping.put(0x0043, 20);  // Down
        mapping.put(0x0044, 21);  // Left
        mapping.put(0x0045, 22);  // Right
        mapping.put(0x0224, 4);   // Back
        mapping.put(0x0223, 3);   // Home
        mapping.put(0x0196, 82);  // Menu / browser button
        mapping.put(0x00e9, 24);  // Volume Up
        mapping.put(0x00ea, 25);  // Volume Down
        mapping.put(0x00e2, 164); // Mute
        mapping.put(0x00cf, 231); // Voice Assist
        mapping.put(0x00cd, 85);  // Play/Pause
        mapping.put(0x00b5, 87);  // Next
        mapping.put(0x00b6, 88);  // Previous
        mapping.put(0x00b7, 86);  // Stop
        mapping.put(0x00b0, 126); // Play
        mapping.put(0x00b1, 127); // Pause
        mapping.put(0x0030, 26);  // Power
        mapping.put(0x008e, 0);
        mapping.put(0x019c, 0);
        mapping.put(0x019e, 0);
        mapping.put(0x019f, 0);
    }

    static String readFileText(File f) throws Exception {
        FileInputStream in = new FileInputStream(f);
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        try {
            while ((n = in.read(buf)) > 0) bos.write(buf, 0, n);
        } finally { in.close(); }
        return new String(bos.toByteArray(), "UTF-8");
    }

    static void loadMapping() {
        initDefaultMapping();
        File f = new File(MAP_PATH);
        if (f.exists()) {
            try {
                JSONObject o = new JSONObject(readFileText(f));
                Iterator<String> it = o.keys();
                int count = 0;
                while (it.hasNext()) {
                    String k = it.next();
                    try {
                        long u = Long.decode(k.trim()).longValue();
                        int v = o.optInt(k, 0);
                        if (u >= 0 && u <= 0xFFFF && v >= 0 && v <= 400) {
                            mapping.put((int) u, v);
                            count++;
                        }
                    } catch (Throwable ignored) {}
                }
                log("MAPPING_LOADED entries=" + count + " total=" + mapping.size());
            } catch (Throwable t) {
                log("MAPPING_ERR " + t);
            }
        } else {
            log("MAPPING_DEFAULTS total=" + mapping.size());
        }
        mapMtime = f.exists() ? f.lastModified() : 0;
    }

    static void checkMappingReload() {
        File f = new File(MAP_PATH);
        long m = f.exists() ? f.lastModified() : 0;
        if (m != mapMtime) {
            loadMapping();
        }
        main.postDelayed(new Runnable() { public void run() { checkMappingReload(); } }, 2000);
    }

    static int keycodeForUsage(int u) {
        Integer v = mapping.get(u);
        return v == null ? -1 : v.intValue();
    }

    static void initInjector() {
        try {
            Class<?> im = Class.forName("android.hardware.input.InputManager");
            Object mgr = im.getMethod("getInstance").invoke(null);
            Method inject = null;
            for (Method m : im.getMethods()) {
                if (m.getName().equals("injectInputEvent")) {
                    Class<?>[] pt = m.getParameterTypes();
                    if (pt.length == 2 && pt[0].getName().equals("android.view.InputEvent")) {
                        inject = m;
                        break;
                    }
                }
            }
            if (mgr == null || inject == null) throw new RuntimeException("InputManager unavailable");
            inputManager = mgr;
            injectInputEvent = inject;
            log("INJECTOR_READY");
        } catch (Throwable t) {
            log("INJECTOR_ERR " + t);
        }
    }

    static String hex(byte[] b) {
        if (b == null) return "";
        StringBuilder sb = new StringBuilder();
        for (byte x : b) sb.append(String.format("%02x", x & 0xff));
        return sb.toString();
    }

    static int u16le(byte[] b) {
        if (b == null || b.length < 2) return 0;
        return (b[0] & 0xff) | ((b[1] & 0xff) << 8);
    }

    static void injectKey(final int code, final int usage) {
        long now = System.currentTimeMillis();
        if (usage == lastUsage && now - lastKeyAt < 80) return;
        lastUsage = usage;
        lastKeyAt = now;
        int steps = 1;
        if (code == 24 || code == 25) { // VOLUME_UP / VOLUME_DOWN
            if (usage != lastVolUsage || now - lastVolAt > 220) steps = 5;
            lastVolAt = now;
            lastVolUsage = usage;
        }
        log("KEY usage=0x" + Integer.toHexString(usage) + " code=" + code + " steps=" + steps);
        if (injectInputEvent != null && inputManager != null) {
            try {
                for (int i = 0; i < steps; i++) {
                    long t = SystemClock.uptimeMillis();
                    KeyEvent down = new KeyEvent(t, t, KeyEvent.ACTION_DOWN, code, 0, 0, -1, 0, 0, InputDevice.SOURCE_KEYBOARD);
                    KeyEvent up = new KeyEvent(t, t, KeyEvent.ACTION_UP, code, 0, 0, -1, 0, 0, InputDevice.SOURCE_KEYBOARD);
                    injectInputEvent.invoke(inputManager, down, 1);
                    injectInputEvent.invoke(inputManager, up, 1);
                    if (steps > 1) {
                        try { Thread.sleep(10); } catch (Throwable ignored) {}
                    }
                }
                return;
            } catch (Throwable t) {
                log("INJECT_ERR " + t);
            }
        }
        try {
            for (int i = 0; i < steps; i++) {
                new ProcessBuilder("/system/bin/input", "keyevent", String.valueOf(code)).start();
            }
        } catch (Throwable t) { log("INJECT_EXEC_ERR " + t); }
    }

    static void stopScan() {
        if (!scanning) return;
        scanning = false;
        try { if (scanner != null && scanCb != null) scanner.stopScan(scanCb); } catch (Throwable ignored) {}
    }

    static void startScan() {
        if (scanning || gatt != null || connecting) return;
        BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
        if (adapter == null || !adapter.isEnabled()) {
            main.postDelayed(new Runnable() { public void run() { startScan(); } }, 2000);
            return;
        }
        scanner = adapter.getBluetoothLeScanner();
        if (scanner == null) { main.postDelayed(new Runnable() { public void run() { startScan(); } }, 2000); return; }
        try {
            List<ScanFilter> filters = new ArrayList<ScanFilter>();
            filters.add(new ScanFilter.Builder().setServiceUuid(new ParcelUuid(java.util.UUID.fromString(HID_UUID))).build());
            filters.add(new ScanFilter.Builder().setDeviceName("Xiaomi RC").build());
            ScanSettings settings = new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build();
            scanner.startScan(filters, settings, scanCb);
            scanning = true;
            scanStartedAt = SystemClock.elapsedRealtime();
            writeState("scanning");
            log("SCAN_STARTED");
        } catch (Throwable t) {
            log("SCAN_ERR " + t);
            main.postDelayed(new Runnable() { public void run() { startScan(); } }, 3000);
        }
    }

    // Android's Bluetooth stack expires a long-running BLE scan (scan client
    // stops receiving callbacks after some time without any visible error).
    // Keep the scan fresh while we are idle/searching so a button press on the
    // remote is always noticed.
    static void scanWatchdog() {
        if (scanning && gatt == null && !connecting &&
                SystemClock.elapsedRealtime() - scanStartedAt >= SCAN_REFRESH_MS) {
            stopScan();
            new Handler(Looper.getMainLooper()).postDelayed(new Runnable() {
                public void run() { startScan(); }
            }, 150);
        }
        main.postDelayed(new Runnable() {
            public void run() { scanWatchdog(); }
        }, 5000);
    }

    static void closeGatt() {
        try { if (gatt != null) { gatt.disconnect(); gatt.close(); } } catch (Throwable ignored) {}
        gatt = null; device = null; connecting = false; queue.clear(); qi = 0;
        batteryChar = null; batteryWantNotify = false; batteryCccdPending = false;
    }

    static void scheduleReconnect(final String why) {
        log("RECONNECT " + why);
        writeState("scanning");
        closeGatt();
        main.postDelayed(new Runnable() { public void run() { startScan(); } }, 1500);
    }

    static void subscribeNext(final int gen) {
        if (gen != subsGen) return;
        if (qi >= queue.size()) {
            writeState("connected " + (device != null ? device.getAddress() : ""));
            log("READY subscribed=" + queue.size());
            startBatteryRead();
            return;
        }
        final BluetoothGattCharacteristic c = queue.get(qi);
        BluetoothGattDescriptor d = c.getDescriptor(java.util.UUID.fromString(CCD_UUID));
        if (d == null) { qi++; subscribeNext(gen); return; }
        gatt.setCharacteristicNotification(c, true);
        d.setValue(new byte[]{0x01, 0x00});
        boolean w = gatt.writeDescriptor(d);
        if (!w) {
            main.postDelayed(new Runnable() { public void run() { subscribeNext(gen); } }, 250);
        }
    }

    static void connect(final BluetoothDevice dev) {
        if (connecting || gatt != null) return;
        connecting = true;
        device = dev;
        writeState("connecting " + dev.getAddress());
        log("CONNECTING " + dev.getAddress());
        BluetoothGattCallback cb = new BluetoothGattCallback() {
            @Override public void onConnectionStateChange(BluetoothGatt g, int status, int newState) {
                log("CONN_STATE status=" + status + " newState=" + newState);
                if (newState == 2) {
                    connecting = false;
                    try { log("PRIORITY_HIGH=" + g.requestConnectionPriority(BluetoothGatt.CONNECTION_PRIORITY_HIGH)); } catch (Throwable ignored) {}
                    log("DISCOVER=" + g.discoverServices());
                } else if (newState == 0) {
                    scheduleReconnect("disconnected status=" + status);
                }
            }
            @Override public void onServicesDiscovered(BluetoothGatt g, int status) {
                log("SERVICES status=" + status);
                if (status != 0) { scheduleReconnect("services status=" + status); return; }
                BluetoothGattService hid = g.getService(java.util.UUID.fromString(HID_UUID));
                if (hid == null) { scheduleReconnect("no hid service"); return; }
                queue.clear();
                batteryChar = null;
                for (BluetoothGattService svc : g.getServices()) {
                    log("SERVICE " + svc.getUuid());
                    for (BluetoothGattCharacteristic c : svc.getCharacteristics()) {
                        String u = c.getUuid().toString();
                        int p = c.getProperties();
                        log("CHAR " + u + " props=0x" + Integer.toHexString(p));
                        if (u.equalsIgnoreCase(BATTERY_CHAR_UUID)) {
                            batteryChar = c;
                        }
                        if ((u.startsWith("00002a4d") || u.startsWith("00002a22")) && (p & 0x10) != 0) queue.add(c);
                    }
                }
                qi = 0; subsGen++;
                final int gen = subsGen;
                main.postDelayed(new Runnable() { public void run() { subscribeNext(gen); } }, 100);
            }
            @Override public void onDescriptorWrite(BluetoothGatt g, BluetoothGattDescriptor d, int status) {
                if (batteryCccdPending) {
                    batteryCccdPending = false;
                    log("BATTERY_CCCD status=" + status);
                    return;
                }
                if (status != 0) log("DESC_ERR idx=" + qi + " status=" + status);
                qi++;
                final int gen = subsGen;
                main.postDelayed(new Runnable() { public void run() { subscribeNext(gen); } }, 60);
            }
            @Override public void onCharacteristicRead(BluetoothGatt g, BluetoothGattCharacteristic c, int status) {
                if (c != null && c.getUuid().toString().equalsIgnoreCase(BATTERY_CHAR_UUID)) {
                    log("BATTERY_READ status=" + status + " value=" + hex(c.getValue()));
                    if (status == 0) updateBattery(c.getValue());
                    if (batteryWantNotify) enableBatteryNotify();
                }
            }
            @Override public void onCharacteristicChanged(BluetoothGatt g, BluetoothGattCharacteristic c) {
                byte[] v = c.getValue();
                if (c.getUuid().toString().equalsIgnoreCase(BATTERY_CHAR_UUID)) {
                    updateBattery(v);
                    return;
                }
                int usage = u16le(v);
                if (usage == 0) return; // release event
                log("NOTIFY inst=" + c.getInstanceId() + " usage=0x" + Integer.toHexString(usage) + " data=" + hex(v));
                int code = keycodeForUsage(usage);
                if (code > 0) injectKey(code, usage);
            }
        };
        gatt = dev.connectGatt(ctx, false, cb, 2);
        log("GATT=" + gatt);
        if (gatt == null) scheduleReconnect("connectGatt null");
        main.postDelayed(new Runnable() {
            public void run() {
                if (gatt != null && connecting) scheduleReconnect("connect timeout");
            }
        }, 6000);
    }

    public static void main(String[] args) throws Exception {
        Looper.prepareMainLooper();
        main = new Handler(Looper.getMainLooper());
        try {
            Class<?> at = Class.forName("android.app.ActivityThread");
            Object thread = at.getMethod("systemMain").invoke(null);
            ctx = (Context) at.getMethod("getSystemContext").invoke(thread);
        } catch (Throwable t) { log("CTX_ERR " + t); }
        initInjector();
        loadMapping();
        Runtime.getRuntime().addShutdownHook(new Thread() {
            public void run() { writeState("stopped"); log("DAEMON_STOP"); try { closeGatt(); } catch (Throwable ignored) {} }
        });
        scanCb = new ScanCallback() {
            @Override public void onScanResult(int callbackType, ScanResult result) {
                if (gatt != null || connecting) return;
                BluetoothDevice d = result.getDevice();
                ScanRecord rec = result.getScanRecord();
                String name = "";
                if (rec != null) { try { CharSequence cs = rec.getDeviceName(); if (cs != null) name = cs.toString(); } catch (Throwable ignored) {} }
                boolean hid = false;
                if (rec != null && rec.getServiceUuids() != null) for (ParcelUuid u : rec.getServiceUuids()) if (u.toString().equalsIgnoreCase(HID_UUID)) hid = true;
                if (hid || name.toLowerCase().contains("xiaomi")) {
                    writeState("connecting " + d.getAddress());
                    log("FOUND " + d.getAddress() + " name=[" + name + "] rssi=" + result.getRssi());
                    stopScan();
                    final BluetoothDevice td = d;
                    main.postDelayed(new Runnable() { public void run() { connect(td); } }, 200);
                }
            }
            @Override public void onScanFailed(int errorCode) {
                log("SCAN_FAILED=" + errorCode);
                scanning = false;
                main.postDelayed(new Runnable() { public void run() { startScan(); } }, 3000);
            }
        };
        writeState("starting");
        log("DAEMON_START");
        try { new File(BATTERY_PATH).delete(); } catch (Throwable ignored) {}
        main.postDelayed(new Runnable() { public void run() {
            BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
            log("ADAPTER=" + (a != null) + " enabled=" + (a != null && a.isEnabled()));
            startScan();
            scanWatchdog();
        } }, 1000);
        main.postDelayed(new Runnable() { public void run() { checkMappingReload(); } }, 2500);
        Looper.loop();
    }
}
