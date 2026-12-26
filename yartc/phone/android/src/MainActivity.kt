package cc.schizoware.alicertc

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Typeface
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.text.InputType
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.view.WindowInsets
import android.view.WindowManager
import android.view.animation.OvershootInterpolator
import android.view.inputmethod.InputMethodManager
import android.widget.*
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import org.json.JSONObject
import java.io.File
import java.util.Locale
import java.util.concurrent.Executors
import kotlin.math.abs

class MainActivity : Activity() {
 private val M = ViewGroup.LayoutParams.MATCH_PARENT
 private val W = ViewGroup.LayoutParams.WRAP_CONTENT

 private lateinit var rootFrame: FrameLayout
 private lateinit var pageViewport: FrameLayout
 private lateinit var connectHolder: FrameLayout
 private lateinit var dockHolder: FrameLayout
 private lateinit var subPageLayer: FrameLayout
 private lateinit var overlayLayer: FrameLayout

 private var dockHomeIcon: ImageButton? = null
 private var dockAvatarIcon: ImageView? = null
 private var dockSettingsIcon: ImageButton? = null

 private var stateText: TextView? = null
 private var timerText: TextView? = null
 private var connectActionBtn: Button? = null
 private var connectBtnMode = -1

 private var logTextView: TextView? = null
 private var logScrollView: ScrollView? = null
 private var closeLoginOverlay: (() -> Unit)? = null

 private val subPageStack = ArrayList<Pair<View, () -> Unit>>()
 private val overlayStack = ArrayList<() -> Unit>()

 private var topInset = 0
 private var bottomInset = 0
 private var shellBuilt = false

 private val executor = Executors.newCachedThreadPool()
 private val handler = Handler(Looper.getMainLooper())
 @Volatile private var tab = 0
 private var busy = false
 @Volatile private var authGeneration = 0
 private var updateChecked = false

 private val receiver = ConnectionStateReceiver(Runnable {
  refreshStatus()
  if (tab == 0 && shellBuilt) showTabPage(0, animateDirection = 0)
  refreshLogView()
 })
 private val ticker = object : Runnable {
  override fun run() {
   refreshStatus()
   handler.postDelayed(this, 1000)
  }
 }

 override fun onCreate(saved: Bundle?) {
  super.onCreate(saved)
  tab = saved?.getInt("tab") ?: 0

  window.addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS)
  @Suppress("DEPRECATION")
  window.clearFlags(WindowManager.LayoutParams.FLAG_TRANSLUCENT_STATUS or WindowManager.LayoutParams.FLAG_TRANSLUCENT_NAVIGATION)
  if (Build.VERSION.SDK_INT >= 30) {
   window.setDecorFitsSystemWindows(false)
  } else {
   @Suppress("DEPRECATION")
   window.decorView.systemUiVisibility = (
    View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
     View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or
     View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
   )
  }
  window.statusBarColor = Color.TRANSPARENT
  window.navigationBarColor = Color.TRANSPARENT
  if (Build.VERSION.SDK_INT >= 29) {
   window.isStatusBarContrastEnforced = false
   window.isNavigationBarContrastEnforced = false
  }
  if (Build.VERSION.SDK_INT >= 28) {
   window.attributes = window.attributes.apply {
    layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
   }
  }

  try {
   val pending = File(filesDir, "incoming.private.json")
   if (pending.exists()) {
    try {
     require(pending.length() <= 65536)
     val cfg = JSONObject(pending.readText())
     ProfileStore.addOrUpdate(this, cfg)
    } finally {
     pending.delete()
    }
   }
   CloudSdk.consumePending(this)
   Vault.migrate(this)
  } catch (_: Exception) {
   toast("Ошибка чтения конфига")
  }

  initRoot()
  renderCurrentRoot()

