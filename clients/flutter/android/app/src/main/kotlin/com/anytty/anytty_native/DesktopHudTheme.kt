package com.anytty.app

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.SweepGradient
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.ViewTreeObserver
import android.view.animation.DecelerateInterpolator
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsAnimationCompat
import androidx.core.view.WindowInsetsCompat
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Unified native design system for Android remote-desktop session surfaces.
 *
 * Replaces stock Android widgets (Spinner, RadioButton, Switch, SeekBar, Button)
 * with cohesive obsidian-glass components styled for low-glare desktop streaming.
 */
internal object HudTokens {
    val SCRIM = Color.argb(156, 4, 7, 11)
    val SCRIM_LIGHT = Color.argb(104, 4, 7, 11)
    val PANEL_BG = Color.argb(246, 15, 20, 27)
    val PANEL_BG_ELEVATED = Color.argb(252, 20, 27, 36)
    val CARD_BG = Color.rgb(22, 29, 39)
    val CONTROL_BG = Color.rgb(29, 38, 50)
    val CONTROL_PRESSED = Color.rgb(39, 51, 66)

    val BORDER_SUBTLE = Color.argb(26, 255, 255, 255)
    val BORDER = Color.argb(42, 255, 255, 255)
    val BORDER_STRONG = Color.argb(72, 255, 255, 255)
    val BORDER_ACCENT = Color.argb(175, 45, 212, 191)

    val TEXT_PRIMARY = Color.rgb(241, 245, 249)
    val TEXT_SECONDARY = Color.rgb(148, 163, 184)
    val TEXT_MUTED = Color.rgb(100, 116, 139)

    val ACCENT = Color.rgb(45, 212, 191)
    val ACCENT_BRIGHT = Color.rgb(94, 234, 212)
    val ACCENT_SUBTLE = Color.argb(40, 45, 212, 191)
    val ACCENT_ON = Color.rgb(4, 27, 25)

    val DANGER = Color.rgb(248, 113, 113)
    val DANGER_SUBTLE = Color.argb(42, 248, 113, 113)
    val DANGER_BORDER = Color.argb(100, 248, 113, 113)

    val WARNING = Color.rgb(251, 191, 36)
    val WARNING_SUBTLE = Color.argb(38, 251, 191, 36)

    val SUCCESS = Color.rgb(52, 211, 153)
    val PURPLE = Color.rgb(167, 139, 250)
    val PURPLE_SUBTLE = Color.argb(46, 167, 139, 250)

    val SANS_REGULAR: Typeface = Typeface.create("sans-serif", Typeface.NORMAL)
    val SANS_MEDIUM: Typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
    val SANS_BOLD: Typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
    val MONO_MEDIUM: Typeface = Typeface.create(Typeface.MONOSPACE, Typeface.BOLD)

    fun dp(context: Context, value: Float): Int =
        (value * context.resources.displayMetrics.density).roundToInt()

    fun dpf(context: Context, value: Float): Float =
        value * context.resources.displayMetrics.density

    fun rounded(
        context: Context,
        fill: Int,
        radiusDp: Float,
        stroke: Int = Color.TRANSPARENT,
        strokeDp: Float = 1f,
    ): GradientDrawable = GradientDrawable().apply {
        setColor(fill)
        cornerRadius = dpf(context, radiusDp)
        if (stroke != Color.TRANSPARENT) {
            setStroke(max(1, dp(context, strokeDp)), stroke)
        }
    }

    fun pill(
        context: Context,
        fill: Int,
        stroke: Int = Color.TRANSPARENT,
        strokeDp: Float = 1f,
    ): GradientDrawable = rounded(context, fill, 999f, stroke, strokeDp)

