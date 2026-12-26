package cc.schizoware.alicertc

import android.content.Context

object SettingsStore {
 private const val PREFS = "yartc_settings"
 const val MODE_VPN = "vpn"
 const val MODE_PROXY = "proxy"
 const val PER_APP_ALL = "all"
 const val PER_APP_EXCLUDE = "exclude"
 const val PER_APP_INCLUDE = "include"

 private fun sp(c: Context) = c.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

 fun onboardingDone(c: Context): Boolean = sp(c).getBoolean("onboarding_done", false)
 fun setOnboardingDone(c: Context, v: Boolean) { sp(c).edit().putBoolean("onboarding_done", v).apply() }

 fun mode(c: Context): String = sp(c).getString("mode", MODE_VPN) ?: MODE_VPN
 fun setMode(c: Context, v: String) {
  val m = if (v == MODE_PROXY) MODE_PROXY else MODE_VPN
  sp(c).edit().putString("mode", m).apply()
 }

 fun socksPort(c: Context): Int = sp(c).getInt("socks_port", 1088).coerceIn(1024, 65535)
 fun setSocksPort(c: Context, port: Int) {
  sp(c).edit().putInt("socks_port", port.coerceIn(1024, 65535)).apply()
 }

 fun bypassLan(c: Context): Boolean = sp(c).getBoolean("bypass_lan", true)
 fun setBypassLan(c: Context, v: Boolean) { sp(c).edit().putBoolean("bypass_lan", v).apply() }

 fun perAppMode(c: Context): String = sp(c).getString("per_app_mode", PER_APP_ALL) ?: PER_APP_ALL
 fun setPerAppMode(c: Context, v: String) {
  val clean = when (v) {
   PER_APP_EXCLUDE, PER_APP_INCLUDE -> v
   else -> PER_APP_ALL
  }
  sp(c).edit().putString("per_app_mode", clean).apply()
 }

 fun perAppPackages(c: Context): Set<String> =
  HashSet(sp(c).getStringSet("per_app_packages", emptySet()) ?: emptySet())

 fun setPerAppPackages(c: Context, pkgs: Set<String>) {
  sp(c).edit().putStringSet("per_app_packages", HashSet(pkgs)).apply()
 }

 fun keepLogAfterDisconnect(c: Context): Boolean = sp(c).getBoolean("keep_log", false)
 fun setKeepLogAfterDisconnect(c: Context, v: Boolean) { sp(c).edit().putBoolean("keep_log", v).apply() }

 fun cloudSent(c: Context): Boolean = sp(c).getBoolean("cloud_sent", false)
 fun setCloudSent(c: Context, v: Boolean) { sp(c).edit().putBoolean("cloud_sent", v).apply() }
}