  if (saved == null) {
   intent?.data?.let { handlePair(it.toString()) }
  }
  if (!updateChecked) {
   updateChecked = true
   checkUpdatesSilently()
  }
 }

 override fun onSaveInstanceState(outState: Bundle) {
  super.onSaveInstanceState(outState)
  outState.putInt("tab", tab)
 }

 override fun onNewIntent(intent: Intent) {
  super.onNewIntent(intent)
  setIntent(intent)
  intent.data?.let { handlePair(it.toString()) }
 }

 override fun onStart() {
  super.onStart()
  if (Build.VERSION.SDK_INT >= 33) {
   registerReceiver(receiver, IntentFilter(ConnectionService.UPDATE), Context.RECEIVER_NOT_EXPORTED)
  } else {
   registerReceiver(receiver, IntentFilter(ConnectionService.UPDATE))
  }
  handler.post(ticker)
 }

 override fun onStop() {
  handler.removeCallbacks(ticker)
  try { unregisterReceiver(receiver) } catch (_: Exception) {}
  super.onStop()
 }

 override fun onDestroy() {
  authGeneration++
  executor.shutdown()
  super.onDestroy()
 }

 @Deprecated("Deprecated in Android")
 override fun onBackPressed() {
  if (overlayStack.isNotEmpty()) {
   overlayStack.removeAt(overlayStack.lastIndex).invoke()
   return
  }
  if (subPageStack.isNotEmpty()) {
   popSubPage()
   return
  }
  if (tab != 0) {
   switchTab(0)
   return
  }
  super.onBackPressed()
 }

 private fun dp(n: Int) = Theme.dp(this, n)
 private fun dpf(n: Float) = Theme.dpf(this, n)
 private fun lp(w: Int, h: Int, weight: Float = 0f) = LinearLayout.LayoutParams(w, h, weight)

 private fun label(value: String, size: Float, color: Int = Theme.ink, bold: Boolean = false, medium: Boolean = false) =
  TextView(this).apply {
   text = value
   textSize = size
   setTextColor(color)
   if (bold) {
    typeface = Typeface.create("sans-serif", Typeface.BOLD)
    letterSpacing = -0.015f
   } else if (medium) {
    typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
   }
  }

 private fun iconView(kind: String, tint: Int) = ImageView(this).apply {
  setImageDrawable(SolarIcon.load(this@MainActivity, kind, tint))
  importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO
 }

 private fun inputField(value: String, hintText: String, type: Int = InputType.TYPE_CLASS_TEXT) =
  EditText(this).apply {
   setText(value)
   setSelection(text.length)
   hint = hintText
   setTextColor(Theme.ink)
   setHintTextColor(Theme.subtle)
   textSize = 15f
   inputType = type
   background = Theme.shape(this@MainActivity, Theme.cardElevated, 12f)
   setPadding(dp(14), dp(12), dp(14), dp(12))
  }

 private fun hideKeyboard(v: View?) {
  val imm = getSystemService(Context.INPUT_METHOD_SERVICE) as? InputMethodManager
  imm?.hideSoftInputFromWindow((v ?: rootFrame).windowToken, 0)
 }

 private fun toast(s: String) {
  Toast.makeText(this, s, Toast.LENGTH_SHORT).show()
 }

 private fun initRoot() {
  rootFrame = FrameLayout(this).apply { setBackgroundColor(Theme.bg) }
  pageViewport = FrameLayout(this)
  connectHolder = FrameLayout(this)
  dockHolder = FrameLayout(this)
  subPageLayer = FrameLayout(this)
  overlayLayer = FrameLayout(this)

  rootFrame.addView(pageViewport, FrameLayout.LayoutParams(M, M))
  rootFrame.addView(connectHolder, FrameLayout.LayoutParams(M, W, Gravity.BOTTOM))
  rootFrame.addView(dockHolder, FrameLayout.LayoutParams(M, W, Gravity.BOTTOM))
  rootFrame.addView(subPageLayer, FrameLayout.LayoutParams(M, M))
  rootFrame.addView(overlayLayer, FrameLayout.LayoutParams(M, M))

  rootFrame.setOnApplyWindowInsetsListener { _, insets ->
   val t = if (Build.VERSION.SDK_INT >= 30) {
    insets.getInsets(WindowInsets.Type.systemBars()).top
   } else {
    @Suppress("DEPRECATION")
    insets.systemWindowInsetTop
   }
   val b = if (Build.VERSION.SDK_INT >= 30) {
    insets.getInsets(WindowInsets.Type.systemBars()).bottom
   } else {
    @Suppress("DEPRECATION")
    insets.systemWindowInsetBottom
   }
   if (t != topInset || b != bottomInset) {
    topInset = t
    bottomInset = b
    updateDockMargins()
    if (shellBuilt) {
     showTabPage(tab, animateDirection = 0)
    } else if (!SettingsStore.onboardingDone(this) && !AccountStore.isLoggedIn(this)) {
     renderCurrentRoot()
    }
   }
   insets
  }

  setContentView(rootFrame)
  rootFrame.post { rootFrame.requestApplyInsets() }
 }

 private fun updateDockMargins() {
  (dockHolder.layoutParams as? FrameLayout.LayoutParams)?.let {
   it.setMargins(dp(16), 0, dp(16), dp(14) + bottomInset)
   dockHolder.layoutParams = it
  }
  (connectHolder.layoutParams as? FrameLayout.LayoutParams)?.let {
   it.setMargins(dp(16), 0, dp(16), dp(84) + bottomInset)
   connectHolder.layoutParams = it
  }
 }

 private fun renderCurrentRoot() {
  if (!SettingsStore.onboardingDone(this) && !AccountStore.isLoggedIn(this)) {
   shellBuilt = false
   dockHolder.removeAllViews()
   connectHolder.removeAllViews()
   pageViewport.removeAllViews()
   pageViewport.addView(buildOnboardingView(), FrameLayout.LayoutParams(M, M))
   return
  }

  if (!shellBuilt) {
   shellBuilt = true
   buildPersistentDock()
   buildFloatingConnectBar()
   updateDockMargins()
  } else {
   refreshDockAvatar()
  }

  showTabPage(tab, animateDirection = 0)
  refreshStatus()
 }

 private fun switchTab(newTab: Int) {
  if (newTab == tab) return
  val dir = if (newTab > tab) 1 else -1
  tab = newTab
  animateDockSelection()
  showTabPage(newTab, animateDirection = dir)
  refreshStatus()
 }

 private fun showTabPage(targetTab: Int, animateDirection: Int) {
  val nextView = if (targetTab == 0) buildConfigsTab() else buildSettingsTab()
  val hasProfiles = ProfileStore.list(this).isNotEmpty()
  val showConnect = targetTab == 0 && hasProfiles

  if (showConnect) {
   connectHolder.visibility = View.VISIBLE
   connectHolder.alpha = 1f
   connectHolder.translationY = 0f
  } else {
   connectHolder.visibility = View.GONE
  }

  if (animateDirection == 0 || pageViewport.childCount == 0) {
   pageViewport.removeAllViews()
   pageViewport.addView(nextView, FrameLayout.LayoutParams(M, M))
   return
  }

  val oldView = pageViewport.getChildAt(pageViewport.childCount - 1)
  val shift = dpf(32f) * animateDirection
  nextView.alpha = 0f
  nextView.translationX = shift
  pageViewport.addView(nextView, FrameLayout.LayoutParams(M, M))

  oldView.animate()
   .alpha(0f)
   .translationX(-shift)
   .setDuration(200)
   .setInterpolator(Theme.emphasizedInterpolator)
   .withEndAction { pageViewport.removeView(oldView) }
   .start()

  nextView.animate()
   .alpha(1f)
   .translationX(0f)
   .setDuration(240)
   .setInterpolator(Theme.emphasizedInterpolator)
   .start()
 }

 // full-bleed edge-to-edge unrounded top bar
 private fun buildTopBar(titleText: String, trailingView: View? = null): LinearLayout {
  val wrapper = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   setBackgroundColor(Theme.barBg)
  }
  val row = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   minimumHeight = dp(56)
   setPadding(dp(20), topInset + dp(10), dp(16), dp(12))
  }
  row.addView(label(titleText, 21f, Theme.ink, bold = true), lp(0, W, 1f))
  if (trailingView != null) {
   row.addView(trailingView)
  }
  wrapper.addView(row, lp(M, W))
  wrapper.addView(View(this).apply { setBackgroundColor(Theme.hairline) }, lp(M, 1))
  return wrapper
 }

 // bottom dock matching reference layout
 private fun buildPersistentDock() {
  dockHolder.removeAllViews()
  val dock = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER
   background = Theme.shape(this@MainActivity, Theme.dockBg, 16f)
   elevation = 0f
   outlineProvider = null
   setPadding(dp(24), dp(8), dp(24), dp(8))
  }

  val home = ImageButton(this).apply {
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(10), dp(10), dp(10), dp(10))
   background = Theme.rippleShape(this@MainActivity, Color.TRANSPARENT, 999f)
   contentDescription = "Главная"
   setOnClickListener { switchTab(0) }
  }
  dockHomeIcon = home

  val avatar = ImageView(this).apply {
   scaleType = ImageView.ScaleType.FIT_CENTER
   Theme.attachSpringPress(this, 0.92f)
   setOnClickListener {
    val acc = AccountStore.load(this@MainActivity)
    if (acc == null) showAccountLoginSheet() else showProfileSheet(acc)
   }
  }
  dockAvatarIcon = avatar

  val settings = ImageButton(this).apply {
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(10), dp(10), dp(10), dp(10))
   background = Theme.rippleShape(this@MainActivity, Color.TRANSPARENT, 999f)
   contentDescription = "Настройки"
   setOnClickListener { switchTab(1) }
  }
  dockSettingsIcon = settings

  dock.addView(home, lp(dp(44), dp(44)))
  dock.addView(avatar, lp(dp(42), dp(42)).apply {
   marginStart = dp(26)
   marginEnd = dp(26)
  })
  dock.addView(settings, lp(dp(44), dp(44)))

  dockHolder.addView(dock, FrameLayout.LayoutParams(M, dp(60)))
  refreshDockAvatar()
  animateDockSelection(animate = false)
 }

 private fun refreshDockAvatar() {
  val acc = AccountStore.load(this)
  dockAvatarIcon?.setImageDrawable(Theme.avatarDrawable(this, acc?.avatar, acc?.hasPlus == true, acc != null))
 }

 private fun animateDockSelection(animate: Boolean = true) {
  val homeActive = tab == 0
  val settingsActive = tab == 1
  dockHomeIcon?.setImageDrawable(SolarIcon.load(this, "home", if (homeActive) Theme.ink else Theme.subtle))
  dockSettingsIcon?.setImageDrawable(SolarIcon.load(this, "settings", if (settingsActive) Theme.ink else Theme.subtle))
  if (animate) {
   val target = if (homeActive) dockHomeIcon else dockSettingsIcon
   target?.scaleX = 0.88f
   target?.scaleY = 0.88f
   target?.animate()?.scaleX(1f)?.scaleY(1f)?.setDuration(220)?.setInterpolator(OvershootInterpolator(1.8f))?.start()
  }
 }

 // monochrome connection status bar
 private fun buildFloatingConnectBar() {
  connectHolder.removeAllViews()
  val bar = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   background = Theme.shape(this@MainActivity, Theme.barBg, 14f, Theme.hairline, 1)
   elevation = 0f
   outlineProvider = null
   setPadding(dp(16), dp(11), dp(11), dp(11))
  }

  val texts = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   setOnClickListener { pushSubPage(buildLogsPage()) }
  }
  stateText = label("Отключено", 14.5f, Theme.muted, medium = true).apply {
   setSingleLine()
   ellipsize = TextUtils.TruncateAt.END
  }
  timerText = TextView(this).apply {
   textSize = 12f
   typeface = Typeface.MONOSPACE
   setTextColor(Theme.subtle)
   setSingleLine()
   visibility = View.GONE
   setPadding(0, dp(2), 0, 0)
  }
  texts.addView(stateText, lp(M, W))
  texts.addView(timerText, lp(M, W))
  bar.addView(texts, lp(0, W, 1f))

  val btn = Button(this).apply {
   isAllCaps = false
   textSize = 13.5f
   typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
   stateListAnimator = null
   minHeight = dp(38)
   minimumHeight = dp(38)
   setPadding(dp(16), 0, dp(16), 0)
   Theme.attachSpringPress(this, 0.96f)
   setOnClickListener { toggleConnection() }
  }
  connectActionBtn = btn
  bar.addView(btn, lp(W, dp(38)).apply { marginStart = dp(12) })

  connectHolder.addView(bar, FrameLayout.LayoutParams(M, W))
  connectBtnMode = -1
 }

 private fun buildOnboardingView(): View {
  val wrap = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   gravity = Gravity.CENTER
   setPadding(dp(24), dp(36) + topInset, dp(24), dp(36) + bottomInset)
  }

  val card = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   gravity = Gravity.CENTER_HORIZONTAL
   background = Theme.shape(this@MainActivity, Theme.barBg, 20f, Theme.hairline, 1)
   setPadding(dp(24), dp(32), dp(24), dp(24))
  }

  val avatarPreview = ImageView(this).apply {
   setImageDrawable(Theme.avatarDrawable(this@MainActivity, null, false, false))
  }
  card.addView(avatarPreview, lp(dp(68), dp(68)).apply { bottomMargin = dp(18) })

  card.addView(
   label("Аккаунт", 24f, Theme.ink, bold = true).apply { gravity = Gravity.CENTER },
   lp(M, W)
  )
  card.addView(
   label("Войдите в Яндекс для подготовки cloud.json", 13.5f, Theme.muted).apply {
    gravity = Gravity.CENTER
    setPadding(0, dp(8), 0, dp(24))
   },
   lp(M, W)
  )

  card.addView(
   Theme.button(this, "Войти в Яндекс", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
    startDirectLogin()
   },
   lp(M, W)
  )
  card.addView(
   Theme.button(this, "Импорт cloud.json", Theme.cardElevated, Theme.ink, 48, 12f) {
    SettingsStore.setOnboardingDone(this, true)
    pickFile(102)
   },
   lp(M, W).apply { topMargin = dp(8) }
  )

  wrap.addView(card, lp(M, W))

  wrap.addView(
   TextView(this).apply {
    text = "Пропустить"
    textSize = 14f
    typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
    setTextColor(Theme.muted)
    gravity = Gravity.CENTER
    setPadding(dp(20), dp(16), dp(20), dp(12))
    setOnClickListener {
     SettingsStore.setOnboardingDone(this@MainActivity, true)
     renderCurrentRoot()
    }
   },
   lp(W, W).apply { topMargin = dp(8) }
  )
  return wrap
 }

 // configs tab
 private fun buildConfigsTab(): View {
  val profiles = ProfileStore.list(this)
  val activeId = ProfileStore.active(this)?.id ?: ""

  val root = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }

  val trailingAdd = if (profiles.isNotEmpty()) {
   ImageButton(this).apply {
    setImageDrawable(SolarIcon.load(this@MainActivity, "plus_large", Theme.ink))
    scaleType = ImageView.ScaleType.FIT_CENTER
    setPadding(dp(7), dp(7), dp(7), dp(7))
    background = Theme.rippleShape(this@MainActivity, Theme.cardElevated, 10f)
    contentDescription = "Добавить"
    Theme.attachSpringPress(this, 0.92f)
    setOnClickListener { showAddStationSheet() }
    layoutParams = lp(dp(34), dp(34))
   }
  } else null

  root.addView(buildTopBar("Колонки", trailingAdd), lp(M, W))

  if (profiles.isEmpty()) {
   val centerWrap = FrameLayout(this)
   val bigPlus = ImageButton(this).apply {
    setImageDrawable(SolarIcon.load(this@MainActivity, "plus_large", Theme.ink))
    scaleType = ImageView.ScaleType.FIT_CENTER
    setPadding(dp(24), dp(24), dp(24), dp(24))
    background = Theme.rippleShape(this@MainActivity, Theme.barBg, 22f, Theme.hairline, 1)
    contentDescription = "Добавить колонку"
    Theme.attachSpringPress(this, 0.93f)
    setOnClickListener { showAddStationSheet() }
   }
   centerWrap.addView(bigPlus, FrameLayout.LayoutParams(dp(88), dp(88), Gravity.CENTER))
   root.addView(centerWrap, lp(M, 0, 1f).apply { bottomMargin = dp(76) + bottomInset })
   return root
  }

  val scroll = ScrollView(this).apply { isVerticalScrollBarEnabled = false }
  val listCol = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   setPadding(dp(16), dp(14), dp(16), dp(164) + bottomInset)
  }
  scroll.addView(listCol, FrameLayout.LayoutParams(M, W))

  profiles.forEachIndexed { idx, p ->
   val row = buildSwipeableStationRow(p, p.id == activeId, idx, profiles.size)
   listCol.addView(row, lp(M, W).apply { if (idx > 0) topMargin = dp(2) })
  }

  root.addView(scroll, lp(M, 0, 1f))
  return root
 }

 // server row with swipe-right delete
 private fun buildSwipeableStationRow(profile: StationProfile, selected: Boolean, index: Int, count: Int): View {
  val container = FrameLayout(this)
  val topR = if (index == 0) 14f else 4f
  val botR = if (index == count - 1) 14f else 4f

  val deleteBg = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL or Gravity.START
   background = Theme.corners(this@MainActivity, Theme.deleteRed, topR, topR, botR, botR)
   setPadding(dp(18), 0, dp(18), 0)
   alpha = 0f
  }
  val trashIcon = iconView("trash", Color.WHITE)
  deleteBg.addView(trashIcon, lp(dp(20), dp(20)))
  container.addView(deleteBg, FrameLayout.LayoutParams(M, M))

  val isConnectedThis = ConnectionService.connected && ConnectionService.activeProfileId == profile.id
  val isRunningThis = ConnectionService.running && ConnectionService.activeProfileId == profile.id

  val bgCol = if (selected) Theme.cardSelected else Theme.card
  val row = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   minimumHeight = dp(56)
   background = Theme.groupedCardRipple(this@MainActivity, bgCol, index, count)
   setPadding(dp(14), dp(14), dp(16), dp(14))
  }

  val barIndicator = View(this).apply {
   background = Theme.pill(this@MainActivity, if (selected) Theme.ink else Theme.cardHigh)
  }
  row.addView(barIndicator, lp(dp(3), dp(if (selected) 20 else 14)).apply { marginEnd = dp(14) })

  row.addView(
   label(profile.label, 15f, if (selected) Theme.ink else Theme.inkSecondary, medium = selected).apply {
    setSingleLine()
    ellipsize = TextUtils.TruncateAt.END
   },
   lp(0, W, 1f)
  )

  val statusLabel = when {
   isConnectedThis -> "Активна"
   isRunningThis -> "Сессия"
   selected -> "Выбрана"
   else -> ""
  }
  if (statusLabel.isNotEmpty()) {
   row.addView(
    label(statusLabel, 12f, if (isConnectedThis) Theme.ink else Theme.muted, medium = isConnectedThis).apply {
     setPadding(dp(10), 0, 0, 0)
    },
    lp(W, W)
   )
  }

  container.addView(row, FrameLayout.LayoutParams(M, W))

  val touchSlop = ViewConfiguration.get(this).scaledTouchSlop
  val longPressTimeout = ViewConfiguration.getLongPressTimeout().toLong()
  var downX = 0f
  var downY = 0f
  var swiping = false
  var longPressed = false
  val longPressRunnable = Runnable {
   longPressed = true
   showStationLongPressSheet(profile)
  }

  row.setOnTouchListener { v, ev ->
   when (ev.actionMasked) {
    MotionEvent.ACTION_DOWN -> {
     downX = ev.rawX
     downY = ev.rawY
     swiping = false
     longPressed = false
     handler.postDelayed(longPressRunnable, longPressTimeout)
     true
    }
    MotionEvent.ACTION_MOVE -> {
     val dx = ev.rawX - downX
     val dy = ev.rawY - downY
     if (!swiping && (abs(dx) > touchSlop || abs(dy) > touchSlop)) {
      handler.removeCallbacks(longPressRunnable)
      if (dx > touchSlop && abs(dx) > abs(dy) * 1.2f) {
       swiping = true
       v.parent?.requestDisallowInterceptTouchEvent(true)
      }
     }
     if (swiping) {
      val clamped = dx.coerceAtLeast(0f).coerceAtMost(v.width * 0.72f)
      v.translationX = clamped
      val ratio = (clamped / (v.width * 0.34f).coerceAtLeast(1f)).coerceIn(0f, 1f)
      deleteBg.alpha = ratio
     }
     true
    }
    MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
     handler.removeCallbacks(longPressRunnable)
     v.parent?.requestDisallowInterceptTouchEvent(false)
     if (swiping) {
      val threshold = v.width * 0.34f
      val triggered = ev.actionMasked == MotionEvent.ACTION_UP && v.translationX >= threshold
      v.animate().translationX(0f).setDuration(220).setInterpolator(Theme.springDecelInterpolator).start()
      deleteBg.animate().alpha(0f).setDuration(180).start()
      if (triggered) confirmDeleteStation(profile)
     } else if (!longPressed && ev.actionMasked == MotionEvent.ACTION_UP) {
      if (ConnectionService.running && ConnectionService.activeProfileId != profile.id) {
       toast("Сначала отключите соединение")
      } else if (ProfileStore.active(this@MainActivity)?.id != profile.id) {
       ProfileStore.setActive(this@MainActivity, profile.id)
       showTabPage(0, animateDirection = 0)
      }
     }
     true
    }
    else -> false
   }
  }

  return container
 }

 // settings tab
 private fun buildSettingsTab(): View {
  val root = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
  root.addView(buildTopBar("Настройки"), lp(M, W))

  val scroll = ScrollView(this).apply { isVerticalScrollBarEnabled = false }
  val page = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   setPadding(dp(16), dp(14), dp(16), dp(104) + bottomInset)
  }
  scroll.addView(page, FrameLayout.LayoutParams(M, W))

  val modeIndex = if (SettingsStore.mode(this) == SettingsStore.MODE_PROXY) 1 else 0
  val modeControl = Theme.SegmentedControl(this, listOf("VPN", "PROXY"), modeIndex) { idx ->
   if (ConnectionService.running) {
    toast("Сначала отключите соединение")
    false
   } else {
    SettingsStore.setMode(this, if (idx == 1) SettingsStore.MODE_PROXY else SettingsStore.MODE_VPN)
    true
   }
  }
  page.addView(modeControl, lp(M, dp(42)).apply { bottomMargin = dp(14) })

  val perAppVal = when (SettingsStore.perAppMode(this)) {
   SettingsStore.PER_APP_EXCLUDE -> "Исключено ${SettingsStore.perAppPackages(this).size}"
   SettingsStore.PER_APP_INCLUDE -> "Только ${SettingsStore.perAppPackages(this).size}"
   else -> "Все"
  }
  val routeVal = if (SettingsStore.bypassLan(this)) {
   "LAN, ${SettingsStore.socksPort(this)}"
  } else {
   SettingsStore.socksPort(this).toString()
  }

  settingsRow(page, 0, 2, "Приложения", perAppVal) {
   pushSubPage(
    PerAppScreen.build(this, executor, topInset, bottomInset) {
     popSubPage()
     if (tab == 1) showTabPage(1, animateDirection = 0)
    }
   )
  }
  settingsRow(page, 1, 2, "Маршрутизация", routeVal) {
   showRoutingSheet()
  }

  spacer(page, 14)

  settingsRow(page, 0, 2, "Логи", null) {
   pushSubPage(buildLogsPage())
  }
  settingsSwitchRow(page, 1, 2, "Сохранять лог после отключения", SettingsStore.keepLogAfterDisconnect(this)) {
   SettingsStore.setKeepLogAfterDisconnect(this, it)
  }

  spacer(page, 14)

  settingsRow(page, 0, 3, "Telegram", null) { openUrl("https://t.me/openlibrecommunity") }
  settingsRow(page, 1, 3, "GitHub", null) { openUrl("https://github.com/openlibrecommunity") }
  settingsRow(page, 2, 3, "YARTC", UpdateChecker.currentVersion(this)) { checkUpdatesManual() }

  root.addView(scroll, lp(M, 0, 1f))
  return root
 }

 private fun spacer(parent: LinearLayout, heightDp: Int) {
  parent.addView(View(this), lp(M, dp(heightDp)))
 }

 private fun settingsRow(
  parent: LinearLayout,
  index: Int,
  count: Int,
  title: String,
  trailingValue: String?,
  action: () -> Unit
 ) {
  val r = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   minimumHeight = dp(54)
   setPadding(dp(16), dp(13), dp(14), dp(13))
   background = Theme.groupedCardRipple(this@MainActivity, Theme.card, index, count)
   setOnClickListener { action() }
  }
  r.addView(label(title, 15f, Theme.ink, medium = true), lp(0, W, 1f))
  if (!trailingValue.isNullOrEmpty()) {
   r.addView(label(trailingValue, 13.5f, Theme.muted).apply { setPadding(0, 0, dp(8), 0) }, lp(W, W))
  }
  r.addView(iconView("chevron", Theme.subtle), lp(dp(16), dp(16)))
  parent.addView(r, lp(M, W).apply { if (index > 0) topMargin = dp(2) })
 }

 private fun settingsSwitchRow(
  parent: LinearLayout,
  index: Int,
  count: Int,
  title: String,
  checked: Boolean,
  onChange: (Boolean) -> Unit
 ) {
  val sw = Theme.ExpressiveSwitch(this, checked, onChange)
  val r = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   minimumHeight = dp(54)
   setPadding(dp(16), dp(12), dp(14), dp(12))
   background = Theme.groupedCardRipple(this@MainActivity, Theme.card, index, count)
   setOnClickListener {
    sw.setChecked(!sw.checked, true)
    onChange(sw.checked)
   }
  }
  r.addView(label(title, 15f, Theme.ink, medium = true), lp(0, W, 1f))
  r.addView(sw, lp(W, W).apply { marginStart = dp(12) })
  parent.addView(r, lp(M, W).apply { if (index > 0) topMargin = dp(2) })
 }

 private fun pushSubPage(page: View, onPopped: (() -> Unit)? = null) {
  val w = rootFrame.width.takeIf { it > 0 } ?: resources.displayMetrics.widthPixels
  page.translationX = w.toFloat()
  subPageLayer.addView(page, FrameLayout.LayoutParams(M, M))
  page.animate().translationX(0f).setDuration(260).setInterpolator(Theme.emphasizedInterpolator).start()
  subPageStack.add(page to { onPopped?.invoke() })
 }

 private fun popSubPage() {
  if (subPageStack.isEmpty()) return
  val (page, callback) = subPageStack.removeAt(subPageStack.lastIndex)
  hideKeyboard(page)
  val w = rootFrame.width.takeIf { it > 0 } ?: resources.displayMetrics.widthPixels
  page.animate()
   .translationX(w.toFloat())
   .setDuration(220)
   .setInterpolator(Theme.emphasizedInterpolator)
   .withEndAction {
    subPageLayer.removeView(page)
    callback.invoke()
   }
   .start()
 }

 private fun showSheet(title: String = "", contentBuilder: (close: () -> Unit) -> View): () -> Unit {
  val container = FrameLayout(this).apply { isClickable = true }
  val scrim = View(this).apply {
   setBackgroundColor(0xAD000000.toInt())
   alpha = 0f
  }
  container.addView(scrim, FrameLayout.LayoutParams(M, M))

  val sheet = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   background = Theme.corners(this@MainActivity, Theme.sheetBg, 22f, 22f, 0f, 0f)
   setPadding(dp(20), dp(12), dp(20), dp(20) + bottomInset)
   isClickable = true
  }

  val handle = View(this).apply { background = Theme.pill(this@MainActivity, Theme.cardHigh) }
  sheet.addView(handle, lp(dp(34), dp(4)).apply {
   gravity = Gravity.CENTER_HORIZONTAL
   bottomMargin = dp(16)
  })

  if (title.isNotEmpty()) {
   sheet.addView(
    label(title, 19f, Theme.ink, bold = true).apply { setPadding(dp(2), 0, dp(2), dp(14)) },
    lp(M, W)
   )
  }

  var closed = false
  lateinit var closeFn: () -> Unit
  closeFn = {
   if (!closed) {
    closed = true
    overlayStack.remove(closeFn)
    hideKeyboard(sheet)
    scrim.animate().alpha(0f).setDuration(180).start()
    sheet.animate()
     .translationY((sheet.height.takeIf { it > 0 } ?: dp(400)).toFloat())
     .setDuration(200)
     .setInterpolator(Theme.emphasizedInterpolator)
     .withEndAction { overlayLayer.removeView(container) }
     .start()
   }
  }

  sheet.addView(contentBuilder(closeFn), lp(M, W))
  container.addView(sheet, FrameLayout.LayoutParams(M, W, Gravity.BOTTOM))
  overlayLayer.addView(container, FrameLayout.LayoutParams(M, M))
  overlayStack.add(closeFn)

  scrim.setOnClickListener { closeFn() }

  var startY = 0f
  var dragging = false
  val slop = ViewConfiguration.get(this).scaledTouchSlop
  sheet.setOnTouchListener { v, ev ->
   when (ev.actionMasked) {
    MotionEvent.ACTION_DOWN -> { startY = ev.rawY; dragging = false; true }
    MotionEvent.ACTION_MOVE -> {
     val dy = ev.rawY - startY
     if (!dragging && dy > slop) dragging = true
     if (dragging) {
      val offset = dy.coerceAtLeast(0f)
      v.translationY = offset
      scrim.alpha = (1f - offset / (v.height.coerceAtLeast(1) * 1.1f)).coerceIn(0f, 1f)
     }
     true
    }
    MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
     if (dragging) {
      if (v.translationY > v.height * 0.25f) closeFn()
      else {
       v.animate().translationY(0f).setDuration(200).setInterpolator(Theme.springDecelInterpolator).start()
       scrim.animate().alpha(1f).setDuration(160).start()
      }
     }
     true
    }
    else -> false
   }
  }

  scrim.animate().alpha(1f).setDuration(200).start()
  sheet.translationY = dpf(320f)
  sheet.post {
   if (!closed) {
    sheet.translationY = sheet.height.toFloat()
    sheet.animate().translationY(0f).setDuration(260).setInterpolator(Theme.springDecelInterpolator).start()
   }
  }
  return closeFn
 }

 private fun showModal(
  title: String,
  message: String? = null,
  customView: View? = null,
  positiveText: String? = null,
  positiveDanger: Boolean = false,
  onPositive: ((close: () -> Unit) -> Unit)? = null,
  negativeText: String? = "Отмена",
  onNegative: (() -> Unit)? = null
 ): () -> Unit {
  val container = FrameLayout(this).apply {
   isClickable = true
   setPadding(dp(24), dp(24) + topInset, dp(24), dp(24) + bottomInset)
  }
  val scrim = View(this).apply {
   setBackgroundColor(0xAD000000.toInt())
   alpha = 0f
  }
  overlayLayer.addView(
   FrameLayout(this).also { wrap ->
    wrap.addView(scrim, FrameLayout.LayoutParams(M, M))
    wrap.addView(container, FrameLayout.LayoutParams(M, M))
    val card = LinearLayout(this).apply {
     orientation = LinearLayout.VERTICAL
     background = Theme.shape(this@MainActivity, Theme.sheetBg, 18f, Theme.hairline, 1)
     setPadding(dp(20), dp(20), dp(20), dp(16))
     isClickable = true
    }

    var closed = false
    lateinit var closeFn: () -> Unit
    closeFn = {
     if (!closed) {
      closed = true
      overlayStack.remove(closeFn)
      hideKeyboard(card)
      scrim.animate().alpha(0f).setDuration(150).start()
      card.animate().scaleX(0.94f).scaleY(0.94f).alpha(0f).setDuration(150)
       .withEndAction { overlayLayer.removeView(wrap) }.start()
     }
    }
    overlayStack.add(closeFn)
    scrim.setOnClickListener { closeFn(); onNegative?.invoke() }
    container.setOnClickListener { closeFn(); onNegative?.invoke() }

    if (title.isNotEmpty()) card.addView(label(title, 18f, Theme.ink, bold = true), lp(M, W))
    if (!message.isNullOrEmpty()) {
     card.addView(
      label(message, 13.5f, Theme.muted).apply {
       setLineSpacing(0f, 1.3f)
       setPadding(0, dp(10), 0, 0)
      },
      lp(M, W)
     )
    }
    if (customView != null) card.addView(customView, lp(M, W).apply { topMargin = dp(14) })
    if (positiveText != null || negativeText != null) {
     val actions = LinearLayout(this).apply {
      orientation = LinearLayout.HORIZONTAL
      gravity = Gravity.END
      setPadding(0, dp(18), 0, 0)
     }
     if (negativeText != null) {
      actions.addView(
       Theme.button(this, negativeText, Theme.cardElevated, Theme.ink, 40, 10f) {
        closeFn()
        onNegative?.invoke()
       },
       lp(W, W).apply { if (positiveText != null) marginEnd = dp(8) }
      )
     }
     if (positiveText != null) {
      val bg = if (positiveDanger) Theme.redContainer else Theme.accentFill
      val fg = if (positiveDanger) Theme.onRedContainer else Theme.onAccentFill
      actions.addView(
       Theme.button(this, positiveText, bg, fg, 40, 10f) {
        onPositive?.invoke(closeFn) ?: closeFn()
       },
       lp(W, W)
      )
     }
     card.addView(actions, lp(M, W))
    }

    container.addView(card, FrameLayout.LayoutParams(M, W, Gravity.CENTER))
    scrim.animate().alpha(1f).setDuration(180).start()
    card.scaleX = 0.92f
    card.scaleY = 0.92f
    card.alpha = 0f
    card.animate().scaleX(1f).scaleY(1f).alpha(1f).setDuration(200).setInterpolator(Theme.springDecelInterpolator).start()
   },
   FrameLayout.LayoutParams(M, M)
  )
  return overlayStack.last()
 }

 private fun showStationLongPressSheet(profile: StationProfile) {
  showSheet(profile.label) { close ->
   val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
   val ipRow = LinearLayout(this).apply {
    orientation = LinearLayout.HORIZONTAL
    gravity = Gravity.CENTER_VERTICAL
    background = Theme.shape(this@MainActivity, Theme.cardElevated, 12f)
    setPadding(dp(16), dp(13), dp(16), dp(13))
   }
   ipRow.addView(label("Выходной IP", 14f, Theme.muted), lp(0, W, 1f))
   ipRow.addView(
    TextView(this).apply {
     text = profile.exitIp.ifBlank { "-" }
     textSize = 14f
     typeface = Typeface.MONOSPACE
     setTextColor(Theme.ink)
    },
    lp(W, W)
   )
   col.addView(ipRow, lp(M, W))

   col.addView(
    Theme.button(this, "Переименовать", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     close()
     showRenameModal(profile)
    },
    lp(M, W).apply { topMargin = dp(10) }
   )
   val currentSpeaker = profile.config.optString("speaker", profile.config.optJSONObject("cloud")?.optString("speaker", "") ?: "").trim()
   col.addView(
    Theme.button(
     this,
     if (currentSpeaker.isNotEmpty()) "Колонка: $currentSpeaker" else "Имя колонки для звонка",
     Theme.cardElevated,
     Theme.ink,
     48,
     12f
    ) {
     close()
     showSpeakerModal(profile, currentSpeaker)
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col
  }
 }

 private fun showSpeakerModal(profile: StationProfile, current: String) {
  val wrap = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
  val field = inputField(current, "Имя в Яндекс Доме (пусто = авто)")
  wrap.addView(field, lp(M, W))

  val suggestionsBox = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   visibility = View.GONE
   setPadding(0, dp(10), 0, 0)
  }
  wrap.addView(suggestionsBox, lp(M, W))

  var modalClose: (() -> Unit)? = null
  val token = AccountStore.loadToken(this)
  val xtoken = AccountStore.loadXToken(this)
  if (!token.isNullOrEmpty() || !xtoken.isNullOrEmpty()) {
   executor.execute {
    val speakers = try {
     YandexLogin.fetchAvailableSpeakers(token.orEmpty(), xtoken)
    } catch (_: Exception) {
     emptyList()
    }
    if (speakers.isNotEmpty()) {
     runOnUiThread {
      if (isDestroyed) return@runOnUiThread
      suggestionsBox.removeAllViews()
      suggestionsBox.addView(
       label("Доступные на аккаунте:", 12f, Theme.muted).apply { setPadding(dp(2), 0, 0, dp(6)) },
       lp(M, W)
      )
      for (sp in speakers) {
       suggestionsBox.addView(
        Theme.button(this, sp, Theme.cardElevated, Theme.ink, 40, 10f) {
         ProfileStore.setSpeaker(this, profile.id, sp)
         modalClose?.invoke()
         toast("Колонка: $sp")
         if (tab == 0) showTabPage(0, animateDirection = 0)
        },
        lp(M, W).apply { bottomMargin = dp(6) }
       )
      }
      suggestionsBox.visibility = View.VISIBLE
     }
    }
   }
  }

  modalClose = showModal(
   title = "Имя колонки для звонка",
   message = "Если на аккаунте несколько колонок, выберите нужную или укажите точное имя из Яндекс Дома.",
   customView = wrap,
   positiveText = "Сохранить",
   onPositive = { close ->
    val name = field.text.toString().trim().take(128)
    ProfileStore.setSpeaker(this, profile.id, name)
    close()
    toast(if (name.isEmpty()) "Имя колонки сброшено" else "Колонка: $name")
    if (tab == 0) showTabPage(0, animateDirection = 0)
   }
  )
 }

 private fun showRenameModal(profile: StationProfile) {
  val field = inputField(profile.label, "Название")
  showModal(
   title = "Переименовать",
   customView = field,
   positiveText = "Сохранить",
   onPositive = { close ->
    val name = field.text.toString().trim()
    if (name.isEmpty()) toast("Введите название")
    else {
     ProfileStore.rename(this, profile.id, name)
     close()
     if (tab == 0) showTabPage(0, animateDirection = 0)
    }
   }
  )
 }

 private fun confirmDeleteStation(profile: StationProfile) {
  showModal(
   title = "Удалить «${profile.label}»?",
   positiveText = "Удалить",
   positiveDanger = true,
   onPositive = { close ->
    if (ConnectionService.running && ConnectionService.activeProfileId == profile.id) {
     toast("Сначала отключите соединение")
    } else {
     ProfileStore.remove(this, profile.id)
     close()
     if (tab == 0) showTabPage(0, animateDirection = 0)
    }
   }
  )
 }

 private fun showAddStationSheet() {
  if (ConnectionService.running) {
   toast("Сначала отключите соединение")
   return
  }
  showSheet("Добавить колонку") { close ->
   val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
   col.addView(
    Theme.button(this, "Ссылка подключения", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     close()
     showPasteLinkModal()
    },
    lp(M, W)
   )
   col.addView(
    Theme.button(this, "Импорт файла", Theme.cardElevated, Theme.ink, 48, 12f) {
     close()
     pickFile(101)
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col
  }
 }

 private fun showPasteLinkModal() {
  val field = inputField("", "yartc://pair?...", InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS)
  showModal(
   title = "Ссылка подключения",
   customView = field,
   positiveText = "Далее",
   onPositive = { close ->
    val link = field.text.toString().trim()
    close()
    handlePair(link)
   }
  )
 }

 private fun showAccountLoginSheet() {
  showSheet("Аккаунт") { close ->
   val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
   col.addView(
    Theme.button(this, "Войти в Яндекс", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     close()
     startDirectLogin()
    },
    lp(M, W)
   )
   col.addView(
    Theme.button(this, "Импорт cloud.json", Theme.cardElevated, Theme.ink, 48, 12f) {
     close()
     pickFile(102)
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col
  }
 }

 private fun showProfileSheet(account: AccountProfile) {
  showSheet("") { close ->
   val col = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    gravity = Gravity.CENTER_HORIZONTAL
   }

   val avatar = ImageView(this).apply {
    setImageDrawable(Theme.avatarDrawable(this@MainActivity, account.avatar, account.hasPlus, true))
    scaleType = ImageView.ScaleType.FIT_CENTER
   }
   col.addView(avatar, lp(dp(84), dp(84)))

   col.addView(
    label(account.displayName, 20f, Theme.ink, bold = true).apply {
     gravity = Gravity.CENTER
     setPadding(0, dp(12), 0, dp(8))
    },
    lp(M, W)
   )

   val chips = LinearLayout(this).apply {
    orientation = LinearLayout.HORIZONTAL
    gravity = Gravity.CENTER
    setPadding(0, 0, 0, dp(18))
   }
   if (account.hasPlus) {
    chips.addView(
     label("Плюс", 12f, Theme.ink, medium = true).apply {
      background = Theme.shape(this@MainActivity, Theme.cardElevated, 8f)
      setPadding(dp(10), dp(4), dp(10), dp(4))
     },
     lp(W, W).apply { marginEnd = dp(6) }
    )
   }
   val cloudReady = CloudSdk.hasValidCloud(this)
   chips.addView(
    label(if (cloudReady) "cloud.json готов" else "Нет cloud.json", 12f, if (cloudReady) Theme.inkSecondary else Theme.muted).apply {
     background = Theme.shape(this@MainActivity, Theme.cardElevated, 8f)
     setPadding(dp(10), dp(4), dp(10), dp(4))
    },
    lp(W, W)
   )
   col.addView(chips, lp(M, W))

   col.addView(
    Theme.button(this, "Экспорт cloud.json", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     close()
     work {
      val f = try {
       CloudSdk.exportForAdb(this)
      } catch (_: Exception) {
       val acc = Vault.load(this, "account")
       CloudSdk.prepareOnLogin(this, acc.optString("token"), acc.optString("login"))
      }
      SettingsStore.setCloudSent(this, true)
      "Сохранено: ${f.name}"
     }
    },
    lp(M, W)
   )
   col.addView(
    Theme.button(this, "Импорт cloud.json", Theme.cardElevated, Theme.ink, 48, 12f) {
     close()
     pickFile(102)
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col.addView(
    Theme.button(this, "Выйти", Theme.redContainer, Theme.onRedContainer, 46, 12f) {
     close()
     if (ConnectionService.running) toast("Сначала отключите соединение")
     else {
      AccountStore.clear(this)
      refreshDockAvatar()
     }
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col
  }
 }

 private fun showRoutingSheet() {
  showSheet("Маршрутизация") { close ->
   val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }

   val lanSwitch = Theme.ExpressiveSwitch(this, SettingsStore.bypassLan(this)) {}
   val lanRow = LinearLayout(this).apply {
    orientation = LinearLayout.HORIZONTAL
    gravity = Gravity.CENTER_VERTICAL
    background = Theme.shape(this@MainActivity, Theme.cardElevated, 12f)
    setPadding(dp(16), dp(13), dp(14), dp(13))
    setOnClickListener { lanSwitch.setChecked(!lanSwitch.checked, true) }
   }
   lanRow.addView(label("Обход локальной сети (LAN)", 14.5f, Theme.ink, medium = true), lp(0, W, 1f))
   lanRow.addView(lanSwitch, lp(W, W))
   col.addView(lanRow, lp(M, W))

   col.addView(
    label("Порт SOCKS5", 13f, Theme.muted, medium = true).apply { setPadding(dp(2), dp(14), 0, dp(6)) },
    lp(M, W)
   )
   val portField = inputField(SettingsStore.socksPort(this).toString(), "1088", InputType.TYPE_CLASS_NUMBER)
   col.addView(portField, lp(M, W))

   col.addView(
    Theme.button(this, "Сохранить", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     val p = portField.text.toString().toIntOrNull()
     if (p == null || p !in 1024..65535) {
      toast("Порт 1024-65535")
      return@button
     }
     SettingsStore.setBypassLan(this, lanSwitch.checked)
     SettingsStore.setSocksPort(this, p)
     close()
     if (tab == 1) showTabPage(1, animateDirection = 0)
    },
    lp(M, W).apply { topMargin = dp(14) }
   )
   col
  }
 }

 // logs screen
 private fun buildLogsPage(): View {
  val root = LinearLayout(this).apply {
   orientation = LinearLayout.VERTICAL
   setBackgroundColor(Theme.bg)
   isClickable = true
  }

  val header = LinearLayout(this).apply {
   orientation = LinearLayout.HORIZONTAL
   gravity = Gravity.CENTER_VERTICAL
   setBackgroundColor(Theme.barBg)
   minimumHeight = dp(56)
   setPadding(dp(8), topInset + dp(8), dp(16), dp(10))
  }
  val backBtn = ImageButton(this).apply {
   setImageDrawable(SolarIcon.load(this@MainActivity, "back", Theme.ink))
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(9), dp(9), dp(9), dp(9))
   background = Theme.rippleShape(this@MainActivity, Color.TRANSPARENT, 999f)
   setOnClickListener {
    logTextView = null
    logScrollView = null
    popSubPage()
   }
  }
  header.addView(backBtn, lp(dp(40), dp(40)))
  header.addView(label("Логи", 21f, Theme.ink, bold = true).apply { setPadding(dp(4), 0, 0, 0) }, lp(0, W, 1f))

  val copyBtn = ImageButton(this).apply {
   setImageDrawable(SolarIcon.load(this@MainActivity, "copy", Theme.ink))
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(8), dp(8), dp(8), dp(8))
   background = Theme.rippleShape(this@MainActivity, Theme.cardElevated, 10f)
   setOnClickListener {
    val txt = ConnectionService.logText().ifBlank { "" }
    if (txt.isNotEmpty()) {
     (getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("log", txt))
     toast("Скопировано")
    }
   }
  }
  val clearBtn = ImageButton(this).apply {
   setImageDrawable(SolarIcon.load(this@MainActivity, "trash", Theme.onRedContainer))
   scaleType = ImageView.ScaleType.FIT_CENTER
   setPadding(dp(8), dp(8), dp(8), dp(8))
   background = Theme.rippleShape(this@MainActivity, Theme.redContainer, 10f)
   setOnClickListener {
    ConnectionService.clearLogs()
    refreshLogView()
   }
  }
  header.addView(copyBtn, lp(dp(36), dp(36)).apply { marginEnd = dp(8) })
  header.addView(clearBtn, lp(dp(36), dp(36)))
  root.addView(header, lp(M, W))
  root.addView(View(this).apply { setBackgroundColor(Theme.hairline) }, lp(M, 1))

  val consoleScroll = ScrollView(this).apply {
   background = Theme.shape(this@MainActivity, Color.parseColor("#141414"), 12f, Theme.hairline, 1)
   setPadding(dp(14), dp(14), dp(14), dp(14))
  }
  val tv = TextView(this).apply {
   typeface = Typeface.MONOSPACE
   textSize = 11.5f
   setTextColor(Theme.ink)
   setTextIsSelectable(true)
   setLineSpacing(0f, 1.3f)
  }
  consoleScroll.addView(tv, FrameLayout.LayoutParams(M, W))
  root.addView(consoleScroll, lp(M, 0, 1f).apply { setMargins(dp(16), dp(14), dp(16), dp(16) + bottomInset) })

  logTextView = tv
  logScrollView = consoleScroll
  refreshLogView()
  return root
 }

 private fun refreshLogView() {
  val tv = logTextView ?: return
  val entries = ConnectionService.logEntries()
  if (entries.isEmpty()) {
   tv.text = "Пусто"
   return
  }
  val sb = SpannableStringBuilder()
  for (e in entries) {
   val start = sb.length
   sb.append(e.time).append(" ")
   sb.setSpan(ForegroundColorSpan(Theme.subtle), start, sb.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
   val lvlStart = sb.length
   sb.append(e.level).append(" ")
   val lvlColor = when (e.level) {
    "ERR" -> Theme.logErr
    "WARN" -> Theme.logWarn
    "CORE" -> Theme.muted
    else -> Theme.inkSecondary
   }
   sb.setSpan(ForegroundColorSpan(lvlColor), lvlStart, sb.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
   sb.append(e.message).append("\n")
  }
  tv.text = sb
  logScrollView?.post { logScrollView?.fullScroll(View.FOCUS_DOWN) }
 }

 private fun refreshStatus() {
  val running = ConnectionService.running
  val connected = ConnectionService.connected

  stateText?.let {
   if (it.text.toString() != ConnectionService.status) it.text = ConnectionService.status
   it.setTextColor(
    when {
     connected -> Theme.ink
     running -> Theme.inkSecondary
     else -> Theme.muted
    }
   )
  }

  connectActionBtn?.let { b ->
   val mode = if (running) 1 else 0
   if (mode != connectBtnMode) {
    connectBtnMode = mode
    b.text = if (running) "Отключить" else "Подключить"
    b.setTextColor(if (running) Theme.ink else Theme.onAccentFill)
    b.background = Theme.rippleShape(
     this,
     if (running) Theme.cardSelected else Theme.accentFill,
     10f
    )
   }
   val enabled = !busy && (running || ProfileStore.active(this) != null)
   b.isEnabled = enabled
   b.alpha = if (enabled) 1f else 0.4f
  }

  if (connected && ConnectionService.since > 0) {
   val secs = (SystemClock.elapsedRealtime() - ConnectionService.since) / 1000
   val clock = String.format(Locale.ROOT, "%02d:%02d:%02d", secs / 3600, secs % 3600 / 60, secs % 60)
   timerText?.visibility = View.VISIBLE
   timerText?.text = clock
  } else {
   timerText?.visibility = View.GONE
  }
 }

 private fun toggleConnection() {
  if (ConnectionService.running) {
   startService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.STOP))
  } else {
   startConnection()
  }
 }

 private fun startConnection() {
  if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
   requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 201)
  }
  if (SettingsStore.mode(this) == SettingsStore.MODE_VPN) {
   val consent = VpnService.prepare(this)
   if (consent != null) {
    startActivityForResult(consent, 202)
    return
   }
  }
  launchService()
 }

 private fun launchService() {
  startForegroundService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.START))
 }

 private fun work(action: () -> String) {
  if (busy) return
  busy = true
  refreshStatus()
  executor.execute {
   val result = try {
    action()
   } catch (e: Exception) {
    e.message?.take(160) ?: "Ошибка"
   }
   runOnUiThread {
    if (isDestroyed) return@runOnUiThread
    busy = false
    renderCurrentRoot()
    toast(result)
   }
  }
 }

 private fun handlePair(rawLink: String) {
  val link = rawLink.trim()
  if (ConnectionService.running) {
   toast("Сначала отключите соединение")
   return
  }
  val pin = try {
   Uri.parse(link).getQueryParameter("pin") ?: error("no pin")
  } catch (_: Exception) {
   toast("Некорректная ссылка")
   return
  }
  showModal(
   title = "Привязать колонку?",
   message = "Отпечаток:\n" + pin.chunked(8).joinToString(" "),
   positiveText = "Привязать",
   onPositive = { close ->
    close()
    work {
     val draft = Pairing.prepare(this, link)
     Vault.save(this, draft, "pair_draft")
     if (AccountStore.isLoggedIn(this)) {
      "Добавлена: " + Pairing.finish(this)
     } else {
      runOnUiThread { startDirectLogin(finishPairAfter = true) }
      "Войдите в аккаунт"
     }
    }
   }
  )
 }

 private fun startDirectLogin(finishPairAfter: Boolean = false) {
  if (ConnectionService.running) {
   toast("Сначала отключите соединение")
   return
  }
  if (busy) return
  busy = true
  refreshStatus()
  val generation = ++authGeneration
  val login = YandexLogin(this)
  executor.execute {
   try {
    val link = login.start()
    runOnUiThread {
     if (generation != authGeneration || isDestroyed) return@runOnUiThread
     showLoginSheet(link) {
      authGeneration++
      busy = false
      refreshStatus()
     }
    }
    var done = false
    for (attempt in 0 until 100) {
     if (generation != authGeneration) return@execute
     Thread.sleep(2500)
     if (login.poll()) {
      done = true
      break
     }
    }
    if (!done) {
     runOnUiThread {
      if (generation == authGeneration && !isDestroyed) {
       authGeneration++
       busy = false
       closeLoginOverlay?.invoke()
       closeLoginOverlay = null
       renderCurrentRoot()
       toast("Время ожидания истекло")
      }
     }
     return@execute
    }
    var pairErr: String? = null
    val paired = if (finishPairAfter && Vault.exists(this, "pair_draft")) {
     try {
      ", добавлена " + Pairing.finish(this)
     } catch (e: Exception) {
      pairErr = e.message?.take(120) ?: "ошибка привязки"
      ""
     }
    } else ""
    runOnUiThread {
     if (generation == authGeneration && !isDestroyed) {
      authGeneration++
      busy = false
      closeLoginOverlay?.invoke()
      closeLoginOverlay = null
      renderCurrentRoot()
      toast(if (pairErr != null) "Вход выполнен, но привязка не удалась: $pairErr" else "Вход выполнен$paired")
     }
    }
   } catch (e: Exception) {
    runOnUiThread {
     if (generation == authGeneration && !isDestroyed) {
      busy = false
      authGeneration++
      closeLoginOverlay?.invoke()
      closeLoginOverlay = null
      toast(e.message ?: "Ошибка входа")
      renderCurrentRoot()
     }
    }
   }
  }
 }

 private fun showLoginSheet(link: String, onCancel: () -> Unit) {
  val size = 512
  val bits = QRCodeWriter().encode(link, BarcodeFormat.QR_CODE, size, size)
  val pixels = IntArray(size * size) { if (bits[it % size, it / size]) Color.BLACK else Color.WHITE }
  val bitmap = Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)

  closeLoginOverlay = showSheet("Вход в Яндекс") { close ->
   val col = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    gravity = Gravity.CENTER_HORIZONTAL
   }
   val qrBox = FrameLayout(this).apply {
    background = Theme.shape(this@MainActivity, Color.WHITE, 14f)
    setPadding(dp(12), dp(12), dp(12), dp(12))
   }
   qrBox.addView(ImageView(this).apply {
    setImageBitmap(bitmap)
    scaleType = ImageView.ScaleType.FIT_CENTER
   }, FrameLayout.LayoutParams(dp(196), dp(196), Gravity.CENTER))
   col.addView(qrBox, lp(W, W).apply { bottomMargin = dp(16) })

   col.addView(
    Theme.button(this, "Открыть в браузере", Theme.accentFill, Theme.onAccentFill, 48, 12f) {
     val u = Uri.parse(link)
     val h = u.host?.lowercase()
     if (u.scheme == "https" && (h == "yandex.ru" || h?.endsWith(".yandex.ru") == true || h == "yandex.com" || h?.endsWith(".yandex.com") == true)) {
      startActivity(Intent(Intent.ACTION_VIEW, u))
     }
    },
    lp(M, W)
   )
   col.addView(
    Theme.button(this, "Отмена", Theme.cardElevated, Theme.ink, 46, 12f) {
     close()
     onCancel()
    },
    lp(M, W).apply { topMargin = dp(8) }
   )
   col
  }
 }

 private fun checkUpdatesSilently() {
  if (UpdateChecker.isCustomStationMaxBuild(this)) return
  executor.execute {
   try {
    val rel = UpdateChecker.checkLatest(this) ?: return@execute
    runOnUiThread {
     if (!isDestroyed) showUpdateModal(rel)
    }
   } catch (_: Exception) {
   }
  }
 }

 private fun checkUpdatesManual() {
  toast("Проверка обновлений")
  executor.execute {
   try {
    val rel = UpdateChecker.checkLatest(this)
    runOnUiThread {
     if (isDestroyed) return@runOnUiThread
     if (rel != null) showUpdateModal(rel) else toast("Актуальная версия")
    }
   } catch (_: Exception) {
    runOnUiThread { if (!isDestroyed) toast("Не удалось проверить") }
   }
  }
 }

 private fun showUpdateModal(rel: ReleaseInfo) {
  val msg = if (rel.notes.isNotEmpty()) "${rel.version}\n\n${rel.notes}" else "Версия ${rel.version}"
  showModal(
   title = "Доступно обновление",
   message = msg,
   positiveText = "Скачать",
   onPositive = { close ->
    close()
    openUrl(rel.url)
   },
   negativeText = "Позже"
  )
 }

 private fun openUrl(url: String) {
  try {
   startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
  } catch (_: Exception) {
   toast("Не удалось открыть ссылку")
  }
 }

 private fun pickFile(reqCode: Int) {
  startActivityForResult(
   Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
    type = "*/*"
    addCategory(Intent.CATEGORY_OPENABLE)
   },
   reqCode
  )
 }

 @Deprecated("Deprecated in Android")
 override fun onActivityResult(request: Int, result: Int, data: Intent?) {
  super.onActivityResult(request, result, data)
  if (request == 202) {
   if (result == RESULT_OK) launchService()
   return
  }
  if ((request == 101 || request == 102) && result == RESULT_OK) {
   val uri = data?.data ?: return
   work {
    val bytes = contentResolver.openInputStream(uri)!!.use { stream ->
     val out = java.io.ByteArrayOutputStream()
     val buffer = ByteArray(4096)
     while (true) {
      val n = stream.read(buffer)
      if (n < 0) break
      require(out.size() + n <= 524288)
      out.write(buffer, 0, n)
     }
     out.toByteArray()
    }
    val cfg = try { JSONObject(String(bytes, Charsets.UTF_8)) } catch (_: Exception) { null }
    if (request == 101 && cfg != null && !CloudSdk.isCloudOnlyJson(cfg)) {
     require(bytes.size <= 65536)
     ProfileStore.addOrUpdate(this, cfg)
     Vault.migrate(this)
     "Колонка добавлена"
    } else {
     CloudSdk.importCloud(this, bytes)
     "cloud.json импортирован"
    }
   }
  }
 }
}