    fun applyPressScale(view: View, scale: Float = 0.965f) {
        view.setOnTouchListener { v, event ->
            when (event.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    v.animate().cancel()
                    v.animate().scaleX(scale).scaleY(scale).alpha(0.86f).setDuration(70).start()
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    v.animate().cancel()
                    v.animate().scaleX(1f).scaleY(1f).alpha(1f).setDuration(110).start()
                }
            }
            false
        }
    }

    fun animatePanelEnter(panel: View, fromRight: Boolean = false, fromBottom: Boolean = false) {
        panel.alpha = 0f
        if (fromRight) {
            panel.translationX = dpf(panel.context, 28f)
        } else if (fromBottom) {
            panel.translationY = dpf(panel.context, 22f)
        } else {
            panel.scaleX = 0.96f
            panel.scaleY = 0.96f
        }
        panel.animate()
            .alpha(1f)
            .translationX(0f)
            .translationY(0f)
            .scaleX(1f)
            .scaleY(1f)
            .setDuration(170)
            .setInterpolator(DecelerateInterpolator(2f))
            .start()
    }

    /**
     * Tracks live Android IME bottom inset on an in-Activity modal view even
     * under `windowSoftInputMode="adjustNothing"`, automatically cleaning up
     * its layout listener when detached.
     */
    fun bindImeBottom(view: View, onImeChanged: (Int) -> Unit) {
        var lastIme = -1
        fun publish(next: Int) {
            if (next != lastIme) {
                lastIme = next
                onImeChanged(next)
            }
        }
        fun syncFromRoot() {
            val insets = ViewCompat.getRootWindowInsets(view) ?: return
            val ime = if (insets.isVisible(WindowInsetsCompat.Type.ime())) {
                insets.getInsets(WindowInsetsCompat.Type.ime()).bottom
            } else {
                0
            }
            publish(ime)
        }
        val layoutListener = ViewTreeObserver.OnGlobalLayoutListener { syncFromRoot() }
        ViewCompat.setOnApplyWindowInsetsListener(view) { _, insets ->
            val ime = if (insets.isVisible(WindowInsetsCompat.Type.ime())) {
                insets.getInsets(WindowInsetsCompat.Type.ime()).bottom
            } else {
                0
            }
            publish(ime)
            insets
        }
        ViewCompat.setWindowInsetsAnimationCallback(
            view,
            object : WindowInsetsAnimationCompat.Callback(DISPATCH_MODE_CONTINUE_ON_SUBTREE) {
                override fun onProgress(
                    insets: WindowInsetsCompat,
                    runningAnimations: MutableList<WindowInsetsAnimationCompat>,
                ): WindowInsetsCompat {
                    publish(insets.getInsets(WindowInsetsCompat.Type.ime()).bottom)
                    return insets
                }

                override fun onEnd(animation: WindowInsetsAnimationCompat) {
                    super.onEnd(animation)
                    syncFromRoot()
                }
            },
        )
        view.addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
            override fun onViewAttachedToWindow(v: View) {
                v.viewTreeObserver.addOnGlobalLayoutListener(layoutListener)
                v.post { syncFromRoot() }
            }

            override fun onViewDetachedFromWindow(v: View) {
                v.viewTreeObserver.removeOnGlobalLayoutListener(layoutListener)
            }
        })
    }
}

