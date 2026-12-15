package cc.schizoware.alicertc

import java.lang.Process
import android.app.*
import android.content.*
import android.net.*
import android.os.*
import org.json.JSONObject
import java.io.*
import java.net.InetAddress
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID
import java.util.concurrent.*

data class LogEntry(val time: String, val level: String, val message: String) {
 fun formatted(): String = "$time [$level] $message"
}

class ConnectionService : VpnService() {
 companion object {
  const val START = "cc.schizoware.alicertc.CONNECT"
  const val STOP = "cc.schizoware.alicertc.STOP"
  const val UPDATE = "cc.schizoware.alicertc.STATE"

  @Volatile var running = false
  @Volatile var connected = false
  @Volatile var status = "Отключено"
  @Volatile var since = 0L
  @Volatile var activeProfileId = ""
  @Volatile var activeMode = SettingsStore.MODE_VPN

  private const val MAX_LOGS = 400
  private val history = ArrayDeque<LogEntry>()
  private val timeFmt = SimpleDateFormat("HH:mm:ss", Locale.ROOT)

  @Synchronized fun logEntries(): List<LogEntry> = history.toList()
  @Synchronized fun logText(): String = history.joinToString("\n") { it.formatted() }
  @Synchronized fun clearLogs() { history.clear() }
  @Synchronized fun appendLog(level: String, msg: String) {
   val ts = timeFmt.format(Date())
   if (history.size >= MAX_LOGS) history.removeFirst()
   history.addLast(LogEntry(ts, level, msg))
  }
 }

 private val channel = "alice-call-connection"
 private val notice = 73
 @Volatile private var wanted = false
 @Volatile private var core: Process? = null
 @Volatile private var tunnel: Process? = null
 private var descriptor: ParcelFileDescriptor? = null
 private var fdServer: LocalServerSocket? = null
 private lateinit var wake: PowerManager.WakeLock
 private var stationTitle = "Туннель"

