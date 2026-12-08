package com.anytty.app

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import androidx.core.view.ViewCompat
import org.json.JSONObject
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Native layout editor surface.
 *
 * Renders the gamepad controls and mouse rails directly on its own Canvas at
 * 120fps (with local optimistic geometry updates during drag/resize) and owns
 * selection, drag/4-corner resize, mouse-rail positioning, add-control sheet,
 * and launching the full [DesktopHudInspectorView] binder.
 */
internal class DesktopHudEditorView(
    context: Context,
    private val onGeometry: (id: String, x: Float, y: Float, width: Float, height: Float) -> Unit,
    private val onMouseRail: (side: String, x: Float, y: Float) -> Unit,
    private val onAdd: (kind: String) -> Unit,
    private val onDelete: (id: String) -> Unit,
    private val onInspect: (controlJson: JSONObject, isStick: Boolean) -> Unit,
    private val onReset: () -> Unit,
    private val onDone: () -> Unit,
) : View(context) {
    private val density = resources.displayMetrics.density
    private val touchSlop = 6f * density
    private var state = JSONObject()
    private var selected = ""
    private var dragMode = 0 // 0 none, 1 move control, 2 resize control, 3 move mouse rail
    private var dragCorner = ""
    private var dragStartX = 0f
    private var dragStartY = 0f
    private var dragMoved = false
    private var startX = 0f
    private var startY = 0f
    private var startW = 0f
    private var startH = 0f
    private var liveDimLabel = ""
    private var addOpen = false
    private var openedAddOnDown = false
    private var pressedAddIndex = -1
    private var topCutout = 0f
    private var bottomCutout = 0f
    private var closed = false

    private val toolbarRect = RectF()
    private val toolbarReset = RectF()
    private val toolbarAdd = RectF()
    private val toolbarDone = RectF()
    private val quickBarRect = RectF()
    private val quickInspect = RectF()
    private val quickDelete = RectF()
    private val quickClose = RectF()
    private val addPanelRect = RectF()
    private val addRects = mutableListOf<Pair<String, RectF>>()
    private val handles = mutableListOf<Pair<String, RectF>>()

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
    private val iconPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        strokeWidth = 1.7f * density
    }
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_PRIMARY
        typeface = HudTokens.SANS_MEDIUM
    }
    private val mono = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.ACCENT_BRIGHT
        typeface = HudTokens.MONO_MEDIUM
    }

    private val addOptions = listOf(
        Triple("circleButton", "圆形按键", "常用动作与技能快捷键"),
        Triple("rectButton", "矩形按键", "宽按钮或组合快捷键"),
        Triple("joystick", "键盘摇杆", "四向 WASD / 方向键移动"),
        Triple("dpad", "十字方向键", "四向精准离散触发"),
        Triple("lookStick", "视角摇杆", "模拟鼠标持续平移视角"),
    )

    init {
        isClickable = true
        setBackgroundColor(Color.TRANSPARENT)
        ViewCompat.setOnApplyWindowInsetsListener(this) { _, insets ->
            val cutout = insets.displayCutout
            topCutout = (cutout?.safeInsetTop ?: 0).toFloat()
            bottomCutout = (cutout?.safeInsetBottom ?: 0).toFloat()
            invalidate()
            insets
        }
    }

    fun update(json: String) {
        if (dragMode != 0) return
        val next = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        val prevIds = controlIdSet(state.optJSONObject("config"))
        state = next
        val nextConfig = latestConfig()
        val nextIds = controlIdSet(nextConfig)
        // Auto-select newly added control
        val added = nextIds.firstOrNull { it !in prevIds }
        if (added != null) {
            selected = added
        } else if (selected.isNotEmpty() && !isUtilityId(selected) &&
            findControl(nextConfig, selected) == null
        ) {
            selected = ""
        }
        invalidate()
    }

    fun handleBack(): Boolean {
        if (addOpen) {
            addOpen = false
            invalidate()
            return true
        }
        finish()
        return true
    }

    fun finish() {
        if (closed) return
        closed = true
        onDone()
    }

    private fun controlIdSet(config: JSONObject?): Set<String> {
        if (config == null) return emptySet()
        val out = LinkedHashSet<String>()
        for (key in listOf("buttons", "sticks")) {
            val arr = config.optJSONArray(key) ?: continue
            for (i in 0 until arr.length()) {
                arr.optJSONObject(i)?.optString("id")?.takeIf { it.isNotEmpty() }?.let { out += it }
            }
        }
        return out
    }

    private fun latestConfig(): JSONObject? = state.optJSONObject("config")

    /** Returns (itemJson, isStick). */
    private fun findControl(config: JSONObject?, id: String): Pair<JSONObject, Boolean>? {
        if (config == null || id.isEmpty()) return null
        val buttons = config.optJSONArray("buttons")
        if (buttons != null) {
            for (i in 0 until buttons.length()) {
                val item = buttons.optJSONObject(i) ?: continue
                if (item.optString("id") == id) return item to false
            }
        }
        val sticks = config.optJSONArray("sticks")
        if (sticks != null) {
            for (i in 0 until sticks.length()) {
                val item = sticks.optJSONObject(i) ?: continue
                if (item.optString("id") == id) return item to true
            }
        }
        return null
    }

    private fun logical(isWidth: Boolean): Float {
        val value = state.optDouble(if (isWidth) "width" else "height", 0.0).toFloat()
        return if (value > 0f) value else if (isWidth) width.toFloat() else height.toFloat()
    }

    private fun controlRect(item: JSONObject): RectF {
        val sx = width / logical(true)
        val sy = height / logical(false)
        val cw = item.optDouble("width", 54.0).toFloat() * sx
        val ch = item.optDouble("height", 54.0).toFloat() * sy
        val x = item.optDouble("x", 0.5).toFloat() * width
        var y = item.optDouble("y", 0.5).toFloat() * height
        val topInset = state.optDouble("topInset", 0.0).toFloat() * sy
        if (topInset > 0f) y = max(y, topInset + ch / 2f)
        return RectF(x - cw / 2f, y - ch / 2f, x + cw / 2f, y + ch / 2f)
    }

    private fun mouseRailRect(config: JSONObject, left: Boolean): RectF {
        val key = if (left) "leftMouse" else "rightMouse"
        val cx = config.optDouble("${key}X", if (left) 0.055 else 0.945).toFloat() * width
        val cy = config.optDouble("${key}Y", 0.78).toFloat() * height
        val w = config.optDouble("${key}Width", 0.06).toFloat() * width
        val h = config.optDouble("${key}Height", 0.10).toFloat() * height
        return RectF(cx - w / 2f, cy - h / 2f, cx + w / 2f, cy + h / 2f)
    }

    private fun isUtilityId(id: String): Boolean =
        id == "leftMouse" || id == "rightMouse" ||
            id == "zoomHold" || id == "systemKeyboard" || id == "shortcutKeyboard"

    private fun utilityRect(config: JSONObject, id: String): RectF = when (id) {
        "leftMouse" -> mouseRailRect(config, left = true)
        "rightMouse" -> mouseRailRect(config, left = false)
        else -> DesktopControlCanvas.quickActionRect(
            config,
            width.toFloat(),
            height.toFloat(),
            id,
            width / logical(true),
        )
    }

    private fun utilitySide(id: String): String = when (id) {
        "leftMouse" -> "left"
        "rightMouse" -> "right"
        else -> id
    }

    private fun utilityDefaultPos(id: String): Pair<Double, Double> = when (id) {
        "leftMouse" -> 0.055 to 0.78
        "rightMouse" -> 0.945 to 0.78
        else -> DesktopControlCanvas.quickActionDefaultPos(id)
    }

    private fun utilityTitle(id: String): String = when (id) {
        "leftMouse" -> "左侧鼠标按键"
        "rightMouse" -> "右侧鼠标按键"
        "zoomHold" -> "按住缩放键"
        "systemKeyboard" -> "系统键盘键"
        "shortcutKeyboard" -> "快捷键键盘键"
        else -> "快捷按键"
    }

    private fun allControlRects(config: JSONObject): List<Pair<String, RectF>> {
        val result = mutableListOf<Pair<String, RectF>>()
        for (key in listOf("buttons", "sticks")) {
            val array = config.optJSONArray(key) ?: continue
            for (i in 0 until array.length()) {
                val item = array.optJSONObject(i) ?: continue
                result += item.optString("id") to controlRect(item)
            }
        }
        if (config.optBoolean("showMouseButtons", true)) {
            result += "leftMouse" to mouseRailRect(config, left = true)
            result += "rightMouse" to mouseRailRect(config, left = false)
        }
        if (config.optBoolean("showQuickActions", true)) {
            result += "zoomHold" to utilityRect(config, "zoomHold")
            result += "systemKeyboard" to utilityRect(config, "systemKeyboard")
            result += "shortcutKeyboard" to utilityRect(config, "shortcutKeyboard")
        }
        return result
    }

    private fun baseline(paint: Paint, cy: Float): Float {
        val m = paint.fontMetrics
        return cy - (m.ascent + m.descent) / 2f
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val config = latestConfig() ?: return
        if (!state.optBoolean("visible", true)) return

        // Very light edit-mode backdrop tint so controls stand out
        canvas.drawColor(Color.argb(56, 0, 8, 12))

        // Render the actual controls underneath selection frames & handles
        drawControls(canvas, config)

        // Subtle guides on all editable controls
        val all = allControlRects(config)
        stroke.color = Color.argb(72, 255, 255, 255)
        stroke.strokeWidth = 1f * density
        for ((id, rect) in all) {
            if (id == selected) continue
            canvas.drawRoundRect(rect, 10f * density, 10f * density, stroke)
        }

        // Selected control outline & 4 corner resize handles
        handles.clear()
        if (selected.isNotEmpty()) {
            val isMouseRail = isUtilityId(selected)
            val selRect = if (isMouseRail) {
                utilityRect(config, selected)
            } else {
                findControl(config, selected)?.first?.let { controlRect(it) }
            }
            if (selRect != null) {
                fill.color = Color.argb(34, 45, 212, 191)
                canvas.drawRoundRect(selRect, 11f * density, 11f * density, fill)
                stroke.color = HudTokens.ACCENT_BRIGHT
                stroke.strokeWidth = 2f * density
                canvas.drawRoundRect(selRect, 11f * density, 11f * density, stroke)

                if (!isMouseRail) {
                    val corners = listOf(
                        Triple("tl", selRect.left, selRect.top),
                        Triple("tr", selRect.right, selRect.top),
                        Triple("bl", selRect.left, selRect.bottom),
                        Triple("br", selRect.right, selRect.bottom),
                    )
                    for ((name, hx, hy) in corners) {
                        val hitR = 20f * density
                        handles += name to RectF(hx - hitR, hy - hitR, hx + hitR, hy + hitR)
                        fill.color = HudTokens.TEXT_PRIMARY
                        canvas.drawCircle(hx, hy, 6.5f * density, fill)
                        stroke.color = HudTokens.ACCENT
                        stroke.strokeWidth = 2f * density
                        canvas.drawCircle(hx, hy, 6.5f * density, stroke)
                    }
                }

                if (dragMode != 0 && liveDimLabel.isNotEmpty()) {
                    mono.textSize = 11f * density
                    mono.textAlign = Paint.Align.CENTER
                    val tw = mono.measureText(liveDimLabel) + 16f * density
                    val pillH = 22f * density
                    val py = max(toolbarRect.bottom + 8f * density, selRect.top - pillH - 10f * density)
                    val px = selRect.centerX().coerceIn(tw / 2f + 8f * density, width - tw / 2f - 8f * density)
                    val badgeRect = RectF(px - tw / 2f, py, px + tw / 2f, py + pillH)
                    fill.color = HudTokens.PANEL_BG
                    canvas.drawRoundRect(badgeRect, pillH / 2f, pillH / 2f, fill)
                    stroke.color = HudTokens.BORDER_ACCENT
                    stroke.strokeWidth = 1f * density
                    canvas.drawRoundRect(badgeRect, pillH / 2f, pillH / 2f, stroke)
                    canvas.drawText(liveDimLabel, badgeRect.centerX(), baseline(mono, badgeRect.centerY()), mono)
                }
            }
        }

        drawToolbar(canvas)
        if (selected.isNotEmpty() && !addOpen) drawQuickBar(canvas, config)
        if (addOpen) drawAddSheet(canvas)
    }

    private fun drawControls(canvas: Canvas, config: JSONObject) {
        val sx = width / logical(true)
        val sy = height / logical(false)
        val opacity = config.optDouble("controlOpacity", 1.0).toFloat().coerceIn(0.2f, 1.0f)
        val showBorders = config.optBoolean("showControlBorders", true)
        if (config.optBoolean("showMouseButtons", true)) {
            DesktopControlCanvas.drawMouseRail(
                canvas, config, width.toFloat(), height.toFloat(),
                left = true, sx = sx, down = false,
                opacity = opacity, showBorders = showBorders,
                fill = fill, border = stroke, icon = iconPaint,
            )
            DesktopControlCanvas.drawMouseRail(
                canvas, config, width.toFloat(), height.toFloat(),
                left = false, sx = sx, down = false,
                opacity = opacity, showBorders = showBorders,
                fill = fill, border = stroke, icon = iconPaint,
            )
        }
        if (config.optBoolean("showQuickActions", true)) {
            DesktopControlCanvas.drawQuickAction(
                canvas, config, width.toFloat(), height.toFloat(),
                kind = "zoomHold", label = "缩放", sx = sx,
                active = false, highlighted = false,
                opacity = opacity, showBorders = showBorders,
                fill = fill, border = stroke, icon = iconPaint, text = text,
            )
            DesktopControlCanvas.drawQuickAction(
                canvas, config, width.toFloat(), height.toFloat(),
                kind = "systemKeyboard", label = "输入", sx = sx,
                active = false, highlighted = false,
                opacity = opacity, showBorders = showBorders,
                fill = fill, border = stroke, icon = iconPaint, text = text,
            )
            DesktopControlCanvas.drawQuickAction(
                canvas, config, width.toFloat(), height.toFloat(),
                kind = "shortcutKeyboard", label = "快捷", sx = sx,
                active = false, highlighted = false,
                opacity = opacity, showBorders = showBorders,
                fill = fill, border = stroke, icon = iconPaint, text = text,
            )
        }
        val buttons = config.optJSONArray("buttons")
        if (buttons != null) {
            for (i in 0 until buttons.length()) {
                val item = buttons.optJSONObject(i) ?: continue
                DesktopControlCanvas.drawButton(
                    canvas, item, width.toFloat(), height.toFloat(),
                    sx = sx, sy = sy, pressed = false,
                    opacity = opacity, showBorders = showBorders,
                    fill = fill, border = stroke, text = text,
                )
            }
        }
        val sticks = config.optJSONArray("sticks")
        if (sticks != null) {
            for (i in 0 until sticks.length()) {
                val item = sticks.optJSONObject(i) ?: continue
                DesktopControlCanvas.drawStick(
                    canvas, item, width.toFloat(), height.toFloat(),
                    sx = sx, sy = sy, dx = 0f, dy = 0f,
                    opacity = opacity, showBorders = showBorders,
                    fill = fill, border = stroke, icon = iconPaint,
                    knobFill = fill, knobStroke = stroke,
                )
            }
        }
        text.textAlign = Paint.Align.LEFT
        iconPaint.strokeWidth = 1.7f * density
    }

    private fun drawToolbar(canvas: Canvas) {
        val top = max(10f * density, topCutout + 6f * density)
        val h = 44f * density
        val maxW = min(520f * density, width - 20f * density)
        val left = (width - maxW) / 2f
        toolbarRect.set(left, top, left + maxW, top + h)

        fill.color = HudTokens.PANEL_BG
        canvas.drawRoundRect(toolbarRect, 14f * density, 14f * density, fill)
        stroke.color = HudTokens.BORDER
        stroke.strokeWidth = 1f * density
        canvas.drawRoundRect(toolbarRect, 14f * density, 14f * density, stroke)

        // Left title + hint
        text.textAlign = Paint.Align.LEFT
        text.typeface = HudTokens.SANS_BOLD
        text.color = HudTokens.TEXT_PRIMARY
        text.textSize = 13f * density
        canvas.drawText("编辑布局", toolbarRect.left + 14f * density, baseline(text, toolbarRect.centerY() - 5.5f * density), text)
        text.typeface = HudTokens.SANS_REGULAR
        text.color = HudTokens.TEXT_MUTED
        text.textSize = 10f * density
        canvas.drawText("拖动 · 四角缩放 · 点击配置", toolbarRect.left + 14f * density, baseline(text, toolbarRect.centerY() + 7.5f * density), text)

        // Done pill button
        val doneW = 60f * density
        val btnInset = 6f * density
        toolbarDone.set(toolbarRect.right - doneW - btnInset, toolbarRect.top + btnInset, toolbarRect.right - btnInset, toolbarRect.bottom - btnInset)
        fill.color = HudTokens.ACCENT
        canvas.drawRoundRect(toolbarDone, 9f * density, 9f * density, fill)
        text.typeface = HudTokens.SANS_BOLD
        text.color = HudTokens.ACCENT_ON
        text.textSize = 12f * density
        text.textAlign = Paint.Align.CENTER
        canvas.drawText("完成", toolbarDone.centerX(), baseline(text, toolbarDone.centerY()), text)

        // Add pill button
        val addW = 72f * density
        toolbarAdd.set(toolbarDone.left - addW - 6f * density, toolbarRect.top + btnInset, toolbarDone.left - 6f * density, toolbarRect.bottom - btnInset)
        fill.color = if (addOpen) HudTokens.ACCENT_SUBTLE else HudTokens.CONTROL_BG
        canvas.drawRoundRect(toolbarAdd, 9f * density, 9f * density, fill)
        stroke.color = if (addOpen) HudTokens.BORDER_ACCENT else HudTokens.BORDER
        stroke.strokeWidth = 1f * density
        canvas.drawRoundRect(toolbarAdd, 9f * density, 9f * density, stroke)
        text.color = if (addOpen) HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_PRIMARY
        text.textSize = 12f * density
        canvas.drawText("+ 添加", toolbarAdd.centerX(), baseline(text, toolbarAdd.centerY()), text)

        // Reset pill button
        val resetW = 58f * density
        toolbarReset.set(toolbarAdd.left - resetW - 6f * density, toolbarRect.top + btnInset, toolbarAdd.left - 6f * density, toolbarRect.bottom - btnInset)
        fill.color = HudTokens.DANGER_SUBTLE
        canvas.drawRoundRect(toolbarReset, 9f * density, 9f * density, fill)
        stroke.color = HudTokens.DANGER_BORDER
        stroke.strokeWidth = 1f * density
        canvas.drawRoundRect(toolbarReset, 9f * density, 9f * density, stroke)
        text.color = HudTokens.DANGER
        text.textSize = 12f * density
        canvas.drawText("重置", toolbarReset.centerX(), baseline(text, toolbarReset.centerY()), text)
        text.textAlign = Paint.Align.LEFT
    }

    private fun drawQuickBar(canvas: Canvas, config: JSONObject) {
        val isMouseRail = isUtilityId(selected)
        val control = if (isMouseRail) null else findControl(config, selected)
        if (!isMouseRail && control == null) return

        val barH = 56f * density
        val maxW = min(460f * density, width - 24f * density)
        val left = (width - maxW) / 2f
        val bottom = height - max(14f * density, bottomCutout + 10f * density)
        quickBarRect.set(left, bottom - barH, left + maxW, bottom)

        fill.color = HudTokens.PANEL_BG
        canvas.drawRoundRect(quickBarRect, 16f * density, 16f * density, fill)
        stroke.color = HudTokens.BORDER
        stroke.strokeWidth = 1f * density
        canvas.drawRoundRect(quickBarRect, 16f * density, 16f * density, stroke)

        val titleLabel: String
        val summaryLabel: String
        if (isMouseRail) {
            titleLabel = utilityTitle(selected)
            summaryLabel = "拖动调整位置"
        } else {
            val (item, isStick) = control!!
            titleLabel = item.optString("label", "控件")
            summaryLabel = if (!isStick) {
                DesktopHidKeys.actionSummary(item.optJSONObject("action"))
            } else if (item.optString("kind") == "lookStick") {
                String.format("灵敏度 %.1f×", item.optDouble("sensitivity", 1.0))
            } else {
                val b = item.optJSONObject("bindings")
                listOf("up", "left", "down", "right")
                    .map { DesktopHidKeys.actionSummary(b?.optJSONObject(it)) }
                    .joinToString("/")
            }
        }

        // Control label + summary on the left
        text.textAlign = Paint.Align.LEFT
        text.typeface = HudTokens.SANS_BOLD
        text.color = HudTokens.TEXT_PRIMARY
        text.textSize = 13.5f * density
        canvas.drawText(titleLabel, quickBarRect.left + 16f * density, baseline(text, quickBarRect.centerY() - 7f * density), text)
        mono.textAlign = Paint.Align.LEFT
        mono.textSize = 11f * density
        mono.color = HudTokens.ACCENT_BRIGHT
        canvas.drawText(summaryLabel, quickBarRect.left + 16f * density, baseline(mono, quickBarRect.centerY() + 9f * density), mono)

        val pad = 9f * density
        // Close button
        val closeSize = 36f * density
        quickClose.set(quickBarRect.right - closeSize - pad, quickBarRect.centerY() - closeSize / 2f, quickBarRect.right - pad, quickBarRect.centerY() + closeSize / 2f)
        fill.color = HudTokens.CONTROL_BG
        canvas.drawRoundRect(quickClose, 10f * density, 10f * density, fill)
        iconPaint.color = HudTokens.TEXT_SECONDARY
        val cs = 5.2f * density
        canvas.drawLine(quickClose.centerX() - cs, quickClose.centerY() - cs, quickClose.centerX() + cs, quickClose.centerY() + cs, iconPaint)
        canvas.drawLine(quickClose.centerX() + cs, quickClose.centerY() - cs, quickClose.centerX() - cs, quickClose.centerY() + cs, iconPaint)

        if (!isMouseRail) {
            // Delete button
            val delW = 62f * density
            quickDelete.set(quickClose.left - delW - 8f * density, quickBarRect.top + pad, quickClose.left - 8f * density, quickBarRect.bottom - pad)
            fill.color = HudTokens.DANGER_SUBTLE
            canvas.drawRoundRect(quickDelete, 10f * density, 10f * density, fill)
            stroke.color = HudTokens.DANGER_BORDER
            stroke.strokeWidth = 1f * density
            canvas.drawRoundRect(quickDelete, 10f * density, 10f * density, stroke)
            text.typeface = HudTokens.SANS_BOLD
            text.color = HudTokens.DANGER
            text.textSize = 12.5f * density
            text.textAlign = Paint.Align.CENTER
            canvas.drawText("删除", quickDelete.centerX(), baseline(text, quickDelete.centerY()), text)

            // Inspect / Bind button
            val inspectW = 90f * density
            quickInspect.set(quickDelete.left - inspectW - 8f * density, quickBarRect.top + pad, quickDelete.left - 8f * density, quickBarRect.bottom - pad)
            fill.color = HudTokens.ACCENT
            canvas.drawRoundRect(quickInspect, 10f * density, 10f * density, fill)
            text.color = HudTokens.ACCENT_ON
            canvas.drawText("配置按键", quickInspect.centerX(), baseline(text, quickInspect.centerY()), text)
            text.textAlign = Paint.Align.LEFT
        } else {
            quickDelete.setEmpty()
            quickInspect.setEmpty()
        }
    }

    private fun drawAddSheet(canvas: Canvas) {
        canvas.drawColor(HudTokens.SCRIM_LIGHT)
        val w = min(370f * density, width - 32f * density)
        val headerH = 44f * density
        val rowGap = 6f * density
        val topMin = toolbarRect.bottom + 8f * density
        val availH = max(210f * density, height - topMin - 16f * density)
        val rowH = min(50f * density, (availH - headerH - 14f * density) / addOptions.size - rowGap)
            .coerceAtLeast(38f * density)
        val h = headerH + addOptions.size * (rowH + rowGap) + 12f * density
        val left = (width - w) / 2f
        val top = max(topMin, (height - h) / 2f)
        addPanelRect.set(left, top, left + w, min(height - 12f * density, top + h))

        fill.color = HudTokens.PANEL_BG
        canvas.drawRoundRect(addPanelRect, 20f * density, 20f * density, fill)
        stroke.color = HudTokens.BORDER
        stroke.strokeWidth = 1f * density
        canvas.drawRoundRect(addPanelRect, 20f * density, 20f * density, stroke)

        text.textAlign = Paint.Align.LEFT
        text.typeface = HudTokens.SANS_BOLD
        text.color = HudTokens.TEXT_PRIMARY
        text.textSize = 16.5f * density
        canvas.drawText("添加虚拟控件", addPanelRect.left + 18f * density, baseline(text, addPanelRect.top + headerH / 2f), text)

        addRects.clear()
        var y = addPanelRect.top + headerH
        for ((idx, entry) in addOptions.withIndex()) {
            val (kind, title, desc) = entry
            val row = RectF(addPanelRect.left + 14f * density, y, addPanelRect.right - 14f * density, y + rowH)
            addRects += kind to row
            fill.color = if (idx == pressedAddIndex) HudTokens.CONTROL_PRESSED else HudTokens.CARD_BG
            canvas.drawRoundRect(row, 13f * density, 13f * density, fill)
            stroke.color = if (idx == pressedAddIndex) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE
            stroke.strokeWidth = 1f * density
            canvas.drawRoundRect(row, 13f * density, 13f * density, stroke)

            // Left icon badge
            val iconBox = RectF(row.left + 10f * density, row.centerY() - 16f * density, row.left + 42f * density, row.centerY() + 16f * density)
            fill.color = if (kind == "lookStick") HudTokens.PURPLE_SUBTLE else HudTokens.ACCENT_SUBTLE
            canvas.drawRoundRect(iconBox, 9f * density, 9f * density, fill)
            iconPaint.color = if (kind == "lookStick") HudTokens.PURPLE else HudTokens.ACCENT_BRIGHT
            drawAddKindGlyph(canvas, kind, iconBox.centerX(), iconBox.centerY(), 11f * density)

            text.typeface = HudTokens.SANS_BOLD
            text.color = HudTokens.TEXT_PRIMARY
            text.textSize = 13.5f * density
            canvas.drawText(title, iconBox.right + 12f * density, baseline(text, row.centerY() - 7f * density), text)
            text.typeface = HudTokens.SANS_REGULAR
            text.color = HudTokens.TEXT_MUTED
            text.textSize = 11f * density
            canvas.drawText(desc, iconBox.right + 12f * density, baseline(text, row.centerY() + 9f * density), text)

            y += rowH + 6f * density
        }
    }

    private fun drawAddKindGlyph(canvas: Canvas, kind: String, cx: Float, cy: Float, r: Float) {
        when (kind) {
            "circleButton" -> canvas.drawCircle(cx, cy, r * 0.72f, iconPaint)
            "rectButton" -> canvas.drawRoundRect(RectF(cx - r * 0.85f, cy - r * 0.55f, cx + r * 0.85f, cy + r * 0.55f), 3f * density, 3f * density, iconPaint)
            "dpad" -> {
                canvas.drawLine(cx - r * 0.75f, cy, cx + r * 0.75f, cy, iconPaint)
                canvas.drawLine(cx, cy - r * 0.75f, cx, cy + r * 0.75f, iconPaint)
            }
            "lookStick" -> {
                canvas.drawCircle(cx, cy, r * 0.75f, iconPaint)
                canvas.drawCircle(cx, cy, r * 0.25f, iconPaint)
            }
            else -> {
                canvas.drawCircle(cx, cy, r * 0.8f, iconPaint)
                canvas.drawCircle(cx + r * 0.18f, cy - r * 0.18f, r * 0.28f, iconPaint)
            }
        }
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (closed) return true
        val config = latestConfig() ?: return true
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                dragMoved = false
                if (addOpen) {
                    pressedAddIndex = addRects.indexOfFirst { it.second.contains(event.x, event.y) }
                    invalidate()
                    return true
                }
                if (toolbarDone.contains(event.x, event.y)) {
                    performHapticFeedback(HapticFeedbackConstants.CONFIRM)
                    finish()
                    return true
                }
                if (toolbarReset.contains(event.x, event.y)) {
                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    selected = ""
                    addOpen = false
                    onReset()
                    invalidate()
                    return true
                }
                if (toolbarAdd.contains(event.x, event.y)) {
                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    addOpen = !addOpen
                    openedAddOnDown = addOpen
                    invalidate()
                    return true
                }
                if (selected.isNotEmpty() && quickBarRect.contains(event.x, event.y)) {
                    when {
                        quickInspect.contains(event.x, event.y) -> {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                            findControl(config, selected)?.let { (item, isStick) ->
                                onInspect(JSONObject(item.toString()), isStick)
                            }
                        }
                        quickDelete.contains(event.x, event.y) -> {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                            val target = selected
                            selected = ""
                            onDelete(target)
                            invalidate()
                        }
                        quickClose.contains(event.x, event.y) -> {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                            selected = ""
                            invalidate()
                        }
                    }
                    return true
                }
                // Check 4 corner resize handles first
                for ((corner, rect) in handles) {
                    if (rect.contains(event.x, event.y)) {
                        val item = findControl(config, selected)?.first ?: return true
                        dragMode = 2
                        dragCorner = corner
                        startX = item.optDouble("x", 0.5).toFloat()
                        startY = item.optDouble("y", 0.5).toFloat()
                        startW = item.optDouble("width", 54.0).toFloat()
                        startH = item.optDouble("height", 54.0).toFloat()
                        dragStartX = event.x
                        dragStartY = event.y
                        liveDimLabel = "${startW.roundToInt()}×${startH.roundToInt()}"
                        performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                        invalidate()
                        return true
                    }
                }
                // Hit-test controls (reverse order so top-most wins)
                for ((id, rect) in allControlRects(config).asReversed()) {
                    if (rect.contains(event.x, event.y)) {
                        val wasAlreadySelected = (selected == id)
                        selected = id
                        dragStartX = event.x
                        dragStartY = event.y
                        if (isUtilityId(id)) {
                            dragMode = 3
                            val (defX, defY) = utilityDefaultPos(id)
                            startX = config.optDouble("${id}X", defX).toFloat()
                            startY = config.optDouble("${id}Y", defY).toFloat()
                            liveDimLabel = "${(startX * 100).roundToInt()}%, ${(startY * 100).roundToInt()}%"
                        } else {
                            val item = findControl(config, id)?.first ?: return true
                            dragMode = 1
                            startX = item.optDouble("x", 0.5).toFloat()
                            startY = item.optDouble("y", 0.5).toFloat()
                            startW = item.optDouble("width", 54.0).toFloat()
                            startH = item.optDouble("height", 54.0).toFloat()
                            liveDimLabel = "${(startX * 100).roundToInt()}%, ${(startY * 100).roundToInt()}%"
                        }
                        if (!wasAlreadySelected) {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                        }
                        invalidate()
                        return true
                    }
                }
                // Tap on empty canvas deselects
                selected = ""
                invalidate()
                return true
            }

            MotionEvent.ACTION_MOVE -> {
                if (addOpen) {
                    val nextIdx = addRects.indexOfFirst { it.second.contains(event.x, event.y) }
                    if (nextIdx != pressedAddIndex) {
                        pressedAddIndex = nextIdx
                        invalidate()
                    }
                    return true
                }
                if (dragMode == 0) return true
                val dx = event.x - dragStartX
                val dy = event.y - dragStartY
                if (!dragMoved && hypot(dx, dy) < touchSlop) return true
                dragMoved = true

                val logicalW = logical(true)
                val logicalH = logical(false)
                when (dragMode) {
                    1 -> {
                        val x = (startX + dx / width).coerceIn(0.03f, 0.97f)
                        val y = (startY + dy / height).coerceIn(0.05f, 0.96f)
                        findControl(config, selected)?.first?.apply {
                            put("x", x.toDouble())
                            put("y", y.toDouble())
                        }
                        liveDimLabel = "${(x * 100).roundToInt()}%, ${(y * 100).roundToInt()}%"
                        onGeometry(selected, x, y, startW, startH)
                    }
                    2 -> {
                        val sx = if (dragCorner.contains("l")) -1f else 1f
                        val sy = if (dragCorner.contains("t")) -1f else 1f
                        val found = findControl(config, selected)
                        val isStick = found?.second == true
                        val minSize = if (isStick) 64f else 34f
                        val w = (startW + sx * dx / width * logicalW).coerceIn(minSize, 420f)
                        val h = (startH + sy * dy / height * logicalH).coerceIn(minSize, 420f)
                        val x = (startX + (sx * (w - startW)) / 2f / logicalW).coerceIn(0.03f, 0.97f)
                        val y = (startY + (sy * (h - startH)) / 2f / logicalH).coerceIn(0.05f, 0.96f)
                        found?.first?.apply {
                            put("x", x.toDouble())
                            put("y", y.toDouble())
                            put("width", w.toDouble())
                            put("height", h.toDouble())
                        }
                        liveDimLabel = "${w.roundToInt()}×${h.roundToInt()}"
                        onGeometry(selected, x, y, w, h)
                    }
                    3 -> {
                        val x = (startX + dx / width).coerceIn(0.03f, 0.97f)
                        val y = (startY + dy / height).coerceIn(0.05f, 0.96f)
                        config.put("${selected}X", x.toDouble())
                        config.put("${selected}Y", y.toDouble())
                        liveDimLabel = "${(x * 100).roundToInt()}%, ${(y * 100).roundToInt()}%"
                        onMouseRail(utilitySide(selected), x, y)
                    }
                }
                invalidate()
                return true
            }

            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                if (openedAddOnDown) {
                    openedAddOnDown = false
                    return true
                }
                if (addOpen) {
                    val chosen = pressedAddIndex
                    pressedAddIndex = -1
                    if (event.actionMasked == MotionEvent.ACTION_UP && chosen in addRects.indices) {
                        performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                        val kind = addRects[chosen].first
                        addOpen = false
                        onAdd(kind)
                    } else if (event.actionMasked == MotionEvent.ACTION_UP && !addPanelRect.contains(event.x, event.y)) {
                        addOpen = false
                    }
                    invalidate()
                    return true
                }
                dragMode = 0
                dragCorner = ""
                liveDimLabel = ""
                invalidate()
                return true
            }
        }
        return true
    }
}