/** Custom Canvas-drawn animated toggle switch. */
internal class HudToggleSwitch(
    context: Context,
    initialChecked: Boolean,
    private val onToggle: (Boolean) -> Unit,
) : View(context) {
    private val density = resources.displayMetrics.density
    private var checked = initialChecked
    private var progress = if (initialChecked) 1f else 0f
    private var animator: ValueAnimator? = null
    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val borderPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1f * density
    }
    private val thumbPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val trackRect = RectF()

    init {
        isClickable = true
        setOnClickListener {
            setChecked(!checked, animate = true)
            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            onToggle(checked)
        }
    }

    fun setChecked(value: Boolean, animate: Boolean = false) {
        if (checked == value && animator == null) return
        checked = value
        val target = if (value) 1f else 0f
        animator?.cancel()
        if (animate) {
            animator = ValueAnimator.ofFloat(progress, target).apply {
                duration = 150
                interpolator = DecelerateInterpolator()
                addUpdateListener {
                    progress = it.animatedValue as Float
                    invalidate()
                }
                start()
            }
        } else {
            progress = target
            invalidate()
        }
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        setMeasuredDimension((42f * density).roundToInt(), (24f * density).roundToInt())
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val pad = 1.5f * density
        trackRect.set(pad, pad, width - pad, height - pad)
        val radius = trackRect.height() / 2f
        trackPaint.color = blendColor(HudTokens.CONTROL_BG, HudTokens.ACCENT, progress)
        canvas.drawRoundRect(trackRect, radius, radius, trackPaint)
        borderPaint.color = blendColor(HudTokens.BORDER_STRONG, HudTokens.ACCENT_BRIGHT, progress)
        canvas.drawRoundRect(trackRect, radius, radius, borderPaint)

        val thumbRadius = (trackRect.height() - 6f * density) / 2f
        val startX = trackRect.left + 3f * density + thumbRadius
        val endX = trackRect.right - 3f * density - thumbRadius
        val cx = startX + (endX - startX) * progress
        val cy = trackRect.centerY()
        thumbPaint.color = Color.argb(65, 0, 0, 0)
        canvas.drawCircle(cx, cy + 1f * density, thumbRadius, thumbPaint)
        thumbPaint.color = blendColor(HudTokens.TEXT_SECONDARY, HudTokens.ACCENT_ON, progress)
        canvas.drawCircle(cx, cy, thumbRadius, thumbPaint)
    }

    private fun blendColor(from: Int, to: Int, t: Float): Int {
        val a = (Color.alpha(from) + (Color.alpha(to) - Color.alpha(from)) * t).roundToInt()
        val r = (Color.red(from) + (Color.red(to) - Color.red(from)) * t).roundToInt()
        val g = (Color.green(from) + (Color.green(to) - Color.green(from)) * t).roundToInt()
        val b = (Color.blue(from) + (Color.blue(to) - Color.blue(from)) * t).roundToInt()
        return Color.argb(a, r, g, b)
    }
}

/** Custom Canvas-drawn sleek slider with glowing active track and crisp thumb. */
internal class HudSlider(
    context: Context,
    private val minValue: Float,
    private val maxValue: Float,
    initialValue: Float,
    private val step: Float = 0f,
    private val onChanging: (Float) -> Unit,
    private val onCommitted: (Float) -> Unit,
) : View(context) {
    private val density = resources.displayMetrics.density
    private var currentValue = initialValue.coerceIn(minValue, maxValue)
    private var dragging = false
    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val haloPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val thumbPaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val thumbRingPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 2f * density
        color = HudTokens.ACCENT
    }
    private val rect = RectF()

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        setMeasuredDimension(w, (30f * density).roundToInt())
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val padX = 10f * density
        val trackH = 4.2f * density
        val cy = height / 2f
        val left = padX
        val right = max(padX + 1f, width - padX)
        val fraction = if (maxValue > minValue) {
            ((currentValue - minValue) / (maxValue - minValue)).coerceIn(0f, 1f)
        } else {
            0f
        }
        val thumbX = left + (right - left) * fraction

        rect.set(left, cy - trackH / 2f, right, cy + trackH / 2f)
        trackPaint.color = HudTokens.CONTROL_BG
        canvas.drawRoundRect(rect, trackH / 2f, trackH / 2f, trackPaint)

        rect.set(left, cy - trackH / 2f, max(left + trackH, thumbX), cy + trackH / 2f)
        fillPaint.shader = LinearGradient(
            left, 0f, max(left + 1f, thumbX), 0f,
            HudTokens.ACCENT, HudTokens.ACCENT_BRIGHT, Shader.TileMode.CLAMP,
        )
        canvas.drawRoundRect(rect, trackH / 2f, trackH / 2f, fillPaint)
        fillPaint.shader = null

        val r = (if (dragging) 9f else 7.5f) * density
        if (dragging) {
            haloPaint.color = HudTokens.ACCENT_SUBTLE
            canvas.drawCircle(thumbX, cy, 14f * density, haloPaint)
        }
        thumbPaint.color = HudTokens.TEXT_PRIMARY
        canvas.drawCircle(thumbX, cy, r, thumbPaint)
        canvas.drawCircle(thumbX, cy, r, thumbRingPaint)
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        val padX = 10f * density
        val usable = max(1f, width - padX * 2f)
        fun updateAt(x: Float) {
            val frac = ((x - padX) / usable).coerceIn(0f, 1f)
            var next = minValue + frac * (maxValue - minValue)
            if (step > 0f) {
                next = (minValue + ((next - minValue) / step).roundToInt() * step)
                    .coerceIn(minValue, maxValue)
            }
            if (abs(next - currentValue) > 1e-4f) {
                currentValue = next
                if (step > 0f) performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                onChanging(currentValue)
                invalidate()
            }
        }
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                parent?.requestDisallowInterceptTouchEvent(true)
                dragging = true
                updateAt(event.x)
                invalidate()
                return true
            }
            MotionEvent.ACTION_MOVE -> {
                updateAt(event.x)
                return true
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                parent?.requestDisallowInterceptTouchEvent(false)
                dragging = false
                invalidate()
                onCommitted(currentValue)
                return true
            }
        }
        return super.onTouchEvent(event)
    }
}

