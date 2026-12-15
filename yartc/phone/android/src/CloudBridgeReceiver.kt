package cc.schizoware.alicertc

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

class CloudBridgeReceiver : BroadcastReceiver() {
 companion object {
  const val EXPORT = "cc.schizoware.alicertc.EXPORT_CLOUD"
  const val IMPORT = "cc.schizoware.alicertc.IMPORT_CLOUD"
 }

 override fun onReceive(context: Context, intent: Intent) {
  val action = intent.action ?: return
  if (action != EXPORT && action != IMPORT) return
  val app = context.applicationContext
  val pending = goAsync()
  Thread({
   try {
    when (action) {
     EXPORT -> {
      val file = CloudSdk.exportForAdb(app)
      pending.resultCode = Activity.RESULT_OK
      pending.resultData = file.absolutePath
     }
     IMPORT -> {
      val imported = CloudSdk.consumePending(app)
      pending.resultCode = if (imported) Activity.RESULT_OK else Activity.RESULT_CANCELED
      pending.resultData = if (imported) "imported" else "no incoming.cloud.json"
     }
    }
   } catch (e: Exception) {
    pending.resultCode = Activity.RESULT_CANCELED
    pending.resultData = e.message?.take(160) ?: "cloud bridge error"
   } finally {
    pending.finish()
   }
  }, "yartc-cloud-bridge").start()
 }
}