 override fun onCreate() {
  super.onCreate()
  val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
  nm.createNotificationChannel(NotificationChannel(channel, "Подключение", NotificationManager.IMPORTANCE_LOW))
  wake = (getSystemService(POWER_SERVICE) as PowerManager)
   .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "$packageName:call")
   .apply { setReferenceCounted(false) }
 }

 private fun notification(text: String): Notification {
  val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  val stop = PendingIntent.getService(this, 1, Intent(this, ConnectionService::class.java).setAction(STOP), PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  return Notification.Builder(this, channel)
   .setSmallIcon(android.R.drawable.stat_sys_upload_done)
   .setContentTitle(stationTitle)
   .setContentText(text)
   .setContentIntent(open)
   .setOngoing(true)
   .addAction(
    Notification.Action.Builder(
     android.graphics.drawable.Icon.createWithResource(this, android.R.drawable.ic_menu_close_clear_cancel),
     "Отключить",
     stop
    ).build()
   )
   .build()
 }

 private fun state(text: String, ready: Boolean = false, level: String = "INFO") {
  status = text
  connected = ready
  if (ready && since == 0L) since = SystemClock.elapsedRealtime()
  appendLog(level, text)
  (getSystemService(NOTIFICATION_SERVICE) as NotificationManager).notify(notice, notification(text))
  sendBroadcast(Intent(UPDATE).setPackage(packageName))
 }

 private fun terminate(p: Process?) {
  p ?: return
  p.destroy()
  Thread {
   try {
    if (!p.waitFor(8, TimeUnit.SECONDS)) p.destroyForcibly()
   } catch (_: InterruptedException) {
    Thread.currentThread().interrupt()
   }
  }.start()
 }

 override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
  if (intent?.action == STOP) {
   wanted = false
   status = "Отключение…"
   appendLog("INFO", "Остановка соединения")
   sendBroadcast(Intent(UPDATE).setPackage(packageName))
   terminate(core)
   if (core == null) stopSelf()
   return START_NOT_STICKY
  }
  val mode = SettingsStore.mode(this)
  if (mode == SettingsStore.MODE_VPN && prepare(this) != null) {
   stopSelf()
   return START_NOT_STICKY
  }
  if (wanted || running) return START_NOT_STICKY

  val profile = ProfileStore.active(this)
  stationTitle = profile?.label ?: "Подключение"
  activeProfileId = profile?.id ?: ""
  activeMode = mode
  wanted = true
  running = true
  since = 0
  if (!SettingsStore.keepLogAfterDisconnect(this)) {
   clearLogs()
  }
  File(filesDir, "core-status.private.log").writeText("")
  appendLog("INFO", "Запуск (${if (mode == SettingsStore.MODE_PROXY) "PROXY" else "VPN"}): $stationTitle")
  startForeground(notice, notification("Подключение…"))
  Thread({ connectLoop(mode) }, "yartc-core").start()
  return START_NOT_STICKY
 }

 private fun connectLoop(mode: String) {
  val plain = File(filesDir, "active-call.private.json")
  var failed = false
  try {
   state("Создаю защищённый канал…")
   val profile = ProfileStore.active(this)
   val cfg = if (profile != null) JSONObject(profile.config.toString()) else Vault.load(this)
   Vault.validate(cfg)
   val port = SettingsStore.socksPort(this)
   cfg.put("listen", "127.0.0.1:$port")
   cfg.put("replay_file", File(filesDir, "accepted-calls.private.json").absolutePath)

   val process = if (mode == SettingsStore.MODE_PROXY) {
    startProxyProcess(cfg, plain)
   } else {
    startVpnTunnel(cfg, plain)
   }
   core = process
   if (!wanted) process.destroy()
   wake.acquire(6 * 3600000L)

   process.inputStream.bufferedReader().use { reader ->
    FileOutputStream(File(filesDir, "core-status.private.log"), true).use { log ->
     reader.lineSequence().forEach { line ->
      if (log.channel.size() < 65536) {
       log.write((line + "\n").toByteArray())
       log.flush()
      }
      val lvl = when {
       line.contains("ERROR", true) || line.contains("FAIL", true) -> "ERR"
       line.contains("RECONNECT", true) || line.contains("CLOSED", true) -> "WARN"
       else -> "CORE"
      }
      appendLog(lvl, line)
      if (line == "SIP_REGISTERED") {
       plain.delete()
       wake.acquire(6 * 3600000L)
      }
      if (wanted) {
       when {
        line == "SIP_REGISTERED" -> state("Сессия зарегистрирована…")
        line == "OWN_CALL_ROUTE_READY" -> state("Соединяюсь с колонкой…")
        line == "OWN_CALL_ESTABLISHED" -> state("Проверяю защищённый канал…")
        line.startsWith("SOCKS_PROXY_READY ") -> {
         val readyText = if (mode == SettingsStore.MODE_PROXY) "PROXY активен (127.0.0.1:$port)" else "Подключено"
         state(readyText, true)
         resolveExitIpAsync()
        }
        line.startsWith("CALL_ERROR ") -> {
         since = 0
         val hint = when {
          line.contains("specify speaker name", true) -> "Укажите имя колонки в свойствах"
          line.contains("cloud call rejected", true) -> "Алиса отклонила вызов: ${line.substringAfter("cloud call rejected: ").take(48)}"
          line.contains("registration status 403", true) -> "Сервер отклонил IP сети (403)"
          line.contains("registration status 401", true) -> "Токен отклонён (401), обновите вход"
          line.contains("cloud session expired", true) -> "Сессия облака истекла"
          else -> "Ошибка канала, повтор…"
         }
         state(hint, false, "ERR")
        }
        line.startsWith("CALL_BACKOFF ") -> {
         since = 0
         val dur = line.removePrefix("CALL_BACKOFF ").trim()
         state("Пауза $dur: релей без Opus, повтор…", false, "WARN")
        }
        line == "CALL_RECONNECTING" || line == "CALL_CLOSED" -> {
         since = 0
         if (!status.startsWith("Укажите имя") && !status.startsWith("Сервер отклонил") && !status.startsWith("Токен отклонён") && !status.startsWith("Сессия облака")) {
          state("Переподключение…", false, "WARN")
         } else {
          sendBroadcast(Intent(UPDATE).setPackage(packageName))
         }
        }
        else -> sendBroadcast(Intent(UPDATE).setPackage(packageName))
       }
      }
     }
    }
   }
   process.waitFor()
   core = null
  } catch (e: Exception) {
   failed = wanted
   if (failed) {
    appendLog("ERR", e.message ?: "Ошибка подключения")
    state("Не удалось подключиться. Проверьте сеть и сессию.", false, "ERR")
   }
   wanted = false
  } finally {
   closeTunnel()
   plain.delete()
   terminate(core)
   core = null
   running = false
   connected = false
   since = 0
   if (wake.isHeld) wake.release()
   if (!failed) status = "Отключено"
   if (!SettingsStore.keepLogAfterDisconnect(this)) {
    clearLogs()
    File(filesDir, "core-status.private.log").writeText("")
   } else {
    appendLog("INFO", "Отключено")
   }
   sendBroadcast(Intent(UPDATE).setPackage(packageName))
   stopForeground(STOP_FOREGROUND_REMOVE)
   stopSelf()
  }
 }

 private fun resolveExitIpAsync() {
  val pid = activeProfileId
  if (pid.isEmpty()) return
  Thread({
   try {
    val ip = Pairing.detectExitIp(this)
    if (ip.isNotBlank()) {
     ProfileStore.updateExitIp(this, pid, ip)
     appendLog("INFO", "Выходной IP: $ip")
     sendBroadcast(Intent(UPDATE).setPackage(packageName))
    }
   } catch (_: Exception) {
   }
  }, "yartc-ip").start()
 }

 private fun startProxyProcess(cfg: JSONObject, plain: File): Process {
  val command = ProcessBuilder(
   applicationInfo.nativeLibraryDir + "/libyartc.so",
   "proxy",
   "--role", "caller",
   "--config", plain.absolutePath,
   "--seconds", "3600"
  ).directory(filesDir).redirectErrorStream(true)
  cfg.put("ca_file", NativeEnvironment.configure(this, command, "64MiB").absolutePath)
  plain.writeText(cfg.toString(), Charsets.UTF_8)
  return command.start()
 }

 private fun startVpnTunnel(cfg: JSONObject, plain: File): Process {
  val timer = Executors.newSingleThreadScheduledExecutor()
  val deadline = timer.schedule({
   tunnel?.destroy()
   try { fdServer?.close() } catch (_: IOException) {}
  }, 20, TimeUnit.SECONDS)
  try {
   val builder = Builder()
    .setSession(stationTitle)
    .setMtu(1400)
    .addAddress("10.77.0.2", 32)
    .addDnsServer("1.1.1.1")
    .setBlocking(false)
   if (Build.VERSION.SDK_INT >= 29) builder.setMetered(false)

   // routing: bypass LAN when enabled
   if (SettingsStore.bypassLan(this)) {
    if (Build.VERSION.SDK_INT >= 33) {
     builder.addRoute("0.0.0.0", 0)
     for ((addr, prefix) in LAN_PREFIXES) {
      try {
       builder.excludeRoute(IpPrefix(InetAddress.getByName(addr), prefix))
      } catch (_: Exception) {
      }
     }
    } else {
     for ((addr, prefix) in NON_LAN_ROUTES) {
      builder.addRoute(addr, prefix)
     }
    }
   } else {
    builder.addRoute("0.0.0.0", 0)
   }

   // per-app routing
   val perAppMode = SettingsStore.perAppMode(this)
   val pkgs = SettingsStore.perAppPackages(this)
   when (perAppMode) {
    SettingsStore.PER_APP_INCLUDE -> {
     if (pkgs.isEmpty()) {
      builder.addDisallowedApplication(packageName)
     } else {
      for (p in pkgs) {
       if (p != packageName) {
        try { builder.addAllowedApplication(p) } catch (_: Exception) {}
       }
      }
     }
    }
    SettingsStore.PER_APP_EXCLUDE -> {
     builder.addDisallowedApplication(packageName)
     for (p in pkgs) {
      try { builder.addDisallowedApplication(p) } catch (_: Exception) {}
     }
    }
    else -> {
     builder.addDisallowedApplication(packageName)
    }
   }

   descriptor = builder.establish() ?: throw IOException("VPN permission")
   val name = "alice-tun-" + UUID.randomUUID()
   val server = LocalServerSocket(name)
   fdServer = server
   val command = ProcessBuilder(
    applicationInfo.nativeLibraryDir + "/libyartc.so",
    "vpn", name,
    "--role", "caller",
    "--config", plain.absolutePath,
    "--seconds", "3600"
   ).directory(filesDir).redirectErrorStream(true)
   cfg.put("ca_file", NativeEnvironment.configure(this, command, "64MiB").absolutePath)
   plain.writeText(cfg.toString(), Charsets.UTF_8)
   val process = command.start()
   tunnel = process
   try {
    server.accept().use { socket ->
     require(socket.peerCredentials.uid == android.os.Process.myUid())
     socket.setFileDescriptorsForSend(arrayOf(descriptor!!.fileDescriptor))
     socket.outputStream.write(1)
     socket.outputStream.flush()
    }
   } finally {
    server.close()
    fdServer = null
   }
   return process
  } finally {
   deadline.cancel(false)
   timer.shutdownNow()
  }
 }

 @Synchronized private fun closeTunnel() {
  terminate(tunnel)
  tunnel = null
  try { fdServer?.close() } catch (_: IOException) {}
  fdServer = null
  try { descriptor?.close() } catch (_: IOException) {}
  descriptor = null
 }

 override fun onRevoke() {
  wanted = false
  terminate(core)
  closeTunnel()
  stopSelf()
 }

 override fun onDestroy() {
  wanted = false
  closeTunnel()
  terminate(core)
  if (wake.isHeld) wake.release()
  running = false
  connected = false
  super.onDestroy()
 }

 override fun onBind(intent: Intent): IBinder? = super.onBind(intent)
}

