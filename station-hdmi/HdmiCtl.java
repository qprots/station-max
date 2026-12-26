import android.content.Context;
import android.media.AudioManager;
import android.os.Looper;
import java.lang.reflect.Method;
public class HdmiCtl {
  static final int DEV_HDMI = 1024;
  static Object getSystemContext() throws Exception {
    Class<?> at = Class.forName("android.app.ActivityThread");
    Object thread = at.getMethod("systemMain").invoke(null);
    return at.getMethod("getSystemContext").invoke(thread);
  }
  public static void main(String[] args) throws Exception {
    Looper.prepare();
    String cmd = args.length > 0 ? args[0] : "status";
    if (cmd.equals("on") || cmd.equals("off")) {
      boolean on = cmd.equals("on");
      try {
        Class<?> sp = Class.forName("android.os.SystemProperties");
        sp.getMethod("set", String.class, String.class).invoke(null, "persist.vendor.audio_sink.hdmi", on ? "true" : "false");
        System.out.println("prop_set=ok");
      } catch (Throwable t) { System.out.println("PROP_ERR " + (t.getCause()!=null?t.getCause():t)); }
      Context ctx = (Context) getSystemContext();
      AudioManager am = (AudioManager) ctx.getSystemService(Context.AUDIO_SERVICE);
      Method m = AudioManager.class.getDeclaredMethod("setWiredDeviceConnectionState", int.class, int.class, String.class, String.class);
      m.setAccessible(true);
      try {
        Object ret = m.invoke(am, DEV_HDMI, on ? 1 : 0, "", "hdmi");
        System.out.println("wired_state=" + (on ? "available" : "unavailable") + " ret=" + ret);
      } catch (Throwable t) { System.out.println("AUDIO_ERR " + (t.getCause()!=null?t.getCause():t)); }
    }
    try {
      Class<?> sp = Class.forName("android.os.SystemProperties");
      System.out.println("prop=" + sp.getMethod("getBoolean", String.class, boolean.class).invoke(null, "persist.vendor.audio_sink.hdmi", false));
    } catch (Throwable t) { System.out.println("GETPROP_ERR " + t); }
  }
}
