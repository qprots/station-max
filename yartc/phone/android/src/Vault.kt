package cc.schizoware.alicertc

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import org.json.JSONArray
import org.json.JSONObject
import java.io.*
import java.security.KeyStore
import java.util.UUID
import javax.crypto.*
import javax.crypto.spec.GCMParameterSpec

object Vault {
 private fun file(c: Context, name: String) = File(c.filesDir, if (name == "session") "session.encrypted" else "$name.encrypted")
 private fun alias(name: String) = if (name == "session") "alice-rtc-session-v1" else "alice-call-$name-v1"
 private fun key(name: String): SecretKey {
  val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
  if (store.containsAlias(alias(name))) return store.getKey(alias(name), null) as SecretKey
  return KeyGenerator.getInstance("AES", "AndroidKeyStore").apply {
   init(
    KeyGenParameterSpec.Builder(alias(name), KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
     .setBlockModes("GCM")
     .setEncryptionPaddings("NoPadding")
     .build()
   )
  }.generateKey()
 }

 fun exists(c: Context, name: String = "session") = file(c, name).exists()

 fun save(c: Context, j: JSONObject, name: String = "session") {
  val bytes = j.toString().toByteArray(Charsets.UTF_8)
  require(bytes.size <= 524288)
  val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key(name)) }
  val tmp = File(c.filesDir, "$name.encrypted.tmp")
  FileOutputStream(tmp).use {
   it.write(cipher.iv.size)
   it.write(cipher.iv)
   it.write(cipher.doFinal(bytes))
   it.fd.sync()
  }
  java.nio.file.Files.move(tmp.toPath(), file(c, name).toPath(), java.nio.file.StandardCopyOption.REPLACE_EXISTING)
 }

 fun load(c: Context, name: String = "session"): JSONObject {
  val bytes = file(c, name).readBytes()
  require(bytes.size in 30..655360 && bytes[0].toInt() == 12)
  val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply {
   init(Cipher.DECRYPT_MODE, key(name), GCMParameterSpec(128, bytes.copyOfRange(1, 13)))
  }
  return JSONObject(String(cipher.doFinal(bytes.copyOfRange(13, bytes.size)), Charsets.UTF_8))
 }

 fun delete(c: Context, name: String = "session") {
  file(c, name).delete()
  try {
   KeyStore.getInstance("AndroidKeyStore").apply { load(null); deleteEntry(alias(name)) }
  } catch (_: Exception) {
  }
 }

 fun validate(j: JSONObject) {
  val sip = j.getJSONObject("sip")
  require(sip.getString("token").length >= 20)
  require(sip.getString("login").matches(Regex("[A-Za-z0-9_.+\\-]{1,128}")))
  require(android.util.Base64.decode(j.getString("pairing_key"), 0).size == 32)
  j.getJSONObject("cloud")
 }

 fun migrate(c: Context) {
  if (exists(c) && !exists(c, "account")) {
   try {
    val s = load(c).getJSONObject("sip")
    save(c, JSONObject().put("token", s.getString("token")).put("login", s.getString("login")), "account")
   } catch (_: Exception) {
   }
  }
  if (exists(c) && !exists(c, "profiles")) {
   try {
    ProfileStore.addOrUpdate(c, load(c))
   } catch (_: Exception) {
   }
  }
 }
}

data class StationProfile(
 val id: String,
 val label: String,
 val exitIp: String,
 val config: JSONObject
)

object ProfileStore {
 private const val KEY = "profiles"

 private fun readRaw(c: Context): JSONObject {
  if (!Vault.exists(c, KEY)) return JSONObject().put("active", "").put("items", JSONArray())
  return try {
   Vault.load(c, KEY)
  } catch (_: Exception) {
   JSONObject().put("active", "").put("items", JSONArray())
  }
 }

 private fun writeRaw(c: Context, root: JSONObject) {
  Vault.save(c, root, KEY)
  val activeId = root.optString("active", "")
  val items = root.optJSONArray("items") ?: JSONArray()
  var activeCfg: JSONObject? = null
  for (i in 0 until items.length()) {
   val o = items.getJSONObject(i)
   if (o.optString("id") == activeId) {
    activeCfg = o.optJSONObject("config")
    break
   }
  }
  if (activeCfg != null) {
   try {
    Vault.save(c, activeCfg, "session")
   } catch (_: Exception) {
   }
  } else {
   Vault.delete(c, "session")
  }
 }

