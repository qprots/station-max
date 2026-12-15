package cc.schizoware.alicertc

import android.animation.ValueAnimator
import android.content.Context
import android.content.res.ColorStateList
import android.graphics.*
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.animation.OvershootInterpolator
import android.view.animation.PathInterpolator
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView

// restrained monochrome graphite palette
object Theme {
 val bg = Color.parseColor("#242424")
 val barBg = Color.parseColor("#1A1A1A")
 val dockBg = Color.parseColor("#1B1B1B")
 val card = Color.parseColor("#1C1C1C")
 val cardSelected = Color.parseColor("#2D2D2D")
 val cardElevated = Color.parseColor("#2A2A2A")
 val cardHigh = Color.parseColor("#363636")
 val sheetBg = Color.parseColor("#1E1E1E")
 val hairline = Color.parseColor("#2C2C2C")

 val ink = Color.parseColor("#F0F0F0")
 val inkSecondary = Color.parseColor("#B8B8BC")
 val muted = Color.parseColor("#8A8A8E")
 val subtle = Color.parseColor("#6E6E72")

 val accentFill = Color.parseColor("#EAEAEA")
 val onAccentFill = Color.parseColor("#151515")

 // understated functional colors (swipe delete, danger action, terminal logs)
 val deleteRed = Color.parseColor("#B91C1C")
 val redContainer = Color.parseColor("#2D191B")
 val onRedContainer = Color.parseColor("#E5989B")
 val logWarn = Color.parseColor("#D4A048")
 val logErr = Color.parseColor("#E06C75")

 // yandex plus avatar ring from reference image.png
 val plusGradient = intArrayOf(
  Color.parseColor("#FF5C4D"),
  Color.parseColor("#C056F7"),
  Color.parseColor("#3B82F6"),
  Color.parseColor("#FF5C4D")
 )

 val emphasizedInterpolator = PathInterpolator(0.2f, 0f, 0f, 1f)
 val springDecelInterpolator = PathInterpolator(0.05f, 0.7f, 0.1f, 1f)

 fun dp(c: Context, n: Int) = (c.resources.displayMetrics.density * n + 0.5f).toInt()
 fun dpf(c: Context, n: Float) = c.resources.displayMetrics.density * n

 fun shape(c: Context, color: Int, radiusDp: Float, strokeColor: Int = 0, strokePx: Int = 0): GradientDrawable =
  GradientDrawable().apply {
   setColor(color)
   cornerRadius = dpf(c, radiusDp)
   if (strokeColor != 0 && strokePx > 0) setStroke(strokePx, strokeColor)
  }

 fun corners(c: Context, color: Int, tl: Float, tr: Float, br: Float, bl: Float): GradientDrawable =
  GradientDrawable().apply {
   setColor(color)
   val r1 = dpf(c, tl)
   val r2 = dpf(c, tr)
   val r3 = dpf(c, br)
   val r4 = dpf(c, bl)
   cornerRadii = floatArrayOf(r1, r1, r2, r2, r3, r3, r4, r4)
  }

 fun pill(c: Context, color: Int) = shape(c, color, 999f)

 fun rippleShape(c: Context, color: Int, radiusDp: Float, strokeColor: Int = 0, strokePx: Int = 0): RippleDrawable =
  RippleDrawable(
   ColorStateList.valueOf(0x1FFFFFFF),
   shape(c, color, radiusDp, strokeColor, strokePx),
   shape(c, Color.WHITE, radiusDp)
  )

 fun rippleCorners(c: Context, color: Int, tl: Float, tr: Float, br: Float, bl: Float): RippleDrawable =
  RippleDrawable(
   ColorStateList.valueOf(0x1FFFFFFF),
   corners(c, color, tl, tr, br, bl),
   corners(c, Color.WHITE, tl, tr, br, bl)
  )

 fun groupedCardRipple(c: Context, color: Int, index: Int, count: Int): RippleDrawable {
  val top = if (index == 0) 14f else 4f
  val bot = if (index == count - 1) 14f else 4f
  return rippleCorners(c, color, top, top, bot, bot)
 }

