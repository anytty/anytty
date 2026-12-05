package com.anytty.app

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

/**
 * Native layout editor. The gamepad visuals stay in the HUD; this transparent
 * surface owns selection, drag/resize gestures, the native toolbar and binder.
 */
internal class DesktopHudEditorView(
    context: Context,
    private val onGeometry: (id: String, x: Float, y: Float, width: Float, height: Float) -> Unit,
    private val onAdd: (kind: String) -> Unit,
    private val onDelete: (id: String) -> Unit,
    private val onBind: (id: String, keyCode: Int) -> Unit,
    private val onDone: () -> Unit,
) : View(context) {
    private val unit = resources.displayMetrics.density
    private var state = JSONObject()
    private var selected = ""
    private var dragMode = 0 // 0 none, 1 move, 2 resize
    private var dragCorner = ""
    private var dragStartX = 0f
    private var dragStartY = 0f
    private var startX = 0f
    private var startY = 0f
    private var startW = 0f
    private var startH = 0f
    private var captureBind = false
    private var addOpen = false
    private var toolbarDone = RectF()
    private var toolbarAdd = RectF()
    private var binderBind = RectF()
    private var binderDelete = RectF()
    private var binderClose = RectF()
    private var addRects = mutableListOf<Pair<String, RectF>>()
    private val handles = mutableListOf<Pair<String, RectF>>()
    private val panel = RectF()
    private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        textAlign = Paint.Align.LEFT
    }
    private val accent = Color.rgb(50, 213, 208)
    private val dark = Color.rgb(21, 27, 34)
    private val line = Color.rgb(57, 68, 81)

    init {
        isFocusable = true
        isFocusableInTouchMode = true
        setBackgroundColor(Color.TRANSPARENT)
    }

    fun update(json: String) {
        state = try { JSONObject(json) } catch (_: Throwable) { JSONObject() }
        if (latestConfig()?.let { findById(it, selected) } == null) selected = ""
        invalidate()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        invalidate()
    }

    private fun latestConfig(): JSONObject? = state.optJSONObject("config")

    private fun findById(config: JSONObject?, id: String): JSONObject? {
        if (config == null || id.isEmpty()) return null
        for (key in listOf("buttons", "sticks")) {
            val array = config.optJSONArray(key) ?: continue
            for (i in 0 until array.length()) {
                val item = array.optJSONObject(i) ?: continue
                if (item.optString("id") == id) return item
            }
        }
        return null
    }

    private fun logical(width: Boolean): Float {
        val value = state.optDouble(if (width) "width" else "height", 0.0).toFloat()
        return if (value > 0f) value else if (width) getWidth().toFloat() else getHeight().toFloat()
    }

    private fun controlRect(item: JSONObject): RectF {
        val sx = getWidth() / logical(true)
        val sy = getHeight() / logical(false)
        val cw = item.optDouble("width", 54.0).toFloat() * sx
        val ch = item.optDouble("height", 54.0).toFloat() * sy
        var x = item.optDouble("x", 0.5).toFloat() * getWidth()
        var y = item.optDouble("y", 0.5).toFloat() * getHeight()
        val topInset = state.optDouble("topInset", 0.0).toFloat() * sy
        if (topInset > 0f) y = max(y, topInset + ch / 2f)
        return RectF(x - cw / 2f, y - ch / 2f, x + cw / 2f, y + ch / 2f)
    }

    private fun allControls(): List<Pair<String, RectF>> {
        val config = latestConfig() ?: return emptyList()
        val result = mutableListOf<Pair<String, RectF>>()
        for (key in listOf("buttons", "sticks")) {
            val array = config.optJSONArray(key) ?: continue
            for (i in 0 until array.length()) {
                val item = array.optJSONObject(i) ?: continue
                result += item.optString("id") to controlRect(item)
            }
        }
        return result
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val config = latestConfig() ?: return
        if (state.optBoolean("visible", true).not()) return
        drawToolbar(canvas)
        val selectedRect = selected.takeIf { it.isNotEmpty() }?.let { findById(config, it) }?.let { controlRect(it) }
        if (selectedRect != null) {
            stroke.color = accent
            stroke.strokeWidth = 2f * unit
            canvas.drawRoundRect(selectedRect, 9f * unit, 9f * unit, stroke)
            handles.clear()
            for ((name, x, y) in listOf(
                Triple("tl", selectedRect.left, selectedRect.top),
                Triple("tr", selectedRect.right, selectedRect.top),
                Triple("bl", selectedRect.left, selectedRect.bottom),
                Triple("br", selectedRect.right, selectedRect.bottom),
            )) {
                val r = RectF(x - 10f * unit, y - 10f * unit, x + 10f * unit, y + 10f * unit)
                handles += name to r
                fill.color = accent
                canvas.drawCircle(x, y, 6f * unit, fill)
            }
        }
        if (addOpen) drawAddMenu(canvas)
        if (selected.isNotEmpty() && !addOpen) drawBinder(canvas)
        if (captureBind) {
            fill.color = Color.argb(210, 7, 12, 17)
            val r = RectF(getWidth() / 2f - 160f * unit, getHeight() / 2f - 34f * unit, getWidth() / 2f + 160f * unit, getHeight() / 2f + 34f * unit)
            canvas.drawRoundRect(r, 14f * unit, 14f * unit, fill)
            text.color = Color.WHITE
            text.textSize = 15f * unit
            canvas.drawText("请按下一个键…", r.left + 22f * unit, r.centerY() - (text.ascent() + text.descent()) / 2f, text)
        }
    }

    private fun drawToolbar(canvas: Canvas) {
        val left = 16f * unit
        val top = 16f * unit
        val h = 52f * unit
        val w = minOf(430f * unit, getWidth() - 32f * unit)
        val r = RectF(left, top, left + w, top + h)
        fill.color = Color.argb(225, 7, 12, 17)
        canvas.drawRoundRect(r, 14f * unit, 14f * unit, fill)
        stroke.color = Color.argb(55, 255, 255, 255)
        stroke.strokeWidth = unit
        canvas.drawRoundRect(r, 14f * unit, 14f * unit, stroke)
        text.color = Color.argb(220, 255, 255, 255)
        text.textSize = 12f * unit
        canvas.drawText("编辑布局", left + 18f * unit, r.centerY() - (text.ascent() + text.descent()) / 2f, text)
        toolbarAdd.set(r.right - 116f * unit, r.top + 8f * unit, r.right - 58f * unit, r.bottom - 8f * unit)
        stroke.color = accent
        stroke.strokeWidth = 1.5f * unit
        canvas.drawRoundRect(toolbarAdd, 9f * unit, 9f * unit, stroke)
        text.color = accent
        text.textSize = 18f * unit
        text.textAlign = Paint.Align.CENTER
        canvas.drawText("+", toolbarAdd.centerX(), toolbarAdd.centerY() - (text.ascent() + text.descent()) / 2f, text)
        toolbarDone.set(r.right - 54f * unit, r.top + 8f * unit, r.right - 8f * unit, r.bottom - 8f * unit)
        text.color = Color.BLACK
        text.textSize = 12f * unit
        fill.color = accent
        canvas.drawRoundRect(toolbarDone, 9f * unit, 9f * unit, fill)
        canvas.drawText("完成", toolbarDone.centerX(), toolbarDone.centerY() - (text.ascent() + text.descent()) / 2f, text)
        text.textAlign = Paint.Align.LEFT
    }

    private fun drawBinder(canvas: Canvas) {
        val r = RectF(18f * unit, getHeight() - 92f * unit, min(getWidth() - 18f * unit, 430f * unit), getHeight() - 18f * unit)
        fill.color = Color.argb(235, 7, 12, 17)
        canvas.drawRoundRect(r, 16f * unit, 16f * unit, fill)
        stroke.color = line
        stroke.strokeWidth = unit
        canvas.drawRoundRect(r, 16f * unit, 16f * unit, stroke)
        panel.set(r)
        binderBind.set(r.left + 14f * unit, r.top + 12f * unit, r.left + 128f * unit, r.bottom - 12f * unit)
        binderDelete.set(r.left + 140f * unit, r.top + 12f * unit, r.left + 236f * unit, r.bottom - 12f * unit)
        binderClose.set(r.right - 62f * unit, r.top + 12f * unit, r.right - 12f * unit, r.bottom - 12f * unit)
        button(canvas, binderBind, "绑定按键", false)
        button(canvas, binderDelete, "删除", true)
        text.color = Color.rgb(139, 152, 165)
        text.textSize = 12f * unit
        canvas.drawText("关闭", binderClose.centerX(), binderClose.centerY() - (text.ascent() + text.descent()) / 2f, text)
    }

    private fun button(canvas: Canvas, r: RectF, label: String, danger: Boolean) {
        fill.color = if (danger) Color.rgb(65, 37, 43) else Color.rgb(30, 38, 47)
        canvas.drawRoundRect(r, 10f * unit, 10f * unit, fill)
        text.color = if (danger) Color.rgb(255, 138, 128) else Color.WHITE
        text.textSize = 13f * unit
        text.textAlign = Paint.Align.CENTER
        canvas.drawText(label, r.centerX(), r.centerY() - (text.ascent() + text.descent()) / 2f, text)
        text.textAlign = Paint.Align.LEFT
    }

    private fun drawAddMenu(canvas: Canvas) {
        val r = RectF(getWidth() / 2f - 190f * unit, getHeight() / 2f - 180f * unit, getWidth() / 2f + 190f * unit, getHeight() / 2f + 180f * unit)
        fill.color = Color.argb(245, 21, 27, 34)
        canvas.drawRoundRect(r, 18f * unit, 18f * unit, fill)
        stroke.color = line
        canvas.drawRoundRect(r, 18f * unit, 18f * unit, stroke)
        text.color = Color.WHITE
        text.textSize = 16f * unit
        canvas.drawText("添加控件", r.left + 20f * unit, r.top + 32f * unit, text)
        addRects.clear()
        val options = listOf(
            "circleButton" to "圆形按钮",
            "rectButton" to "矩形按钮",
            "dpad" to "D-pad",
            "stick" to "摇杆",
            "lookStick" to "视角摇杆",
        )
        var y = r.top + 66f * unit
        for ((kind, label) in options) {
            val row = RectF(r.left + 14f * unit, y, r.right - 14f * unit, y + 42f * unit)
            addRects += kind to row
            fill.color = Color.rgb(30, 38, 47)
            canvas.drawRoundRect(row, 10f * unit, 10f * unit, fill)
            text.color = Color.WHITE
            text.textSize = 13f * unit
            canvas.drawText(label, row.left + 14f * unit, row.centerY() - (text.ascent() + text.descent()) / 2f, text)
            y += 48f * unit
        }
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (event.actionMasked == MotionEvent.ACTION_DOWN) {
            if (captureBind) return true
            if (toolbarDone.contains(event.x, event.y)) {
                performHapticFeedback(android.view.HapticFeedbackConstants.CONFIRM)
                onDone()
                return true
            }
            if (toolbarAdd.contains(event.x, event.y)) {
                performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK)
                addOpen = !addOpen
                selected = ""
                invalidate()
                return true
            }
            if (addOpen) {
                for ((kind, rect) in addRects) {
                    if (rect.contains(event.x, event.y)) {
                        addOpen = false
                        onAdd(kind)
                        invalidate()
                        return true
                    }
                }
                addOpen = false
                invalidate()
                return true
            }
            if (binderBind.contains(event.x, event.y)) {
                captureBind = true
                requestFocus()
                invalidate()
                return true
            }
            if (binderDelete.contains(event.x, event.y)) {
                if (selected.isNotEmpty()) onDelete(selected)
                selected = ""
                invalidate()
                return true
            }
            if (binderClose.contains(event.x, event.y)) {
                selected = ""
                invalidate()
                return true
            }
            for ((name, rect) in handles) {
                if (rect.contains(event.x, event.y)) {
                    val item = findById(latestConfig(), selected) ?: return true
                    dragMode = 2
                    dragCorner = name
                    startX = item.optDouble("x", 0.5).toFloat()
                    startY = item.optDouble("y", 0.5).toFloat()
                    startW = item.optDouble("width", 54.0).toFloat()
                    startH = item.optDouble("height", 54.0).toFloat()
                    dragStartX = event.x
                    dragStartY = event.y
                    return true
                }
            }
            for ((id, rect) in allControls()) {
                if (rect.contains(event.x, event.y)) {
                    selected = id
                    val item = findById(latestConfig(), id) ?: return true
                    dragMode = 1
                    startX = item.optDouble("x", 0.5).toFloat()
                    startY = item.optDouble("y", 0.5).toFloat()
                    startW = item.optDouble("width", 54.0).toFloat()
                    startH = item.optDouble("height", 54.0).toFloat()
                    dragStartX = event.x
                    dragStartY = event.y
                    invalidate()
                    return true
                }
            }
            selected = ""
            invalidate()
            return true
        }
        if (event.actionMasked == MotionEvent.ACTION_MOVE && dragMode != 0) {
            val dx = event.x - dragStartX
            val dy = event.y - dragStartY
            val logicalW = logical(true)
            val logicalH = logical(false)
            if (dragMode == 1) {
                val x = (startX + dx / getWidth()).coerceIn(0.02f, 0.98f)
                val y = (startY + dy / getHeight()).coerceIn(0.02f, 0.98f)
                onGeometry(selected, x, y, startW, startH)
            } else {
                val sx = if (dragCorner.contains("l")) -1f else 1f
                val sy = if (dragCorner.contains("t")) -1f else 1f
                val w = (startW + sx * dx / getWidth() * logicalW).coerceIn(34f, 420f)
                val h = (startH + sy * dy / getHeight() * logicalH).coerceIn(34f, 420f)
                val x = (startX + (sx * (w - startW)) / 2f / logicalW).coerceIn(0.02f, 0.98f)
                val y = (startY + (sy * (h - startH)) / 2f / logicalH).coerceIn(0.02f, 0.98f)
                onGeometry(selected, x, y, w, h)
            }
            return true
        }
        if (event.actionMasked == MotionEvent.ACTION_UP || event.actionMasked == MotionEvent.ACTION_CANCEL) {
            dragMode = 0
            dragCorner = ""
            return true
        }
        return true
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        if (captureBind) {
            if (keyCode == KeyEvent.KEYCODE_BACK) {
                captureBind = false
                invalidate()
                return true
            }
            if (event.isCtrlPressed || event.isAltPressed || event.isShiftPressed) {
                // Modifier-only presses are ignored; a real key follows.
                return true
            }
            captureBind = false
            onBind(selected, keyCode)
            invalidate()
            return true
        }
        if (keyCode == KeyEvent.KEYCODE_BACK) {
            onDone()
            return true
        }
        return super.onKeyDown(keyCode, event)
    }
}
