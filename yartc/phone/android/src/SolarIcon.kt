package cc.schizoware.alicertc

import android.content.Context
import android.graphics.drawable.Drawable

object SolarIcon {
 fun load(c: Context, kind: String, tint: Int): Drawable {
  val id = c.resources.getIdentifier("ic_solar_$kind", "drawable", c.packageName)
  val base = if (id != 0) c.getDrawable(id) else c.getDrawable(android.R.drawable.ic_menu_help)
  return base!!.mutate().apply { setTint(tint) }
 }
}
