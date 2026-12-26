package cc.schizoware.alicertc

import android.content.Context
import android.util.Base64
import org.json.JSONObject
import java.io.File
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.util.concurrent.TimeUnit

object CloudSdk {
 private const val MAX_JSON = 524288
 private const val MAX_FRAME = 131072
 private const val MAX_HEADER = 16384
 private val HEADER_RE = Regex("(?im)^(X-UPRX-[A-Za-z0-9-]+|Accept)\\s*:\\s*([^\\r\\n]+)\\r?$")
 private val YANDEX_DIRS = arrayOf(
  "/data/data/ru.yandex.searchplugin",
  "/data/data/com.yandex.iot",
  "/data/data/com.yandex.aliceapp"
 )

 fun isCloudOnlyJson(j: JSONObject): Boolean =
  !j.has("sip") && (
   (j.has("sync") && j.has("request")) ||
   j.optJSONObject("cloud") != null ||
   j.optJSONObject("phone_profile")?.optJSONObject("cloud") != null
  )

 fun parse(raw: ByteArray): JSONObject {
  require(raw.isNotEmpty()) { "Пустой файл cloud.json" }
  return parseJson(raw) ?: parseRaw(raw) ?: error("Не удалось распознать cloud.json")
 }

 fun consumePending(c: Context): Boolean {
  val pending = File(c.filesDir, "incoming.cloud.json")
  if (!pending.exists()) return false
  try {
   require(pending.length() <= MAX_JSON) { "Файл cloud.json слишком большой" }
   importCloud(c, pending.readBytes())
   return true
  } finally {
   pending.delete()
  }
 }

 fun importCloud(c: Context, raw: ByteArray): JSONObject {
  val cloud = parse(raw)
  Vault.save(c, cloud, "cloud")
  ProfileStore.updateCloudForAll(c, cloud)
  if (Vault.exists(c, "session")) {
   val session = Vault.load(c, "session")
   session.put("cloud", cloud)
   Vault.validate(session)
   Vault.save(c, session, "session")
  }
  writeExport(c, cloud)
  return cloud
 }

 fun prepareOnLogin(c: Context, token: String, login: String): File {
  return exportForAdb(c)
 }

 private fun builtInTemplate(c: Context): JSONObject {
  val id = c.resources.getIdentifier("cloud_template", "raw", c.packageName)
  require(id != 0) { "Встроенный cloud_template не найден" }
  val raw = c.resources.openRawResource(id).use { it.readBytes() }
  val src = JSONObject(String(raw, Charsets.UTF_8))
  val devId = java.util.UUID.randomUUID().toString().replace("-", "")
  val ssid = java.util.UUID.randomUUID().toString()
  val zeroDev = "00000000000000000000000000000000"
  val zeroUuid = "00000000-0000-4000-8000-000000000000"
  val headers = JSONObject()
  src.optJSONObject("headers")?.let { h ->
   val it = h.keys()
   while (it.hasNext()) {
    val k = it.next()
    val v = when (val cur = h.optString(k, "")) {
     zeroDev -> devId
     zeroUuid -> ssid
     else -> cur
    }
    headers.put(k, v)
   }
  }
  val zeroBytes = zeroDev.toByteArray(Charsets.US_ASCII)
  val devBytes = devId.toByteArray(Charsets.US_ASCII)
  val sync = replaceAsciiBytes(Base64.decode(src.getString("sync"), Base64.DEFAULT), zeroBytes, devBytes)
  val req = replaceAsciiBytes(Base64.decode(src.getString("request"), Base64.DEFAULT), zeroBytes, devBytes)
  return normalize(
   JSONObject()
    .put("headers", headers)
    .put("sync", Base64.encodeToString(sync, Base64.NO_WRAP))
    .put("request", Base64.encodeToString(req, Base64.NO_WRAP))
  )
 }

 private fun replaceAsciiBytes(data: ByteArray, target: ByteArray, replacement: ByteArray): ByteArray {
  if (target.size != replacement.size || target.isEmpty()) return data
  val out = data.copyOf()
  var i = 0
  while (i <= out.size - target.size) {
   var match = true
   for (j in target.indices) {
    if (out[i + j] != target[j]) {
     match = false
     break
    }
   }
   if (match) {
    System.arraycopy(replacement, 0, out, i, replacement.size)
    i += target.size
   } else {
    i++
   }
  }
  return out
 }

 fun hasValidCloud(c: Context): Boolean {
  return try {
   extractFromDevice(c)
   true
  } catch (_: Exception) {
   false
  }
 }

 fun exportForAdb(c: Context, cloud: JSONObject? = null): File {
  val resolved = if (cloud != null) normalize(cloud) else extractFromDevice(c)
  return writeExport(c, resolved)
 }