private val LAN_PREFIXES = arrayOf(
 "10.0.0.0" to 8,
 "127.0.0.0" to 8,
 "169.254.0.0" to 16,
 "172.16.0.0" to 12,
 "192.168.0.0" to 16
)

// ipv4 public prefixes excluding 10/8, 127/8, 169.254/16, 172.16/12, 192.168/16 (for api 29-32)
private val NON_LAN_ROUTES = arrayOf(
 "0.0.0.0" to 5, "8.0.0.0" to 7, "11.0.0.0" to 8, "12.0.0.0" to 6,
 "16.0.0.0" to 4, "32.0.0.0" to 3, "64.0.0.0" to 2, "128.0.0.0" to 3,
 "160.0.0.0" to 5, "168.0.0.0" to 8, "169.0.0.0" to 9, "169.128.0.0" to 10,
 "169.192.0.0" to 11, "169.224.0.0" to 12, "169.240.0.0" to 13, "169.248.0.0" to 14,
 "169.252.0.0" to 15, "169.255.0.0" to 16, "170.0.0.0" to 7, "172.0.0.0" to 12,
 "172.32.0.0" to 11, "172.64.0.0" to 10, "172.128.0.0" to 9, "173.0.0.0" to 8,
 "174.0.0.0" to 7, "176.0.0.0" to 4, "192.0.0.0" to 9, "192.128.0.0" to 11,
 "192.160.0.0" to 13, "192.169.0.0" to 16, "192.170.0.0" to 15, "192.172.0.0" to 14,
 "192.176.0.0" to 12, "192.192.0.0" to 10, "193.0.0.0" to 8, "194.0.0.0" to 7,
 "196.0.0.0" to 6, "200.0.0.0" to 5, "208.0.0.0" to 4, "224.0.0.0" to 3
)

class ConnectionStateReceiver(private val callback: Runnable) : BroadcastReceiver() {
 override fun onReceive(c: Context, i: Intent) {
  callback.run()
 }
}
