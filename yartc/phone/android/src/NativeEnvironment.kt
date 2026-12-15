package cc.schizoware.alicertc
import android.content.Context
import android.net.ConnectivityManager
import android.os.Build
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.InetAddress
import java.security.KeyStore
import javax.net.ssl.*

object NativeEnvironment {
 fun configure(c:Context,b:ProcessBuilder,limit:String="32MiB"):File{
  val roots=File(c.filesDir,"android-trust.pem")
  val factory=TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply{init(null as KeyStore?)}
  roots.outputStream().buffered().use{out->factory.trustManagers.filterIsInstance<X509TrustManager>().forEach{trust->trust.acceptedIssuers.forEach{cert->out.write(("-----BEGIN CERTIFICATE-----\n"+android.util.Base64.encodeToString(cert.encoded,2)+"\n-----END CERTIFICATE-----\n").toByteArray(Charsets.US_ASCII))}}}
  b.environment()["SSL_CERT_FILE"]=roots.absolutePath;b.environment()["SSL_CERT_DIR"]=File(c.filesDir,"no-extra-roots").absolutePath;b.environment()["ALICE_ANDROID_SDK"]=Build.VERSION.SDK_INT.toString();b.environment()["GOMEMLIMIT"]=limit;b.environment()["GOGC"]="70"
  val cm=c.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
  val lp=cm.getLinkProperties(cm.activeNetwork)?:throw java.io.IOException("No network")
  b.environment()["ALICE_DNS_SERVERS"]=lp.dnsServers.sortedBy{it.address.size}.joinToString(","){it.hostAddress?:""}
  val hosts=JSONObject();for(host in arrayOf("alicesbc.tel.yandex.net","uniproxy.alice.yandex.net")){try{hosts.put(host,JSONArray(InetAddress.getAllByName(host).sortedBy{it.address.size}.map{it.hostAddress}))}catch(_:Exception){}}
  b.environment()["ALICE_HOST_ADDRESSES"]=hosts.toString();return roots
 }
}