 fun extractFromDevice(c: Context): JSONObject {
  val incoming = File(c.filesDir, "incoming.cloud.json")
  if (incoming.exists() && incoming.length() <= MAX_JSON) {
   try {
    return importCloud(c, incoming.readBytes())
   } catch (_: Exception) {
   } finally {
    incoming.delete()
   }
  }
  if (Vault.exists(c, "session")) {
   try {
    val session = Vault.load(c, "session")
    session.optJSONObject("cloud")?.let { return normalize(it) }
   } catch (_: Exception) {
   }
  }
  if (Vault.exists(c, "cloud")) {
   try {
    return normalize(Vault.load(c, "cloud"))
   } catch (_: Exception) {
   }
  }
  val candidates = mutableListOf(File(c.filesDir, "cloud.json"))
  c.getExternalFilesDir(null)?.let { candidates.add(File(it, "cloud.json")) }
  for (f in candidates) {
   if (f.isFile && f.length() in 1..MAX_JSON) {
    try {
     return parse(f.readBytes())
    } catch (_: Exception) {
    }
   }
  }
  scanYandexRoot()?.let { return it }
  val tpl = builtInTemplate(c)
  Vault.save(c, tpl, "cloud")
  return tpl
 }

 private fun writeExport(c: Context, cloud: JSONObject): File {
  val text = cloud.toString(2) + "\n"
  val internal = File(c.filesDir, "cloud.json")
  atomicWrite(internal, text.toByteArray(Charsets.UTF_8))
  try {
   c.getExternalFilesDir(null)?.let { dir ->
    atomicWrite(File(dir, "cloud.json"), text.toByteArray(Charsets.UTF_8))
   }
  } catch (_: Exception) {
  }
  return internal
 }

 private fun atomicWrite(target: File, data: ByteArray) {
  val tmp = File(target.parentFile, target.name + ".tmp")
  tmp.writeBytes(data)
  Files.move(tmp.toPath(), target.toPath(), StandardCopyOption.REPLACE_EXISTING)
 }

 private fun scanYandexRoot(): JSONObject? {
  val dirs = YANDEX_DIRS.joinToString(" ")
  val script = "for d in $dirs; do [ -d \"\$d\" ] && find \"\$d\" -maxdepth 4 -type f -name 'cloud.json' 2>/dev/null; done"
  val listing = runSu(script) ?: return null
  for (line in String(listing, Charsets.UTF_8).lineSequence()) {
   val path = line.trim()
   if (path.isEmpty() || path.any { it in "'\"`$;|&" }) continue
   val data = runSu("cat '$path'") ?: continue
   if (data.isEmpty() || data.size > MAX_JSON) continue
   try {
    return parse(data)
   } catch (_: Exception) {
   }
  }
  return null
 }

 private fun runSu(cmd: String): ByteArray? {
  return try {
   val p = ProcessBuilder("su", "-c", cmd).redirectErrorStream(false).start()
   val out = p.inputStream.use { it.readBytes() }
   if (!p.waitFor(5, TimeUnit.SECONDS)) {
    p.destroyForcibly()
    return null
   }
   if (p.exitValue() == 0) out else null
  } catch (_: Exception) {
   null
  }
 }

 private fun parseJson(raw: ByteArray): JSONObject? {
  if (raw.size > MAX_JSON) return null
  val root = try {
   JSONObject(String(raw, Charsets.UTF_8))
  } catch (_: Exception) {
   return null
  }
  val candidate = when {
   root.has("sync") && root.has("request") -> root
   root.optJSONObject("cloud") != null -> root.getJSONObject("cloud")
   root.optJSONObject("phone_profile")?.optJSONObject("cloud") != null ->
    root.getJSONObject("phone_profile").getJSONObject("cloud")
   else -> return null
  }
  return try {
   normalize(candidate)
  } catch (_: Exception) {
   null
  }
 }

 private fun parseRaw(raw: ByteArray): JSONObject? {
  val headers = JSONObject()
  val text = String(raw, Charsets.ISO_8859_1)
  for (m in HEADER_RE.findAll(text)) {
   val k = m.groupValues[1].trim()
   val v = m.groupValues[2].trim()
   if (v.length < MAX_HEADER && !v.contains('\r') && !v.contains('\n')) {
    headers.put(k, v)
   }
  }
  var sync: ByteArray? = null
  var request: ByteArray? = null
  var i = 0
  while (i + 4 < raw.size) {
   if (raw[i] == 'A'.code.toByte() && raw[i + 1] == 'A'.code.toByte() &&
    raw[i + 2] == 'P'.code.toByte() && raw[i + 3] == 'I'.code.toByte()
   ) {
    val start = i + 4
    val len = consumeProtoMessage(raw, start)
    if (len in 1..MAX_FRAME) {
     val frame = raw.copyOfRange(i, start + len)
     if (sync == null && validSync(frame)) {
      sync = frame
     } else if (request == null && validRequest(frame)) {
      request = frame
     }
    }
    i += 4
    if (sync != null && request != null) break
   } else {
    i++
   }
  }
  if (sync == null || request == null) return null
  return JSONObject()
   .put("headers", headers)
   .put("sync", Base64.encodeToString(sync, Base64.NO_WRAP))
   .put("request", Base64.encodeToString(request, Base64.NO_WRAP))
 }

