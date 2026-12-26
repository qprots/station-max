package cc.schizoware.alicertc

import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.os.Handler
import android.os.Looper
import android.text.Editable
import android.text.InputType
import android.text.TextUtils
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.*
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutorService

data class AppEntry(
 val pkg: String,
 val label: String
)

object PerAppScreen {
 private val iconCache = ConcurrentHashMap<String, Drawable>()

 fun build(
  c: Context,
  executor: ExecutorService,
  topInset: Int,
  bottomInset: Int,
  onClose: () -> Unit
 ): View {
  val dp = { n: Int -> Theme.dp(c, n) }
  val handler = Handler(Looper.getMainLooper())
  var currentMode = SettingsStore.perAppMode(c)
  val selected = SettingsStore.perAppPackages(c).toMutableSet()

  val root = LinearLayout(c).apply {
   orientation = LinearLayout.VERTICAL
   setBackgroundColor(Theme.bg)
   isClickable = true
  }

  // full-bleed unrounded top bar flush to top, left, and right
  val header = LinearLayout(c).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   setBackgroundColor(Theme.barBg)
   setPadding(dp(8), topInset + dp(8), dp(16), dp(10))
  }
  val backBtn = ImageButton(c).apply {
   setImageDrawable(SolarIcon.load(c, "back", Theme.ink))
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(10), dp(10), dp(10), dp(10))
   background = Theme.rippleShape(c, Color.TRANSPARENT, 999f)
   contentDescription = "Назад"
   Theme.attachSpringPress(this, 0.9f)
   setOnClickListener { onClose() }
  }
  header.addView(backBtn, LinearLayout.LayoutParams(dp(44), dp(44)))

  val title = TextView(c).apply {
   text = "Приложения"
   textSize = 22f
   setTextColor(Theme.ink)
   typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
   setPadding(dp(6), 0, 0, 0)
  }
  header.addView(title, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))

  val countBadge = TextView(c).apply {
   textSize = 13f
   typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
   setTextColor(Theme.ink)
   background = Theme.pill(c, Theme.card)
   setPadding(dp(12), dp(5), dp(12), dp(5))
  }
  fun updateBadge() {
   countBadge.text = if (currentMode == SettingsStore.PER_APP_ALL || selected.isEmpty()) "Все" else selected.size.toString()
  }
  updateBadge()
  header.addView(countBadge)
  root.addView(header, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))
  root.addView(View(c).apply { setBackgroundColor(Theme.hairline) }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 1))

  // mode segmented control
  val modes = listOf(SettingsStore.PER_APP_ALL, SettingsStore.PER_APP_EXCLUDE, SettingsStore.PER_APP_INCLUDE)
  val modeTitles = listOf("Все", "Исключить", "Только")
  val listView = ListView(c).apply {
   divider = null
   dividerHeight = dp(6)
   clipToPadding = false
   isVerticalScrollBarEnabled = false
   selector = android.graphics.drawable.ColorDrawable(Color.TRANSPARENT)
   setPadding(dp(16), dp(6), dp(16), dp(24) + bottomInset)
  }

  lateinit var segControl: Theme.SegmentedControl
  segControl = Theme.SegmentedControl(c, modeTitles, modes.indexOf(currentMode).coerceAtLeast(0)) { idx ->
   currentMode = modes[idx]
   SettingsStore.setPerAppMode(c, currentMode)
   updateBadge()
   listView.animate().alpha(if (currentMode == SettingsStore.PER_APP_ALL) 0.55f else 1f).setDuration(180).start()
   true
  }
  root.addView(
   segControl,
   LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(42)).apply {
    setMargins(dp(16), dp(12), dp(16), dp(10))
   }
  )

  // search box
  val searchWrap = LinearLayout(c).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   background = Theme.shape(c, Theme.card, 12f)
   setPadding(dp(14), 0, dp(14), 0)
  }
  val searchIcon = ImageView(c).apply {
   setImageDrawable(SolarIcon.load(c, "search", Theme.subtle))
  }
  searchWrap.addView(searchIcon, LinearLayout.LayoutParams(dp(18), dp(18)))
  val searchInput = EditText(c).apply {
   hint = "Поиск"
   setTextColor(Theme.ink)
   setHintTextColor(Theme.subtle)
   textSize = 15f
   inputType = InputType.TYPE_CLASS_TEXT
   background = null
   setSingleLine()
   setPadding(dp(10), dp(11), 0, dp(11))
  }
  searchWrap.addView(searchInput, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
  root.addView(
   searchWrap,
   LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
    setMargins(dp(16), 0, dp(16), dp(8))
   }
  )

  // loading placeholder + list
  val frame = FrameLayout(c)
  val loading = ProgressBar(c).apply {
   indeterminateTintList = android.content.res.ColorStateList.valueOf(Theme.ink)
  }
  frame.addView(loading, FrameLayout.LayoutParams(dp(32), dp(32), Gravity.CENTER))
  listView.alpha = if (currentMode == SettingsStore.PER_APP_ALL) 0.55f else 1f
  frame.addView(listView, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
  root.addView(frame, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))

  var allApps = emptyList<AppEntry>()
  var visibleApps = emptyList<AppEntry>()

  class RowHolder(
   val root: LinearLayout,
   val icon: ImageView,
   val name: TextView,
   val sw: Theme.ExpressiveSwitch,
   var boundPkg: String = ""
  )

  val adapter = object : BaseAdapter() {
   override fun getCount(): Int = visibleApps.size
   override fun getItem(position: Int): AppEntry = visibleApps[position]
   override fun getItemId(position: Int): Long = position.toLong()

   override fun getView(position: Int, convertView: View?, parent: ViewGroup): View {
    val item = visibleApps[position]
    val holder: RowHolder
    val rowView: LinearLayout
    if (convertView == null) {
     rowView = LinearLayout(c).apply {
      orientation = LinearLayout.HORIZONTAL
      gravity = Gravity.CENTER_VERTICAL
      background = Theme.rippleShape(c, Theme.card, 12f)
      setPadding(dp(14), dp(10), dp(14), dp(10))
     }
     val iv = ImageView(c).apply { scaleType = ImageView.ScaleType.FIT_CENTER }
     rowView.addView(iv, LinearLayout.LayoutParams(dp(40), dp(40)))

     val tv = TextView(c).apply {
      textSize = 15f
      setTextColor(Theme.ink)
      typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
      setSingleLine()
      ellipsize = TextUtils.TruncateAt.END
      setPadding(dp(14), 0, dp(10), 0)
     }
     rowView.addView(tv, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))

     val sw = Theme.ExpressiveSwitch(c, false) {}
     sw.isClickable = false
     rowView.addView(sw)

     holder = RowHolder(rowView, iv, tv, sw)
     rowView.tag = holder
    } else {
     rowView = convertView as LinearLayout
     holder = rowView.tag as RowHolder
    }

    holder.boundPkg = item.pkg
    holder.name.text = item.label
    holder.sw.setChecked(selected.contains(item.pkg), false)

    val cached = iconCache[item.pkg]
    if (cached != null) {
     holder.icon.setImageDrawable(cached)
    } else {
     holder.icon.setImageDrawable(Theme.shape(c, Theme.cardElevated, 10f))
     val targetPkg = item.pkg
     executor.execute {
      val loaded = try {
       c.packageManager.getApplicationIcon(targetPkg)
      } catch (_: Exception) {
       null
      }
      if (loaded != null) {
       iconCache[targetPkg] = loaded
       handler.post {
        if (holder.boundPkg == targetPkg) {
         holder.icon.setImageDrawable(loaded)
        }
       }
      }
     }
    }

    rowView.setOnClickListener {
     val nowChecked = !selected.contains(item.pkg)
     if (nowChecked) selected.add(item.pkg) else selected.remove(item.pkg)
     SettingsStore.setPerAppPackages(c, selected)
     holder.sw.setChecked(nowChecked, true)
     if (currentMode == SettingsStore.PER_APP_ALL && nowChecked) {
      currentMode = SettingsStore.PER_APP_EXCLUDE
      SettingsStore.setPerAppMode(c, currentMode)
      segControl.select(1, false)
      listView.animate().alpha(1f).setDuration(180).start()
     }
     updateBadge()
    }
    return rowView
   }
  }
  listView.adapter = adapter

  fun applyFilter(q: String) {
   val query = q.trim().lowercase(Locale.ROOT)
   visibleApps = if (query.isEmpty()) {
    allApps
   } else {
    allApps.filter {
     it.label.lowercase(Locale.ROOT).contains(query) || it.pkg.lowercase(Locale.ROOT).contains(query)
    }
   }
   adapter.notifyDataSetChanged()
  }

  searchInput.addTextChangedListener(object : TextWatcher {
   override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
   override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) { applyFilter(s?.toString() ?: "") }
   override fun afterTextChanged(s: Editable?) {}
  })

  executor.execute {
   val pm = c.packageManager
   val initialSelected = HashSet(selected)
   val list = pm.getInstalledApplications(PackageManager.GET_META_DATA)
    .filter {
     it.packageName != c.packageName &&
      ((it.flags and ApplicationInfo.FLAG_SYSTEM) == 0 || pm.getLaunchIntentForPackage(it.packageName) != null)
    }
    .map { AppEntry(it.packageName, pm.getApplicationLabel(it)?.toString() ?: it.packageName) }
    .sortedWith(
     compareByDescending<AppEntry> { initialSelected.contains(it.pkg) }
      .thenBy { it.label.lowercase(Locale.ROOT) }
    )
   handler.post {
    allApps = list
    loading.visibility = View.GONE
    applyFilter(searchInput.text?.toString() ?: "")
   }
  }

  return root
 }
}