 fun lerpColor(a: Int, b: Int, t: Float): Int {
  val k = t.coerceIn(0f, 1f)
  val r = (Color.red(a) + (Color.red(b) - Color.red(a)) * k).toInt()
  val g = (Color.green(a) + (Color.green(b) - Color.green(a)) * k).toInt()
  val bl = (Color.blue(a) + (Color.blue(b) - Color.blue(a)) * k).toInt()
  return Color.rgb(r, g, bl)
 }

 fun attachSpringPress(v: View, pressedScale: Float = 0.97f) {
  v.setOnTouchListener { view, ev ->
   when (ev.actionMasked) {
    MotionEvent.ACTION_DOWN -> {
     view.animate().scaleX(pressedScale).scaleY(pressedScale).setDuration(90).start()
    }
    MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
     view.animate().scaleX(1f).scaleY(1f).setDuration(200).setInterpolator(OvershootInterpolator(1.4f)).start()
    }
   }
   false
  }
 }

 fun button(
  c: Context,
  title: String,
  bgColor: Int = accentFill,
  textColor: Int = onAccentFill,
  heightDp: Int = 48,
  radiusDp: Float = 12f,
  onClick: () -> Unit
 ): Button = Button(c).apply {
  text = title
  isAllCaps = false
  textSize = 14.5f
  typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
  stateListAnimator = null
  setTextColor(textColor)
  background = rippleShape(c, bgColor, radiusDp)
  minHeight = dp(c, heightDp)
  minimumHeight = dp(c, heightDp)
  setPadding(dp(c, 18), dp(c, 8), dp(c, 18), dp(c, 8))
  attachSpringPress(this, 0.97f)
  setOnClickListener { onClick() }
 }

 class SegmentedControl(
  c: Context,
  options: List<String>,
  initialIndex: Int,
  private val onSelect: (Int) -> Boolean
 ) : FrameLayout(c) {
  private var selected = initialIndex
  private val indicator = View(c).apply {
   background = shape(c, cardSelected, 10f, hairline, 1)
  }
  private val labels = ArrayList<TextView>(options.size)

  init {
   background = shape(c, barBg, 13f)
   val pad = dp(c, 3)
   setPadding(pad, pad, pad, pad)
   addView(indicator, LayoutParams(0, LayoutParams.MATCH_PARENT))

   val row = LinearLayout(c).apply { orientation = LinearLayout.HORIZONTAL }
   options.forEachIndexed { idx, text ->
    val tv = TextView(c).apply {
     this.text = text
     textSize = 13.5f
     typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
     gravity = Gravity.CENTER
     setTextColor(if (idx == selected) ink else muted)
     setOnClickListener { select(idx, true) }
    }
    labels.add(tv)
    row.addView(tv, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f))
   }
   addView(row, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
   post { updateIndicator(false) }
  }

  fun select(idx: Int, notify: Boolean) {
   if (idx == selected) return
   if (notify && !onSelect(idx)) return
   selected = idx
   labels.forEachIndexed { i, tv ->
    tv.setTextColor(if (i == selected) ink else muted)
   }
   updateIndicator(true)
  }

  override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
   super.onSizeChanged(w, h, oldw, oldh)
   post { updateIndicator(false) }
  }

  private fun updateIndicator(animate: Boolean) {
   if (labels.isEmpty() || width == 0) return
   val innerW = width - paddingLeft - paddingRight
   val segW = innerW / labels.size
   val lp = indicator.layoutParams
   if (lp.width != segW) {
    lp.width = segW
    indicator.layoutParams = lp
   }
   val targetX = (selected * segW).toFloat()
   if (animate) {
    indicator.animate().translationX(targetX).setDuration(220).setInterpolator(springDecelInterpolator).start()
   } else {
    indicator.translationX = targetX
   }
  }
 }

 class ExpressiveSwitch(c: Context, initial: Boolean, private val onToggle: (Boolean) -> Unit) : View(c) {
  var checked: Boolean = initial
   private set
  private var progress = if (initial) 1f else 0f
  private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG)
  private val thumbPaint = Paint(Paint.ANTI_ALIAS_FLAG)
  private val rect = RectF()
  private var animator: ValueAnimator? = null

  init {
   isClickable = true
   setOnClickListener {
    setChecked(!checked, true)
    onToggle(checked)
   }
  }

  fun setChecked(v: Boolean, animate: Boolean = true) {
   checked = v
   val target = if (v) 1f else 0f
   animator?.cancel()
   if (!animate) {
    progress = target
    invalidate()
    return
   }
   animator = ValueAnimator.ofFloat(progress, target).apply {
    duration = 200
    interpolator = emphasizedInterpolator
    addUpdateListener {
     progress = it.animatedValue as Float
     invalidate()
    }
    start()
   }
  }

  override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
   setMeasuredDimension(dp(context, 46), dp(context, 26))
  }

  override fun onDraw(canvas: Canvas) {
   val w = width.toFloat()
   val h = height.toFloat()
   val t = progress.coerceIn(0f, 1f)
   val rad = h / 2f

   trackPaint.color = lerpColor(cardHigh, accentFill, t)
   rect.set(0f, 0f, w, h)
   canvas.drawRoundRect(rect, rad, rad, trackPaint)

   val thumbR = dpf(context, 9.5f)
   val startX = h / 2f
   val endX = w - h / 2f
   val cx = startX + (endX - startX) * progress
   thumbPaint.color = lerpColor(muted, onAccentFill, t)
   canvas.drawCircle(cx, h / 2f, thumbR, thumbPaint)
  }
 }

 fun avatarDrawable(c: Context, bitmap: Bitmap?, hasPlus: Boolean, loggedIn: Boolean): Drawable {
  return object : Drawable() {
   private val ringPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
    style = Paint.Style.STROKE
    strokeWidth = dpf(c, 2f)
   }
   private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
    style = Paint.Style.FILL
    color = cardElevated
   }
   private val bmpPaint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
   private val clipPath = Path()

   override fun draw(canvas: Canvas) {
    val b = bounds
    if (b.isEmpty) return
    val cx = b.exactCenterX()
    val cy = b.exactCenterY()
    val r = minOf(b.width(), b.height()) / 2f

    if (loggedIn) {
     val ringPad = dpf(c, 2.8f)
     val innerR = (r - ringPad).coerceAtLeast(1f)
     if (hasPlus) {
      ringPaint.shader = SweepGradient(cx, cy, plusGradient, null)
     } else {
      ringPaint.shader = null
      ringPaint.color = muted
     }
     canvas.drawCircle(cx, cy, r - ringPaint.strokeWidth / 2f, ringPaint)
     canvas.drawCircle(cx, cy, innerR, fillPaint)
     if (bitmap != null && !bitmap.isRecycled) {
      val save = canvas.save()
      clipPath.reset()
      clipPath.addCircle(cx, cy, innerR, Path.Direction.CW)
      canvas.clipPath(clipPath)
      canvas.drawBitmap(bitmap, null, RectF(cx - innerR, cy - innerR, cx + innerR, cy + innerR), bmpPaint)
      canvas.restoreToCount(save)
     } else {
      val icon = SolarIcon.load(c, "user", ink)
      val pad = (innerR * 0.42f).toInt()
      icon.setBounds((cx - innerR + pad).toInt(), (cy - innerR + pad).toInt(), (cx + innerR - pad).toInt(), (cy + innerR - pad).toInt())
      icon.draw(canvas)
     }
    } else {
     fillPaint.color = Color.parseColor("#282828")
     canvas.drawCircle(cx, cy, r, fillPaint)
     fillPaint.color = cardElevated
     val icon = SolarIcon.load(c, "user_plus", muted)
     val pad = (r * 0.40f).toInt()
     icon.setBounds((cx - r + pad).toInt(), (cy - r + pad).toInt(), (cx + r - pad).toInt(), (cy + r - pad).toInt())
     icon.draw(canvas)
    }
   }

   override fun setAlpha(alpha: Int) {
    ringPaint.alpha = alpha
    fillPaint.alpha = alpha
    bmpPaint.alpha = alpha
   }
   override fun setColorFilter(cf: ColorFilter?) { bmpPaint.colorFilter = cf }
   @Deprecated("Deprecated in Android")
   override fun getOpacity() = PixelFormat.TRANSLUCENT
  }
 }
}