/** Crisp vector-drawn circular icon button (no blurry Unicode symbols). */
internal class HudIconButton(
    context: Context,
    private val icon: String,
    private val tint: Int = HudTokens.TEXT_SECONDARY,
    private val bgColor: Int = HudTokens.CONTROL_BG,
    private val borderColor: Int = HudTokens.BORDER_SUBTLE,
    private val sizeDp: Float = 36f,
    private val onClick: () -> Unit,
) : View(context) {
    private val density = resources.displayMetrics.density
    private val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val borderPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1f * density
    }
    private val iconPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        strokeWidth = 1.8f * density
        color = tint
    }
    private val rect = RectF()

    init {
        isClickable = true
        HudTokens.applyPressScale(this, 0.92f)
        setOnClickListener {
            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            onClick()
        }
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val px = (sizeDp * density).roundToInt()
        setMeasuredDimension(px, px)
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val inset = 1f * density
        rect.set(inset, inset, width - inset, height - inset)
        val r = 10f * density
        bgPaint.color = bgColor
        canvas.drawRoundRect(rect, r, r, bgPaint)
        if (borderColor != Color.TRANSPARENT) {
            borderPaint.color = borderColor
            canvas.drawRoundRect(rect, r, r, borderPaint)
        }
        val cx = width / 2f
        val cy = height / 2f
        val s = min(width, height) * 0.22f
        iconPaint.color = tint
        when (icon) {
            "close" -> {
                canvas.drawLine(cx - s, cy - s, cx + s, cy + s, iconPaint)
                canvas.drawLine(cx + s, cy - s, cx - s, cy + s, iconPaint)
            }
            "plus" -> {
                canvas.drawLine(cx - s, cy, cx + s, cy, iconPaint)
                canvas.drawLine(cx, cy - s, cx, cy + s, iconPaint)
            }
            "trash" -> {
                canvas.drawLine(cx - s, cy - s * 0.65f, cx + s, cy - s * 0.65f, iconPaint)
                canvas.drawLine(cx - s * 0.4f, cy - s, cx + s * 0.4f, cy - s, iconPaint)
                val body = RectF(cx - s * 0.72f, cy - s * 0.65f, cx + s * 0.72f, cy + s)
                canvas.drawRoundRect(body, 2f * density, 2f * density, iconPaint)
                canvas.drawLine(cx - s * 0.25f, cy - s * 0.2f, cx - s * 0.25f, cy + s * 0.55f, iconPaint)
                canvas.drawLine(cx + s * 0.25f, cy - s * 0.2f, cx + s * 0.25f, cy + s * 0.55f, iconPaint)
            }
            "edit" -> {
                val p = Path().apply {
                    moveTo(cx - s, cy + s)
                    lineTo(cx - s * 0.7f, cy + s * 0.15f)
                    lineTo(cx + s * 0.45f, cy - s)
                    lineTo(cx + s, cy - s * 0.45f)
                    lineTo(cx - s * 0.15f, cy + s * 0.7f)
                    close()
                }
                canvas.drawPath(p, iconPaint)
            }
            "check" -> {
                val p = Path().apply {
                    moveTo(cx - s, cy + s * 0.05f)
                    lineTo(cx - s * 0.25f, cy + s * 0.75f)
                    lineTo(cx + s, cy - s * 0.65f)
                }
                canvas.drawPath(p, iconPaint)
            }
            "chevronDown" -> {
                val p = Path().apply {
                    moveTo(cx - s, cy - s * 0.35f)
                    lineTo(cx, cy + s * 0.45f)
                    lineTo(cx + s, cy - s * 0.35f)
                }
                canvas.drawPath(p, iconPaint)
            }
            "back" -> {
                val p = Path().apply {
                    moveTo(cx + s * 0.35f, cy - s)
                    lineTo(cx - s * 0.45f, cy)
                    lineTo(cx + s * 0.35f, cy + s)
                }
                canvas.drawPath(p, iconPaint)
            }
        }
    }
}