 private fun normalize(src: JSONObject): JSONObject {
  val syncStr = src.getString("sync")
  val reqStr = src.getString("request")
  val sync = Base64.decode(syncStr, Base64.DEFAULT)
  val req = Base64.decode(reqStr, Base64.DEFAULT)
  require(validSync(sync)) { "Некорректный sync в cloud.json" }
  require(validRequest(req)) { "Некорректный request в cloud.json" }
  val headers = JSONObject()
  val inHeaders = src.optJSONObject("headers")
  if (inHeaders != null) {
   val keys = inHeaders.keys()
   while (keys.hasNext()) {
    val k = keys.next()
    val v = inHeaders.optString(k, "")
    val upper = k.uppercase()
    if ((upper.startsWith("X-UPRX-") || upper == "ACCEPT") &&
     !k.contains('\r') && !k.contains('\n') &&
     !v.contains('\r') && !v.contains('\n') && v.length < MAX_HEADER
    ) {
     headers.put(k, v)
    }
   }
  }
  val out = JSONObject()
   .put("headers", headers)
   .put("sync", Base64.encodeToString(sync, Base64.NO_WRAP))
   .put("request", Base64.encodeToString(req, Base64.NO_WRAP))
  val speaker = src.optString("speaker", "").trim()
  if (speaker.isNotEmpty()) {
   out.put("speaker", speaker.take(128))
  }
  return out
 }

 private fun stripAapi(raw: ByteArray): ByteArray {
  return if (raw.size >= 4 &&
   raw[0] == 'A'.code.toByte() && raw[1] == 'A'.code.toByte() &&
   raw[2] == 'P'.code.toByte() && raw[3] == 'I'.code.toByte()
  ) raw.copyOfRange(4, raw.size) else raw
 }

 private fun validSync(raw: ByteArray): Boolean {
  val b = stripAapi(raw)
  return b.size in 1..MAX_FRAME && hasPath(b, 1, 1) && hasPath(b, 1, 5)
 }

 private fun validRequest(raw: ByteArray): Boolean {
  val b = stripAapi(raw)
  return b.size in 1..MAX_FRAME &&
   hasPath(b, 1, 1) && hasPath(b, 1, 2, 1) && hasPath(b, 1, 2, 2) && hasPath(b, 1, 2, 3)
 }

 private fun hasPath(data: ByteArray, vararg path: Int): Boolean {
  var cur = data
  for (field in path) {
   cur = singleBytesField(cur, field) ?: return false
  }
  return true
 }

 private fun singleBytesField(data: ByteArray, targetField: Int): ByteArray? {
  var pos = 0
  var found: ByteArray? = null
  var count = 0
  while (pos < data.size) {
   val tag = readVarint(data, pos) ?: return null
   pos = tag.second
   val field = (tag.first ushr 3).toInt()
   val wire = (tag.first and 7L).toInt()
   when (wire) {
    0 -> {
     val v = readVarint(data, pos) ?: return null
     pos = v.second
    }
    1 -> {
     if (pos + 8 > data.size) return null
     pos += 8
    }
    2 -> {
     val len = readVarint(data, pos) ?: return null
     pos = len.second
     val size = len.first.toInt()
     if (size < 0 || pos + size > data.size) return null
     if (field == targetField) {
      found = data.copyOfRange(pos, pos + size)
      count++
     }
     pos += size
    }
    5 -> {
     if (pos + 4 > data.size) return null
     pos += 4
    }
    else -> return null
   }
  }
  return if (count == 1) found else null
 }

 private fun consumeProtoMessage(data: ByteArray, start: Int): Int {
  val limit = minOf(data.size, start + MAX_FRAME)
  val tag = readVarint(data, start, limit) ?: return 0
  val field = (tag.first ushr 3).toInt()
  val wire = (tag.first and 7L).toInt()
  if (field != 1 || wire != 2) return 0
  val len = readVarint(data, tag.second, limit) ?: return 0
  val size = len.first.toInt()
  if (size < 0 || len.second + size > limit) return 0
  return (len.second + size) - start
 }

 private fun readVarint(data: ByteArray, start: Int, limit: Int = data.size): Pair<Long, Int>? {
  var pos = start
  var v = 0L
  var shift = 0
  while (pos < limit && shift < 64) {
   val b = data[pos++].toInt() and 0xFF
   v = v or ((b and 0x7F).toLong() shl shift)
   if ((b and 0x80) == 0) return Pair(v, pos)
   shift += 7
  }
  return null
 }
}
