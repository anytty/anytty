package com.anytty.app

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import androidx.core.view.ViewCompat
import org.json.JSONObject
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

/**
 * Refined native session menu drawn directly on Canvas inside [HudModalDialog].
 *
 * Crisp vector icons, pill status badges, obsidian-glass elevation, and smooth
 * slide-in entrance without any stock Android widgets.
 */
internal class DesktopHudMenuView(
    context: Context,
    private val onAction: (String) -> Unit,
    private val onDismissed: () -> Unit,
) : View(context) {
    private data class Item(
        val id: String,
        val label: String,
        val icon: String,
        val trailing: String?,
        val danger: Boolean,
        val dividerBefore: Boolean,
    )

    private val density = resources.displayMetrics.density
    private var title = "会话"
    private val items = mutableListOf<Item>()
    private val rowRects = mutableListOf<RectF>()
    private val panelRect = RectF()
    private val closeRect = RectF()
    private var headerHeight = 0f
    private var rowHeight = 0f
    private var pressedIndex = -1
    private var closePressed = false
    private var rightCutout = 0f
    private var topCutout = 0f
    private var bottomCutout = 0f
    private var closed = false

    private val panelFill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val panelBorder = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = HudTokens.BORDER
        strokeWidth = 1f * density
    }
    private val shadowPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(96, 0, 0, 0)
    }
    private val dividerPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = HudTokens.BORDER_SUBTLE
        strokeWidth = max(1f, density)
    }
    private val highlightPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(34, 255, 255, 255)
    }
    private val pillFill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val pillStroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = max(1f, 0.9f * density)
    }
    private val iconPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        strokeWidth = 1.65f * density
    }
    private val titlePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_MUTED
        typeface = HudTokens.SANS_BOLD
        textSize = 11.5f * density
        letterSpacing = 0.08f
    }
    private val labelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_PRIMARY
        typeface = HudTokens.SANS_MEDIUM
        textSize = 13.5f * density
    }
    private val badgePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        textAlign = Paint.Align.CENTER
        typeface = HudTokens.SANS_BOLD
        textSize = 10.5f * density
    }

    init {
        isClickable = true
        ViewCompat.setOnApplyWindowInsetsListener(this) { _, insets ->
            val cutout = insets.displayCutout
            rightCutout = (cutout?.safeInsetRight ?: 0).toFloat()
            topCutout = (cutout?.safeInsetTop ?: 0).toFloat()
            bottomCutout = (cutout?.safeInsetBottom ?: 0).toFloat()
            layoutMenu()
            invalidate()
            insets
        }
    }

    fun update(json: String) {
        val state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        title = state.optString("title", "会话").ifEmpty { "会话" }
        items.clear()
        val array = state.optJSONArray("items")
        if (array != null) {
            for (index in 0 until array.length()) {
                val item = array.optJSONObject(index) ?: continue
                items += Item(
                    id = item.optString("id", ""),
                    label = item.optString("label", ""),
                    icon = item.optString("icon", ""),
                    trailing = item.optString("trailing", "").ifEmpty { null },
                    danger = item.optBoolean("danger", false),
                    dividerBefore = item.optBoolean("dividerBefore", false),
                )
            }
        }
        layoutMenu()
        invalidate()
    }

    fun animateIn() {
        alpha = 0f
        translationX = 18f * density
        animate()
            .alpha(1f)
            .translationX(0f)
            .setDuration(150)
            .setInterpolator(android.view.animation.DecelerateInterpolator(2f))
            .start()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        layoutMenu()
    }

    private fun layoutMenu() {
        if (width <= 0 || height <= 0 || items.isEmpty()) return
        val margin = 12f * density
        val rightEdge = width - max(margin, rightCutout + 8f * density)
        val panelWidth = min(258f * density, rightEdge - margin)
        val topMargin = max(margin, topCutout + 8f * density)
        val bottomMargin = max(margin, bottomCutout + 8f * density)

        headerHeight = 42f * density
        val verticalPad = 8f * density
        val dividerAllowance = items.count { it.dividerBefore } * (10f * density)
        val availRowsHeight = height - topMargin - bottomMargin - headerHeight - verticalPad * 2f - dividerAllowance
        rowHeight = min(44f * density, availRowsHeight / max(1, items.size)).coerceAtLeast(30f * density)
        val contentHeight = headerHeight + rowHeight * items.size + dividerAllowance + verticalPad
        val panelTop = max(topMargin, (height - contentHeight) / 2f)
        val panelBottom = min(height - bottomMargin, panelTop + contentHeight)
        panelRect.set(rightEdge - panelWidth, panelTop, rightEdge, panelBottom)

        closeRect.set(
            panelRect.right - 38f * density,
            panelRect.top + 6f * density,
            panelRect.right - 8f * density,
            panelRect.top + headerHeight - 6f * density,
        )

        rowRects.clear()
        var y = panelRect.top + headerHeight
        for (item in items) {
            if (item.dividerBefore) y += 10f * density
            rowRects += RectF(panelRect.left, y, panelRect.right, y + rowHeight)
            y += rowHeight
        }
    }

    private fun baseline(paint: Paint, centerY: Float): Float {
        val m = paint.fontMetrics
        return centerY - (m.ascent + m.descent) / 2f
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        if (items.isEmpty() || panelRect.isEmpty) return

        // Soft scrim
        canvas.drawColor(HudTokens.SCRIM_LIGHT)

        // Elevated shadow + obsidian gradient card
        val radius = 18f * density
        val shadow = RectF(panelRect).apply { offset(0f, 8f * density) }
        canvas.drawRoundRect(shadow, radius, radius, shadowPaint)
        panelFill.shader = LinearGradient(
            panelRect.left, panelRect.top, panelRect.left, panelRect.bottom,
            Color.argb(248, 20, 27, 36),
            Color.argb(248, 12, 17, 24),
            Shader.TileMode.CLAMP,
        )
        canvas.drawRoundRect(panelRect, radius, radius, panelFill)
        panelFill.shader = null
        canvas.drawRoundRect(panelRect, radius, radius, panelBorder)

        // Header
        val headerCy = panelRect.top + headerHeight / 2f
        canvas.drawText(title, panelRect.left + 16f * density, baseline(titlePaint, headerCy), titlePaint)
        val closeBg = RectF(closeRect)
        pillFill.color = if (closePressed) HudTokens.CONTROL_PRESSED else HudTokens.CONTROL_BG
        canvas.drawRoundRect(closeBg, 8f * density, 8f * density, pillFill)
        iconPaint.color = HudTokens.TEXT_SECONDARY
        val cs = 5.2f * density
        canvas.drawLine(closeBg.centerX() - cs, closeBg.centerY() - cs, closeBg.centerX() + cs, closeBg.centerY() + cs, iconPaint)
        canvas.drawLine(closeBg.centerX() + cs, closeBg.centerY() - cs, closeBg.centerX() - cs, closeBg.centerY() + cs, iconPaint)

        // Subtle header divider
        canvas.drawLine(
            panelRect.left + 12f * density,
            panelRect.top + headerHeight,
            panelRect.right - 12f * density,
            panelRect.top + headerHeight,
            dividerPaint,
        )

        // Menu items
        for (index in items.indices) {
            val item = items[index]
            val rect = rowRects[index]
            if (item.dividerBefore) {
                val dy = rect.top - 5f * density
                canvas.drawLine(
                    rect.left + 14f * density,
                    dy,
                    rect.right - 14f * density,
                    dy,
                    dividerPaint,
                )
            }
            if (index == pressedIndex) {
                val pressed = RectF(rect).apply { inset(6f * density, 2f * density) }
                highlightPaint.color = if (item.danger) HudTokens.DANGER_SUBTLE else Color.argb(28, 255, 255, 255)
                canvas.drawRoundRect(pressed, 10f * density, 10f * density, highlightPaint)
            }

            val isOn = item.trailing == "ON"
            val iconColor = when {
                item.danger -> HudTokens.DANGER
                isOn -> HudTokens.ACCENT_BRIGHT
                else -> HudTokens.TEXT_SECONDARY
            }
            val textColor = if (item.danger) HudTokens.DANGER else HudTokens.TEXT_PRIMARY

            iconPaint.color = iconColor
            drawIcon(canvas, item.icon, rect.left + 25f * density, rect.centerY(), 17f * density)

            labelPaint.color = textColor
            canvas.drawText(
                item.label,
                rect.left + 44f * density,
                baseline(labelPaint, rect.centerY()),
                labelPaint,
            )

            item.trailing?.let { trailing ->
                val textW = badgePaint.measureText(trailing)
                val pillW = max(36f * density, textW + 14f * density)
                val pillH = 20f * density
                val pill = RectF(
                    rect.right - 14f * density - pillW,
                    rect.centerY() - pillH / 2f,
                    rect.right - 14f * density,
                    rect.centerY() + pillH / 2f,
                )
                pillFill.color = when {
                    trailing == "ON" -> HudTokens.ACCENT_SUBTLE
                    trailing == "OFF" -> HudTokens.CONTROL_BG
                    else -> HudTokens.CONTROL_BG
                }
                pillStroke.color = when {
                    trailing == "ON" -> HudTokens.BORDER_ACCENT
                    else -> HudTokens.BORDER_SUBTLE
                }
                canvas.drawRoundRect(pill, pillH / 2f, pillH / 2f, pillFill)
                canvas.drawRoundRect(pill, pillH / 2f, pillH / 2f, pillStroke)
                badgePaint.color = if (trailing == "ON") HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_SECONDARY
                canvas.drawText(trailing, pill.centerX(), baseline(badgePaint, pill.centerY()), badgePaint)
            }
        }
    }

    private fun drawIcon(canvas: Canvas, icon: String, cx: Float, cy: Float, size: Float) {
        val half = size / 2f
        val left = cx - half
        val top = cy - half
        val right = cx + half
        val bottom = cy + half
        when (icon) {
            "gamepad" -> {
                val body = RectF(left, top + size * 0.16f, right, bottom - size * 0.12f)
                canvas.drawRoundRect(body, size * 0.34f, size * 0.34f, iconPaint)
                canvas.drawLine(left + size * 0.25f, cy, left + size * 0.43f, cy, iconPaint)
                canvas.drawLine(left + size * 0.34f, cy - size * 0.09f, left + size * 0.34f, cy + size * 0.09f, iconPaint)
                canvas.drawPoint(right - size * 0.26f, cy - size * 0.09f, iconPaint)
                canvas.drawPoint(right - size * 0.26f, cy + size * 0.09f, iconPaint)
            }
            "mouse" -> {
                val body = RectF(cx - size * 0.28f, top, cx + size * 0.28f, bottom)
                canvas.drawRoundRect(body, size * 0.28f, size * 0.28f, iconPaint)
                canvas.drawLine(cx, top + size * 0.12f, cx, cy - size * 0.06f, iconPaint)
            }
            "keyboard" -> {
                val body = RectF(left, top + size * 0.18f, right, bottom - size * 0.18f)
                canvas.drawRoundRect(body, size * 0.16f, size * 0.16f, iconPaint)
                canvas.drawLine(left + size * 0.28f, bottom - size * 0.34f, right - size * 0.28f, bottom - size * 0.34f, iconPaint)
                for (i in 0..2) {
                    canvas.drawPoint(left + size * (0.28f + i * 0.22f), top + size * 0.42f, iconPaint)
                }
            }
            "settings" -> {
                canvas.drawCircle(cx, cy, size * 0.22f, iconPaint)
                for (i in 0 until 6) {
                    val a = Math.PI * i / 3.0
                    val s = size * 0.33f
                    val e = size * 0.46f
                    canvas.drawLine(
                        (cx + cos(a) * s).toFloat(),
                        (cy + sin(a) * s).toFloat(),
                        (cx + cos(a) * e).toFloat(),
                        (cy + sin(a) * e).toFloat(),
                        iconPaint,
                    )
                }
            }
            "display" -> {
                val body = RectF(left, top + size * 0.08f, right, bottom - size * 0.28f)
                canvas.drawRoundRect(body, size * 0.12f, size * 0.12f, iconPaint)
                canvas.drawLine(cx, bottom - size * 0.28f, cx, bottom - size * 0.10f, iconPaint)
                canvas.drawLine(cx - size * 0.24f, bottom - size * 0.10f, cx + size * 0.24f, bottom - size * 0.10f, iconPaint)
            }
            "profiles" -> {
                val path = Path().apply {
                    moveTo(left + size * 0.22f, top + size * 0.04f)
                    lineTo(right - size * 0.22f, top + size * 0.04f)
                    lineTo(right - size * 0.22f, bottom - size * 0.04f)
                    lineTo(cx, bottom - size * 0.28f)
                    lineTo(left + size * 0.22f, bottom - size * 0.04f)
                    close()
                }
                canvas.drawPath(path, iconPaint)
            }
            "edit" -> {
                canvas.drawLine(cx, top, cx, bottom, iconPaint)
                canvas.drawLine(left, cy, right, cy, iconPaint)
                canvas.drawCircle(cx, cy, size * 0.14f, iconPaint)
            }
            "power" -> {
                canvas.drawArc(RectF(left + size * 0.06f, top + size * 0.06f, right - size * 0.06f, bottom - size * 0.06f), 305f, 290f, false, iconPaint)
                canvas.drawLine(cx, top, cx, cy, iconPaint)
            }
            "add" -> {
                canvas.drawCircle(cx, cy, size * 0.44f, iconPaint)
                canvas.drawLine(cx - size * 0.20f, cy, cx + size * 0.20f, cy, iconPaint)
                canvas.drawLine(cx, cy - size * 0.20f, cx, cy + size * 0.20f, iconPaint)
            }
            else -> canvas.drawCircle(cx, cy, size * 0.28f, iconPaint)
        }
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (closed) return true
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                closePressed = closeRect.contains(event.x, event.y)
                pressedIndex = rowRects.indexOfFirst { it.contains(event.x, event.y) }
                invalidate()
                return true
            }
            MotionEvent.ACTION_MOVE -> {
                val nextClose = closeRect.contains(event.x, event.y)
                val nextPressed = rowRects.indexOfFirst { it.contains(event.x, event.y) }
                if (nextClose != closePressed || nextPressed != pressedIndex) {
                    closePressed = nextClose
                    pressedIndex = nextPressed
                    invalidate()
                }
                return true
            }
            MotionEvent.ACTION_UP -> {
                val actionIdx = pressedIndex
                val wasClose = closePressed
                val outside = !panelRect.contains(event.x, event.y)
                pressedIndex = -1
                closePressed = false
                invalidate()
                if (wasClose || outside || actionIdx in items.indices) {
                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    closed = true
                    post {
                        when {
                            actionIdx in items.indices -> onAction(items[actionIdx].id)
                            else -> onDismissed()
                        }
                    }
                }
                return true
            }
            MotionEvent.ACTION_CANCEL -> {
                pressedIndex = -1
                closePressed = false
                invalidate()
                return true
            }
        }
        return true
    }
}