/** Custom Canvas-drawn smooth rotating arc spinner. */
internal class HudSpinnerView(context: Context) : View(context) {
    private val density = resources.displayMetrics.density
    private var angle = 0f
    private var animator: ValueAnimator? = null
    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 3.2f * density
        color = HudTokens.BORDER
    }
    private val arcPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 3.2f * density
        strokeCap = Paint.Cap.ROUND
    }
    private val rect = RectF()

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        animator?.cancel()
        animator = ValueAnimator.ofFloat(0f, 360f).apply {
            duration = 950
            repeatCount = ValueAnimator.INFINITE
            interpolator = android.view.animation.LinearInterpolator()
            addUpdateListener {
                angle = it.animatedValue as Float
                invalidate()
            }
            start()
        }
    }

    override fun onDetachedFromWindow() {
        animator?.cancel()
        animator = null
        super.onDetachedFromWindow()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val inset = 4f * density
        rect.set(inset, inset, width - inset, height - inset)
        canvas.drawOval(rect, trackPaint)
        canvas.save()
        canvas.rotate(angle, width / 2f, height / 2f)
        arcPaint.shader = SweepGradient(
            width / 2f,
            height / 2f,
            intArrayOf(Color.TRANSPARENT, HudTokens.ACCENT, HudTokens.ACCENT_BRIGHT),
            floatArrayOf(0f, 0.55f, 1f),
        )
        canvas.drawArc(rect, 0f, 270f, false, arcPaint)
        canvas.restore()
    }
}

/** Factory helpers for consistent modern native UI elements. */
internal object HudComponents {
    enum class ButtonVariant { PRIMARY, SECONDARY, DANGER, GHOST }

    fun button(
        context: Context,
        label: String,
        variant: ButtonVariant = ButtonVariant.SECONDARY,
        heightDp: Float = 38f,
        onClick: () -> Unit,
    ): TextView {
        val (bg, border, textColor) = when (variant) {
            ButtonVariant.PRIMARY -> Triple(HudTokens.ACCENT, HudTokens.ACCENT_BRIGHT, HudTokens.ACCENT_ON)
            ButtonVariant.SECONDARY -> Triple(HudTokens.CONTROL_BG, HudTokens.BORDER, HudTokens.TEXT_PRIMARY)
            ButtonVariant.DANGER -> Triple(HudTokens.DANGER_SUBTLE, HudTokens.DANGER_BORDER, HudTokens.DANGER)
            ButtonVariant.GHOST -> Triple(Color.TRANSPARENT, Color.TRANSPARENT, HudTokens.TEXT_SECONDARY)
        }
        return TextView(context).apply {
            text = label
            gravity = Gravity.CENTER
            textSize = 13f
            typeface = HudTokens.SANS_BOLD
            setTextColor(textColor)
            setPadding(HudTokens.dp(context, 13f), 0, HudTokens.dp(context, 13f), 0)
            minHeight = HudTokens.dp(context, heightDp)
            background = HudTokens.rounded(context, bg, 10f, border, 1f)
            isClickable = true
            HudTokens.applyPressScale(this)
            setOnClickListener {
                performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                onClick()
            }
        }
    }

