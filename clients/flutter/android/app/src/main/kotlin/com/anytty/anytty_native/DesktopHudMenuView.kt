package com.anytty.app

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min

/**
 * Native session menu. It lives in a touchable PopupWindow above the video and
 * the native HUD, so Flutter no longer needs to paint the menu on Android.
 *
 * The menu is intentionally a modal surface: while it is open the underlying
 * Flutter touch layer is not interactive. Closing or selecting a row dismisses
 * the popup and reports the result through the bridge.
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

    private var title = ""
    private var logicalWidth = 0f
    private var logicalHeight = 0f
    private val items = mutableListOf<Item>()
    private val rowRects = mutableListOf<RectF>()
    private val panelRect = RectF()
    private val closeRect = RectF()
    private var unit = 1f
    private var rowHeight = 0f
    private var headerHeight = 0f
    private var pressedIndex = -1
    private var closePressed = false
    private var touchGuard = false

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(250, 21, 27, 34)
    }
    private val border = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = Color.argb(255, 57, 68, 81)
    }
    private val shadow = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(100, 0, 0, 0)
    }
    private val divider = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = Color.argb(55, 255, 255, 255)
    }
    private val iconPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        color = Color.rgb(230, 237, 243)
    }
    private val labelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.rgb(230, 237, 243)
    }
    private val mutedPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.rgb(139, 152, 165)
    }
    private val trailingPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        textAlign = Paint.Align.RIGHT
        color = Color.rgb(116, 128, 140)
    }
    private val dangerPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.rgb(255, 138, 128)
    }

    init {
        isClickable = true
        isFocusable = false
        isFocusableInTouchMode = false
    }

    fun update(json: String) {
        val state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        title = state.optString("title", "")
        logicalWidth = state.optDouble("width", 0.0).toFloat()
        logicalHeight = state.optDouble("height", 0.0).toFloat()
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

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        layoutMenu()
    }

    fun acquireTouchGuard() {
        touchGuard = true
        alpha = 0f
        invalidate()
    }

    private fun layoutMenu() {
        if (width <= 0 || height <= 0) return
        val sx = if (logicalWidth > 0f) width / logicalWidth else 1f
        val sy = if (logicalHeight > 0f) height / logicalHeight else 1f
        unit = max(0.8f, min(sx, sy))
        headerHeight = 34f * unit
        val top = 10f * unit
        val bottomMargin = 10f * unit
        val widthUnits = 236f * unit
        val panelLeft = max(8f * unit, width - widthUnits - 12f * unit)
        val panelRight = width - 12f * unit
        val availableRows = max(1, items.size)
        val availableHeight = height - top - bottomMargin - headerHeight - 8f * unit
        rowHeight = min(42f * unit, availableHeight / availableRows).coerceAtLeast(28f * unit)
        val panelBottom = top + headerHeight + rowHeight * items.size + 8f * unit
        panelRect.set(panelLeft, top, panelRight, min(height - bottomMargin, panelBottom))
        rowRects.clear()
        var rowTop = top + headerHeight
        for (index in items.indices) {
            val rowBottom = rowTop + rowHeight
            rowRects += RectF(panelRect.left, rowTop, panelRect.right, rowBottom)
            rowTop = rowBottom
        }
        closeRect.set(
            panelRect.right - 38f * unit,
            panelRect.top + 2f * unit,
            panelRect.right - 4f * unit,
            panelRect.top + headerHeight,
        )
        border.strokeWidth = max(1f, unit)
        shadow.color = Color.argb(100, 0, 0, 0)
        iconPaint.strokeWidth = max(1.2f, 1.5f * unit)
        divider.strokeWidth = max(1f, unit)
        labelPaint.textSize = 13f * unit
        mutedPaint.textSize = 11f * unit
        trailingPaint.textSize = 10f * unit
    }

    private fun textBaseline(paint: Paint, centerY: Float): Float {
        val metrics = paint.fontMetrics
        return centerY - (metrics.ascent + metrics.descent) / 2f
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        if (items.isEmpty() || panelRect.isEmpty) return
        layoutMenu()
        canvas.drawColor(Color.argb(88, 0, 0, 0))
        val radius = 14f * unit
        val shadowRect = RectF(panelRect)
        shadowRect.offset(0f, 7f * unit)
        canvas.drawRoundRect(shadowRect, radius, radius, shadow)
        canvas.drawRoundRect(panelRect, radius, radius, fill)
        canvas.drawRoundRect(panelRect, radius, radius, border)

        val headerCenter = panelRect.top + headerHeight / 2f
        mutedPaint.color = Color.rgb(139, 152, 165)
        canvas.drawText(title, panelRect.left + 14f * unit, textBaseline(mutedPaint, headerCenter), mutedPaint)
        iconPaint.color = Color.rgb(139, 152, 165)
        drawClose(canvas, closeRect.centerX(), closeRect.centerY(), 8f * unit)
        if (closePressed) {
            canvas.drawCircle(
                closeRect.centerX(),
                closeRect.centerY(),
                15f * unit,
                Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.argb(30, 255, 255, 255) },
            )
        }

        for (index in items.indices) {
            val item = items[index]
            val rect = rowRects[index]
            if (item.dividerBefore) {
                canvas.drawLine(
                    rect.left + 12f * unit,
                    rect.top,
                    rect.right - 12f * unit,
                    rect.top,
                    divider,
                )
            }
            if (index == pressedIndex) {
                val pressed = RectF(rect)
                pressed.inset(5f * unit, 2f * unit)
                canvas.drawRoundRect(
                    pressed,
                    8f * unit,
                    8f * unit,
                    Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.argb(32, 255, 255, 255) },
                )
            }
            val rowColor = if (item.danger) dangerPaint.color else labelPaint.color
            iconPaint.color = rowColor
            drawIcon(
                canvas,
                item.icon,
                rect.left + 24f * unit,
                rect.centerY(),
                18f * unit,
            )
            labelPaint.color = rowColor
            canvas.drawText(
                item.label,
                rect.left + 43f * unit,
                textBaseline(labelPaint, rect.centerY()),
                labelPaint,
            )
            item.trailing?.let { trailing ->
                trailingPaint.color = if (trailing == "ON") {
                    Color.rgb(94, 234, 212)
                } else {
                    Color.rgb(116, 128, 140)
                }
                canvas.drawText(
                    trailing,
                    rect.right - 14f * unit,
                    textBaseline(trailingPaint, rect.centerY()),
                    trailingPaint,
                )
            }
        }
    }

    private fun drawClose(canvas: Canvas, cx: Float, cy: Float, radius: Float) {
        canvas.drawLine(cx - radius, cy - radius, cx + radius, cy + radius, iconPaint)
        canvas.drawLine(cx + radius, cy - radius, cx - radius, cy + radius, iconPaint)
    }

    private fun drawIcon(canvas: Canvas, icon: String, cx: Float, cy: Float, size: Float) {
        val half = size / 2f
        val left = cx - half
        val top = cy - half
        val right = cx + half
        val bottom = cy + half
        when (icon) {
            "gamepad" -> {
                val body = RectF(left, top + size * 0.18f, right, bottom - size * 0.12f)
                canvas.drawRoundRect(body, size * 0.32f, size * 0.32f, iconPaint)
                canvas.drawCircle(left + size * 0.34f, cy, size * 0.055f, iconPaint)
                canvas.drawCircle(right - size * 0.28f, cy - size * 0.1f, size * 0.055f, iconPaint)
                canvas.drawCircle(right - size * 0.28f, cy + size * 0.1f, size * 0.055f, iconPaint)
            }
            "mouse" -> {
                val body = RectF(cx - size * 0.27f, top, cx + size * 0.27f, bottom)
                canvas.drawOval(body, iconPaint)
                canvas.drawLine(cx, top, cx, cy - size * 0.08f, iconPaint)
            }
            "keyboard" -> {
                val body = RectF(left, top + size * 0.2f, right, bottom - size * 0.2f)
                canvas.drawRoundRect(body, size * 0.14f, size * 0.14f, iconPaint)
                for (index in 0..2) {
                    canvas.drawPoint(left + size * (0.28f + index * 0.22f), cy, iconPaint)
                }
            }
            "settings" -> {
                canvas.drawCircle(cx, cy, size * 0.25f, iconPaint)
                for (index in 0 until 6) {
                    val angle = Math.PI * index / 3.0
                    val start = size * 0.34f
                    val end = size * 0.47f
                    canvas.drawLine(
                        (cx + Math.cos(angle) * start).toFloat(),
                        (cy + Math.sin(angle) * start).toFloat(),
                        (cx + Math.cos(angle) * end).toFloat(),
                        (cy + Math.sin(angle) * end).toFloat(),
                        iconPaint,
                    )
                }
            }
            "display" -> {
                val body = RectF(left, top + size * 0.08f, right, bottom - size * 0.28f)
                canvas.drawRoundRect(body, size * 0.08f, size * 0.08f, iconPaint)
                canvas.drawLine(cx, bottom - size * 0.28f, cx, bottom - size * 0.12f, iconPaint)
                canvas.drawLine(cx - size * 0.24f, bottom - size * 0.12f, cx + size * 0.24f, bottom - size * 0.12f, iconPaint)
            }
            "profiles" -> {
                val path = Path().apply {
                    moveTo(left + size * 0.25f, top)
                    lineTo(right - size * 0.15f, top)
                    lineTo(right - size * 0.15f, bottom)
                    lineTo(cx, bottom - size * 0.24f)
                    lineTo(left + size * 0.25f, bottom)
                    close()
                }
                canvas.drawPath(path, iconPaint)
            }
            "edit" -> {
                canvas.drawCircle(cx, cy, size * 0.12f, iconPaint)
                canvas.drawLine(cx, top, cx, bottom, iconPaint)
                canvas.drawLine(left, cy, right, cy, iconPaint)
                canvas.drawLine(left + size * 0.18f, cy - size * 0.12f, left, cy, iconPaint)
                canvas.drawLine(left + size * 0.18f, cy + size * 0.12f, left, cy, iconPaint)
                canvas.drawLine(right - size * 0.18f, cy - size * 0.12f, right, cy, iconPaint)
                canvas.drawLine(right - size * 0.18f, cy + size * 0.12f, right, cy, iconPaint)
            }
            "power" -> {
                canvas.drawArc(
                    RectF(left, top, right, bottom),
                    300f,
                    300f,
                    false,
                    iconPaint,
                )
                canvas.drawLine(cx, top - size * 0.04f, cx, cy - size * 0.02f, iconPaint)
            }
            "add" -> {
                canvas.drawCircle(cx, cy, size * 0.42f, iconPaint)
                canvas.drawLine(cx - size * 0.2f, cy, cx + size * 0.2f, cy, iconPaint)
                canvas.drawLine(cx, cy - size * 0.2f, cx, cy + size * 0.2f, iconPaint)
            }
            else -> canvas.drawCircle(cx, cy, size * 0.3f, iconPaint)
        }
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (touchGuard) return true
        if (event.keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
            acquireTouchGuard()
            onDismissed()
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (touchGuard) return true
        if (items.isEmpty() || rowRects.isEmpty()) return false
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
                val actionIndex = pressedIndex
                val wasClose = closePressed
                pressedIndex = -1
                closePressed = false
                invalidate()
                // Keep the popup for this event dispatch. Dismissing it inside
                // ACTION_UP can let the same gesture fall through to Flutter
                // and reach the remote desktop as a click.
                performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK)
                post {
                    acquireTouchGuard()
                    when {
                        wasClose -> onDismissed()
                        actionIndex in items.indices -> onAction(items[actionIndex].id)
                        else -> onDismissed()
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
        return false
    }
}