 fun list(c: Context): List<StationProfile> {
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return emptyList()
  val out = ArrayList<StationProfile>(arr.length())
  for (i in 0 until arr.length()) {
   val o = arr.optJSONObject(i) ?: continue
   val cfg = o.optJSONObject("config") ?: continue
   out.add(
    StationProfile(
     id = o.optString("id"),
     label = o.optString("label", cfg.optString("station_label", "Колонка")),
     exitIp = o.optString("exit_ip", ""),
     config = cfg
    )
   )
  }
  return out
 }

 fun activeId(c: Context): String = readRaw(c).optString("active", "")

 fun active(c: Context): StationProfile? {
  val all = list(c)
  if (all.isEmpty()) return null
  val id = activeId(c)
  return all.firstOrNull { it.id == id } ?: all.first()
 }

 fun setActive(c: Context, id: String) {
  val root = readRaw(c)
  root.put("active", id)
  writeRaw(c, root)
 }

 fun addOrUpdate(c: Context, config: JSONObject, existingId: String? = null): StationProfile {
  Vault.validate(config)
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: JSONArray()
  val label = config.optString("station_label", "Колонка").ifBlank { "Колонка" }
  val pin = config.optString("station_pin", "")
  val id = existingId ?: run {
   if (pin.isNotEmpty()) {
    for (i in 0 until arr.length()) {
     val item = arr.optJSONObject(i) ?: continue
     if (item.optJSONObject("config")?.optString("station_pin") == pin) {
      return@run item.optString("id")
     }
    }
   }
   UUID.randomUUID().toString()
  }

  var replaced = false
  val newArr = JSONArray()
  var preservedIp = config.optString("exit_ip", "")
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   if (item.optString("id") == id) {
    if (preservedIp.isEmpty()) preservedIp = item.optString("exit_ip", "")
    newArr.put(
     JSONObject()
      .put("id", id)
      .put("label", label)
      .put("exit_ip", preservedIp)
      .put("config", config)
    )
    replaced = true
   } else {
    newArr.put(item)
   }
  }
  if (!replaced) {
   newArr.put(
    JSONObject()
     .put("id", id)
     .put("label", label)
     .put("exit_ip", preservedIp)
     .put("config", config)
   )
  }
  root.put("items", newArr)
  root.put("active", id)
  writeRaw(c, root)
  return StationProfile(id, label, preservedIp, config)
 }

 fun rename(c: Context, id: String, newLabel: String) {
  val clean = newLabel.trim().take(80)
  if (clean.isEmpty()) return
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   if (item.optString("id") == id) {
    item.put("label", clean)
    item.optJSONObject("config")?.put("station_label", clean)
    break
   }
  }
  writeRaw(c, root)
 }

 fun setSpeaker(c: Context, id: String, speaker: String) {
  val clean = speaker.trim().take(128)
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   if (item.optString("id") == id) {
    val cfg = item.optJSONObject("config") ?: continue
    if (clean.isEmpty()) {
     cfg.remove("speaker")
     cfg.optJSONObject("cloud")?.remove("speaker")
    } else {
     cfg.put("speaker", clean)
     cfg.optJSONObject("cloud")?.put("speaker", clean)
    }
    break
   }
  }
  writeRaw(c, root)
 }

 fun updateExitIp(c: Context, id: String, ip: String) {
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   if (item.optString("id") == id) {
    item.put("exit_ip", ip.trim())
    break
   }
  }
  writeRaw(c, root)
 }

 fun updateCloudForAll(c: Context, cloud: JSONObject) {
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   item.optJSONObject("config")?.put("cloud", cloud)
  }
  writeRaw(c, root)
 }

 fun remove(c: Context, id: String) {
  val root = readRaw(c)
  val arr = root.optJSONArray("items") ?: return
  val next = JSONArray()
  for (i in 0 until arr.length()) {
   val item = arr.optJSONObject(i) ?: continue
   if (item.optString("id") != id) next.put(item)
  }
  root.put("items", next)
  if (root.optString("active") == id) {
   val firstId = if (next.length() > 0) next.getJSONObject(0).optString("id") else ""
   root.put("active", firstId)
  }
  writeRaw(c, root)
 }

 fun clearAll(c: Context) {
  Vault.delete(c, KEY)
  Vault.delete(c, "session")
 }
}