    fun chip(
        context: Context,
        label: String,
        selected: Boolean,
        mono: Boolean = false,
        onClick: () -> Unit,
    ): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        textSize = 11.5f
        typeface = if (mono) HudTokens.MONO_MEDIUM else if (selected) HudTokens.SANS_BOLD else HudTokens.SANS_MEDIUM
        setTextColor(if (selected) HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_PRIMARY)
        setPadding(
            HudTokens.dp(context, 10f),
            HudTokens.dp(context, 5.5f),
            HudTokens.dp(context, 10f),
            HudTokens.dp(context, 5.5f),
        )
        background = HudTokens.rounded(
            context,
            if (selected) HudTokens.ACCENT_SUBTLE else HudTokens.CONTROL_BG,
            8f,
            if (selected) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE,
            1f,
        )
        isClickable = true
        HudTokens.applyPressScale(this, 0.95f)
        setOnClickListener {
            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            onClick()
        }
    }

    fun segmentedBar(
        context: Context,
        options: List<Pair<String, String>>,
        selectedValue: String,
        accentActive: Boolean = false,
        heightDp: Float = 32f,
        onSelected: (String) -> Unit,
    ): LinearLayout {
        val bar = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            background = HudTokens.rounded(context, HudTokens.PANEL_BG_ELEVATED, 10f, HudTokens.BORDER_SUBTLE, 1f)
            val p = HudTokens.dp(context, 2.5f)
            setPadding(p, p, p, p)
        }
        val items = mutableListOf<Pair<String, TextView>>()
        fun refresh(active: String) {
            for ((value, view) in items) {
                val isSelected = value == active
                view.setTextColor(
                    when {
                        isSelected && accentActive -> HudTokens.ACCENT_ON
                        isSelected -> HudTokens.ACCENT_BRIGHT
                        else -> HudTokens.TEXT_SECONDARY
                    },
                )
                view.typeface = if (isSelected) HudTokens.SANS_BOLD else HudTokens.SANS_MEDIUM
                view.background = when {
                    isSelected && accentActive -> HudTokens.rounded(context, HudTokens.ACCENT, 7.5f)
                    isSelected -> HudTokens.rounded(context, HudTokens.CONTROL_PRESSED, 7.5f, HudTokens.BORDER_ACCENT, 1f)
                    else -> null
                }
            }
        }
        for ((value, label) in options) {
            val tv = TextView(context).apply {
                text = label
                gravity = Gravity.CENTER
                textSize = 12f
                isClickable = true
                setOnClickListener {
                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    refresh(value)
                    onSelected(value)
                }
            }
            items += value to tv
            bar.addView(
                tv,
                LinearLayout.LayoutParams(0, HudTokens.dp(context, heightDp), 1f),
            )
        }
        refresh(selectedValue)
        return bar
    }

    fun toggleRow(
        context: Context,
        title: String,
        subtitle: String? = null,
        checked: Boolean,
        onChanged: (Boolean) -> Unit,
    ): LinearLayout {
        val toggle = HudToggleSwitch(context, checked, onChanged)
        return LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, HudTokens.dp(context, 4.5f), 0, HudTokens.dp(context, 4.5f))
            isClickable = true
            setOnClickListener { toggle.performClick() }
            val textCol = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                addView(TextView(context).apply {
                    text = title
                    setTextColor(HudTokens.TEXT_PRIMARY)
                    textSize = 12.5f
                    typeface = HudTokens.SANS_MEDIUM
                })
                if (!subtitle.isNullOrEmpty()) {
                    addView(TextView(context).apply {
                        text = subtitle
                        setTextColor(HudTokens.TEXT_MUTED)
                        textSize = 10.5f
                        typeface = HudTokens.SANS_REGULAR
                    })
                }
            }
            addView(textCol, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
            addView(toggle)
        }
    }

    fun editText(
        context: Context,
        hintText: String,
        initial: String = "",
        mono: Boolean = false,
    ): EditText = EditText(context).apply {
        setText(initial)
        hint = hintText
        setHintTextColor(HudTokens.TEXT_MUTED)
        setTextColor(HudTokens.TEXT_PRIMARY)
        textSize = 13.5f
        typeface = if (mono) HudTokens.MONO_MEDIUM else HudTokens.SANS_REGULAR
        isSingleLine = true
        setPadding(
            HudTokens.dp(context, 12f),
            HudTokens.dp(context, 8f),
            HudTokens.dp(context, 12f),
            HudTokens.dp(context, 8f),
        )
        background = HudTokens.rounded(context, HudTokens.CONTROL_BG, 9f, HudTokens.BORDER, 1f)
        setOnFocusChangeListener { _, hasFocus ->
            background = HudTokens.rounded(
                context,
                HudTokens.CONTROL_BG,
                9f,
                if (hasFocus) HudTokens.BORDER_ACCENT else HudTokens.BORDER,
                if (hasFocus) 1.5f else 1f,
            )
        }
    }

    fun sectionCard(
        context: Context,
        title: String,
        subtitle: String? = null,
        trailingBadge: TextView? = null,
        build: LinearLayout.() -> Unit,
    ): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        background = HudTokens.rounded(context, HudTokens.CARD_BG, 12f, HudTokens.BORDER_SUBTLE, 1f)
        val p = HudTokens.dp(context, 11f)
        setPadding(p, HudTokens.dp(context, 8.5f), p, HudTokens.dp(context, 9.5f))
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val titleCol = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            addView(TextView(context).apply {
                text = title
                setTextColor(HudTokens.TEXT_PRIMARY)
                textSize = 12.5f
                typeface = HudTokens.SANS_BOLD
            })
            if (!subtitle.isNullOrEmpty()) {
                addView(TextView(context).apply {
                    text = subtitle
                    setTextColor(HudTokens.TEXT_MUTED)
                    textSize = 10.5f
                    typeface = HudTokens.SANS_REGULAR
                    setPadding(0, HudTokens.dp(context, 1f), 0, 0)
                })
            }
        }
        header.addView(titleCol, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
        if (trailingBadge != null) header.addView(trailingBadge)
        addView(header)
        val body = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, HudTokens.dp(context, 6.5f), 0, 0)
            build()
        }
        addView(body)
    }

    fun badge(context: Context, text: String, accent: Boolean = true): TextView = TextView(context).apply {
        this.text = text
        textSize = 10.5f
        typeface = HudTokens.MONO_MEDIUM
        setTextColor(if (accent) HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_SECONDARY)
        setPadding(
            HudTokens.dp(context, 7.5f),
            HudTokens.dp(context, 2.5f),
            HudTokens.dp(context, 7.5f),
            HudTokens.dp(context, 2.5f),
        )
        background = HudTokens.pill(
            context,
            if (accent) HudTokens.ACCENT_SUBTLE else HudTokens.CONTROL_BG,
            if (accent) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE,
        )
    }

    fun divider(context: Context): View = View(context).apply {
        setBackgroundColor(HudTokens.BORDER_SUBTLE)
        layoutParams = LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            max(1, HudTokens.dp(context, 1f)),
        ).apply {
            topMargin = HudTokens.dp(context, 3f)
            bottomMargin = HudTokens.dp(context, 3f)
        }
    }

    /** Simple horizontal wrapping row for chips without external dependencies. */
    fun chipWrap(context: Context, views: List<View>, spacingDp: Float = 6f): ViewGroup {
        val gap = HudTokens.dp(context, spacingDp)
        return object : ViewGroup(context) {
            override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
                val maxWidth = MeasureSpec.getSize(widthMeasureSpec)
                var x = 0
                var y = 0
                var rowHeight = 0
                for (i in 0 until childCount) {
                    val child = getChildAt(i)
                    child.measure(
                        MeasureSpec.makeMeasureSpec(maxWidth, MeasureSpec.AT_MOST),
                        MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED),
                    )
                    val cw = child.measuredWidth
                    val ch = child.measuredHeight
                    if (x > 0 && x + cw > maxWidth) {
                        x = 0
                        y += rowHeight + gap
                        rowHeight = 0
                    }
                    x += cw + gap
                    rowHeight = max(rowHeight, ch)
                }
                setMeasuredDimension(maxWidth, y + rowHeight)
            }

            override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
                val maxWidth = r - l
                var x = 0
                var y = 0
                var rowHeight = 0
                for (i in 0 until childCount) {
                    val child = getChildAt(i)
                    val cw = child.measuredWidth
                    val ch = child.measuredHeight
                    if (x > 0 && x + cw > maxWidth) {
                        x = 0
                        y += rowHeight + gap
                        rowHeight = 0
                    }
                    child.layout(x, y, x + cw, y + ch)
                    x += cw + gap
                    rowHeight = max(rowHeight, ch)
                }
            }
        }.apply {
            for (v in views) addView(v)
        }
    }
}
