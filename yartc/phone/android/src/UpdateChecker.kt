package cc.schizoware.alicertc

import android.content.Context
import org.json.JSONObject

data class ReleaseInfo(
 val version: String,
 val url: String,
 val notes: String
)

 object UpdateChecker {
  private const val LATEST_URL = "https://api.github.com/repos/openlibrecommunity/YaRTC/releases/latest"

  fun currentVersion(c: Context): String {
   return try {
    c.packageManager.getPackageInfo(c.packageName, 0).versionName ?: "0.0.4-stationmax"
   } catch (_: Exception) {
    "0.0.4-stationmax"
   }
  }

  fun isCustomStationMaxBuild(c: Context): Boolean =
   currentVersion(c).contains("stationmax", ignoreCase = true)

  fun checkLatest(c: Context): ReleaseInfo? {
  val raw = Http.request(
   LATEST_URL,
   headers = mapOf("Accept" to "application/vnd.github+json")
  )
  val j = JSONObject(String(raw, Charsets.UTF_8))
  val tag = j.optString("tag_name", "").trim().removePrefix("v")
  if (tag.isEmpty()) return null
  val current = currentVersion(c).trim().removePrefix("v")
  if (!isNewer(tag, current)) return null
  val url = j.optString("html_url", "https://github.com/openlibrecommunity/YaRTC/releases")
  val notes = j.optString("body", "").trim().take(500)
  return ReleaseInfo(tag, url, notes)
 }

 fun isNewer(remote: String, local: String): Boolean {
  val r = remote.split(".", "-", "_").mapNotNull { it.toIntOrNull() }
  val l = local.split(".", "-", "_").mapNotNull { it.toIntOrNull() }
  val max = maxOf(r.size, l.size)
  for (i in 0 until max) {
   val rv = r.getOrElse(i) { 0 }
   val lv = l.getOrElse(i) { 0 }
   if (rv != lv) return rv > lv
  }
  return false
 }
}
