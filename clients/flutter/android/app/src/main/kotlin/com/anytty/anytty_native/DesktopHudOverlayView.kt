package com.anytty.app

import android.app.Activity
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.drawable.ColorDrawable
import android.transition.Fade
import android.util.Base64
import android.util.Log
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.PopupWindow
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONArray
import org.json.JSONObject

/**
 * A transparent native HUD drawn above the Flutter window and the video
 * SurfaceView. It is deliberately non-touchable: Flutter keeps the single
 * hit-test owner for touchpad and control gestures, while the HUD paints the
 * latency-sensitive visuals that must not be composited by Flutter.
 *
 * The HUD is non-touchable. The session menu is a separate touchable native
 * PopupWindow so it can own its hit testing while it is open; Flutter remains
 * the input owner for the gamepad, mouse rails and touchpad.
 */
class DesktopHudOverlayBridge(
    private val activity: Activity,
    messenger: BinaryMessenger,
) {
    companion object {
        private const val TAG = "AnyTTYDesktopHud"
    }

    private val channel = MethodChannel(messenger, "com.anytty.app/desktop-hud")
    private var view: DesktopHudOverlayView? = null
    private var popup: PopupWindow? = null
    private var menuPopup: PopupWindow? = null
    private var settingsPopup: PopupWindow? = null
    private var settingsView: DesktopHudSettingsView? = null
    private var keyboardPopup: PopupWindow? = null
    private var profilesPopup: PopupWindow? = null
    private var editorPopup: PopupWindow? = null
    private var editorView: DesktopHudEditorView? = null
    private var statusPopup: PopupWindow? = null
    private var statusView: DesktopHudStatusView? = null
    private var attached = false
    private var pendingState = "{}"
    private var pendingCursorStyle: Map<*, *>? = null

    init {
        channel.setMethodCallHandler { call: MethodCall, result: MethodChannel.Result ->
            when (call.method) {
                "update" -> {
                    val state = call.arguments as? Map<*, *>
                    pendingState = state?.get("state") as? String ?: "{}"
                    view?.update(pendingState)
                    result.success(null)
                }
                "cursorStyle" -> {
                    val args = call.arguments as? Map<*, *>
                    pendingCursorStyle = args
                    view?.updateCursorStyle(args)
                    result.success(null)
                }
                "showMenu" -> {
                    val args = call.arguments as? Map<*, *>
                    showMenu(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                "hideMenu" -> {
                    hideMenu()
                    result.success(null)
                }
                "showSettings" -> {
                    val args = call.arguments as? Map<*, *>
                    showSettings(
                        args?.get("state") as? String ?: "{}",
                        args?.get("tab") as? String ?: "stream",
                    )
                    result.success(null)
                }
                "hideSettings" -> {
                    hideSettings(notify = false)
                    result.success(null)
                }
                "showKeyboard" -> {
                    showKeyboard()
                    result.success(null)
                }
                "hideKeyboard" -> {
                    hideKeyboard(notify = false)
                    result.success(null)
                }
                "showProfiles" -> {
                    val args = call.arguments as? Map<*, *>
                    showProfiles(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                "hideProfiles" -> {
                    hideProfiles(notify = false)
                    result.success(null)
                }
                "showEditor" -> {
                    val args = call.arguments as? Map<*, *>
                    showEditor(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                "updateEditor" -> {
                    val args = call.arguments as? Map<*, *>
                    editorView?.update(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                "hideEditor" -> {
                    hideEditor(notify = false)
                    result.success(null)
                }
                "toast" -> {
                    val message = call.arguments as? String
                    if (!message.isNullOrBlank()) {
                        android.widget.Toast.makeText(activity, message, android.widget.Toast.LENGTH_SHORT).show()
                    }
                    result.success(null)
                }
                "status" -> {
                    val args = call.arguments as? Map<*, *>
                    updateStatus(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                else -> result.notImplemented()
            }
        }
        activity.window.decorView.postDelayed({ ensureAttached() }, 200)
    }

    /** Called from onPostResume; FlutterActivity may replace/clear its content. */
    fun ensureAttached() {
        if (attached && popup?.isShowing == true && view?.isAttachedToWindow == true) {
            return
        }
        val decor = activity.window?.decorView ?: run {
            Log.w(TAG, "decorView unavailable")
            return
        }
        val hud = view ?: DesktopHudOverlayView(activity).also { view = it }
        hud.update(pendingState)
        pendingCursorStyle?.let { hud.updateCursorStyle(it) }
        popup?.dismiss()
        // A PopupWindow with FLAG_NOT_TOUCHABLE is a separate window above the
        // Flutter window. A full-screen child View in the activity decor would
        // still take part in touch dispatch and can swallow Flutter gestures.
        val window = PopupWindow(
            hud,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            false,
        ).apply {
            isTouchable = false
            isFocusable = false
            isOutsideTouchable = false
            isClippingEnabled = false
            setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        }
        popup = window
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show HUD popup", error)
            attached = false
            if (!activity.isFinishing) {
                decor.postDelayed({ ensureAttached() }, 250)
            }
            return
        }
        attached = true
        Log.i(TAG, "native HUD popup attached size=${decor.width}x${decor.height}")
    }

    private fun stylePopup(window: PopupWindow) {
        window.elevation = 18f * activity.resources.displayMetrics.density
        window.enterTransition = Fade().setDuration(140)
        window.exitTransition = Fade().setDuration(100)
    }

    private fun showMenu(state: String) {
        hideMenu()
        val decor = activity.window?.decorView ?: run {
            channel.invokeMethod("menuDismissed", null)
            return
        }
        val menu = DesktopHudMenuView(
            activity,
            onAction = { action ->
                // The menu view has already turned itself into an invisible
                // touch guard. Keep the popup for one more input sequence so
                // the ACTION_UP cannot fall through to Flutter, then dismiss
                // and let Flutter open the requested surface.
                decor.postDelayed({
                    dismissMenu()
                    channel.invokeMethod("menuAction", action)
                }, 180)
            },
            onDismissed = {
                decor.postDelayed({
                    dismissMenu()
                    channel.invokeMethod("menuDismissed", null)
                }, 120)
            },
        )
        menu.update(state)
        val window = PopupWindow(
            menu,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = false
        window.isOutsideTouchable = true
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        window.setOnDismissListener {
            if (menuPopup === window) {
                menuPopup = null
                channel.invokeMethod("menuDismissed", null)
            }
        }
        stylePopup(window)
        menuPopup = window
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native session menu", error)
            menuPopup = null
            channel.invokeMethod("menuDismissed", null)
        }
    }

    private fun dismissMenu() {
        val popup = menuPopup
        menuPopup = null
        popup?.setOnDismissListener(null)
        popup?.dismiss()
    }

    private fun showSettings(state: String, tab: String) {
        hideSettings(notify = false)
        val decor = activity.window?.decorView ?: run {
            channel.invokeMethod("settingsClosed", null)
            return
        }
        val settings = DesktopHudSettingsView(
            activity,
            onChanged = { values -> channel.invokeMethod("settingsChanged", values) },
            onClosed = {
                hideSettings(notify = false)
                channel.invokeMethod("settingsClosed", null)
            },
        )
        settings.update(state, tab)
        val window = PopupWindow(
            settings,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = true
        window.isOutsideTouchable = false
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        window.setOnDismissListener {
            if (settingsPopup === window) {
                settingsPopup = null
                settingsView = null
                channel.invokeMethod("settingsClosed", null)
            }
        }
        stylePopup(window)
        settingsPopup = window
        settingsView = settings
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
            settings.requestFocus()
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native settings", error)
            settingsPopup = null
            settingsView = null
            channel.invokeMethod("settingsClosed", null)
        }
    }

    private fun hideSettings(notify: Boolean) {
        val popup = settingsPopup
        settingsPopup = null
        settingsView = null
        popup?.setOnDismissListener(null)
        popup?.dismiss()
        if (notify) channel.invokeMethod("settingsClosed", null)
    }

    private fun showKeyboard() {
        hideKeyboard(notify = false)
        val decor = activity.window?.decorView ?: return
        val keyboard = DesktopHudKeyboardView(
            activity,
            onDelta = { removed, inserted ->
                channel.invokeMethod(
                    "keyboardDelta",
                    mapOf("removed" to removed, "inserted" to inserted),
                )
            },
            onEnter = { channel.invokeMethod("keyboardEnter", null) },
            onClosed = {
                hideKeyboard(notify = false)
                channel.invokeMethod("keyboardClosed", null)
            },
        )
        val window = PopupWindow(
            keyboard,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = true
        window.isOutsideTouchable = false
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        window.softInputMode = android.view.WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE or
            android.view.WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE
        window.inputMethodMode = PopupWindow.INPUT_METHOD_NEEDED
        window.setOnDismissListener {
            if (keyboardPopup === window) {
                keyboardPopup = null
                channel.invokeMethod("keyboardClosed", null)
            }
        }
        stylePopup(window)
        keyboardPopup = window
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
            keyboard.requestFocus()
            keyboard.open()
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native keyboard", error)
            keyboardPopup = null
            channel.invokeMethod("keyboardClosed", null)
        }
    }

    private fun hideKeyboard(notify: Boolean) {
        val popup = keyboardPopup
        keyboardPopup = null
        popup?.setOnDismissListener(null)
        popup?.dismiss()
        if (notify) channel.invokeMethod("keyboardClosed", null)
    }

    private fun showProfiles(state: String) {
        hideProfiles(notify = false)
        val decor = activity.window?.decorView ?: return
        val profiles = DesktopHudProfilesView(
            activity,
            onSwitch = { id ->
                hideProfiles(notify = false)
                channel.invokeMethod("profileSwitch", id)
                channel.invokeMethod("profilesClosed", null)
            },
            onSave = { name ->
                hideProfiles(notify = false)
                channel.invokeMethod("profileSave", name)
                channel.invokeMethod("profilesClosed", null)
            },
            onUpdate = {
                hideProfiles(notify = false)
                channel.invokeMethod("profileUpdate", null)
                channel.invokeMethod("profilesClosed", null)
            },
            onClosed = {
                hideProfiles(notify = false)
                channel.invokeMethod("profilesClosed", null)
            },
        )
        profiles.update(state)
        val window = PopupWindow(
            profiles,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = true
        window.isOutsideTouchable = false
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        window.setOnDismissListener {
            if (profilesPopup === window) {
                profilesPopup = null
                channel.invokeMethod("profilesClosed", null)
            }
        }
        stylePopup(window)
        profilesPopup = window
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
            profiles.requestFocus()
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native profiles", error)
            profilesPopup = null
            channel.invokeMethod("profilesClosed", null)
        }
    }

    private fun hideProfiles(notify: Boolean) {
        val popup = profilesPopup
        profilesPopup = null
        popup?.setOnDismissListener(null)
        popup?.dismiss()
        if (notify) channel.invokeMethod("profilesClosed", null)
    }

    private fun showEditor(state: String) {
        if (editorPopup?.isShowing == true) {
            editorView?.update(state)
            return
        }
        hideEditor(notify = false)
        val decor = activity.window?.decorView ?: return
        val editor = DesktopHudEditorView(
            activity,
            onGeometry = { id, x, y, width, height ->
                channel.invokeMethod(
                    "editGeometry",
                    mapOf("id" to id, "x" to x, "y" to y, "width" to width, "height" to height),
                )
            },
            onAdd = { kind -> channel.invokeMethod("editAdd", kind) },
            onDelete = { id -> channel.invokeMethod("editDelete", id) },
            onBind = { id, keyCode ->
                channel.invokeMethod("editBind", mapOf("id" to id, "keyCode" to keyCode))
            },
            onDone = {
                hideEditor(notify = false)
                channel.invokeMethod("editDone", null)
            },
        )
        editor.update(state)
        val window = PopupWindow(
            editor,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = true
        window.isOutsideTouchable = false
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        window.setOnDismissListener {
            if (editorPopup === window) {
                editorPopup = null
                editorView = null
                channel.invokeMethod("editDone", null)
            }
        }
        stylePopup(window)
        editorPopup = window
        editorView = editor
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
            editor.requestFocus()
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native editor", error)
            editorPopup = null
            editorView = null
            channel.invokeMethod("editDone", null)
        }
    }

    private fun hideEditor(notify: Boolean) {
        val popup = editorPopup
        editorPopup = null
        editorView = null
        popup?.setOnDismissListener(null)
        popup?.dismiss()
        if (notify) channel.invokeMethod("editDone", null)
    }

    private fun updateStatus(state: String) {
        val parsed = try { org.json.JSONObject(state) } catch (_: Throwable) { org.json.JSONObject() }
        if (parsed.optString("kind", "hidden") == "hidden") {
            statusPopup?.dismiss()
            statusPopup = null
            statusView = null
            return
        }
        if (statusPopup?.isShowing == true) {
            statusView?.update(state)
            return
        }
        val decor = activity.window?.decorView ?: return
        val view = DesktopHudStatusView(activity) {
            channel.invokeMethod("retry", null)
        }
        view.update(state)
        val window = PopupWindow(
            view,
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
            true,
        )
        window.isTouchable = true
        window.isFocusable = false
        window.isOutsideTouchable = false
        window.isClippingEnabled = false
        window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
        stylePopup(window)
        statusPopup = window
        statusView = view
        try {
            window.showAtLocation(decor, Gravity.TOP or Gravity.START, 0, 0)
        } catch (error: Throwable) {
            Log.e(TAG, "unable to show native status", error)
            statusPopup = null
            statusView = null
        }
    }

    fun dismissMenuFromSystem(): Boolean {
        if (menuPopup == null) return false
        dismissMenu()
        channel.invokeMethod("menuDismissed", null)
        return true
    }

    fun hideMenu() {
        dismissMenu()
    }

    fun close() {
        val hadMenu = menuPopup != null
        val hadSettings = settingsPopup != null
        val hadKeyboard = keyboardPopup != null
        val hadProfiles = profilesPopup != null
        val hadEditor = editorPopup != null
        statusPopup?.dismiss()
        statusPopup = null
        statusView = null
        dismissMenu()
        hideSettings(notify = false)
        hideKeyboard(notify = false)
        hideProfiles(notify = false)
        hideEditor(notify = false)
        if (hadMenu) channel.invokeMethod("menuDismissed", null)
        if (hadSettings) channel.invokeMethod("settingsClosed", null)
        if (hadKeyboard) channel.invokeMethod("keyboardClosed", null)
        if (hadProfiles) channel.invokeMethod("profilesClosed", null)
        if (hadEditor) channel.invokeMethod("editDone", null)
        channel.setMethodCallHandler(null)
        popup?.dismiss()
        popup = null
        attached = false
        view = null
    }
}

private class DesktopHudOverlayView(context: Context) : View(context) {
    private var state = JSONObject()
    private var cursorBitmap: Bitmap? = null
    private var cursorWidth = 0f
    private var cursorHeight = 0f
    private var cursorHotspotX = 0f
    private var cursorHotspotY = 0f
    private var cursorDesktopWidth = 0f
    private var cursorDesktopHeight = 0f

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(150, 8, 14, 18)
    }
    private val border = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = Color.argb(110, 255, 255, 255)
        strokeWidth = 1.2f
    }
    private val accent = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        color = Color.argb(220, 110, 231, 219)
        strokeWidth = 2f
    }
    private val accentFill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = Color.argb(90, 34, 211, 197)
    }
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        textAlign = Paint.Align.CENTER
    }
    private val muted = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.argb(110, 255, 255, 255)
        strokeWidth = 1.5f
        style = Paint.Style.STROKE
    }
    private val toolbarText = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.argb(230, 255, 255, 255)
        textAlign = Paint.Align.LEFT
    }

    init {
        // Input is owned by Flutter. A false onTouchEvent lets the dispatcher
        // continue to the FlutterView below.
        isClickable = false
        isFocusable = false
        isFocusableInTouchMode = false
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        setBackgroundColor(Color.TRANSPARENT)
    }

    fun update(json: String) {
        state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        invalidate()
    }


    fun updateCursorStyle(args: Map<*, *>?) {
        if (args == null) {
            cursorBitmap = null
            invalidate()
            return
        }
        val image = args["image"] as? String
        val width = (args["width"] as? Number)?.toFloat() ?: 0f
        val height = (args["height"] as? Number)?.toFloat() ?: 0f
        cursorHotspotX = (args["hotspotX"] as? Number)?.toFloat() ?: 0f
        cursorHotspotY = (args["hotspotY"] as? Number)?.toFloat() ?: 0f
        cursorDesktopWidth = (args["desktopWidth"] as? Number)?.toFloat() ?: 0f
        cursorDesktopHeight = (args["desktopHeight"] as? Number)?.toFloat() ?: 0f
        cursorBitmap = if (image.isNullOrEmpty()) {
            null
        } else {
            try {
                val bytes = Base64.decode(image, Base64.DEFAULT)
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
            } catch (_: Throwable) {
                null
            }
        }
        cursorWidth = width
        cursorHeight = height
        invalidate()
    }

    override fun onTouchEvent(event: android.view.MotionEvent): Boolean = false

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        if (state.length() == 0) return
        if (!state.optBoolean("visible", false)) return
        if (width <= 0 || height <= 0) return
        val logicalWidth = state.optDouble("width", width.toDouble()).toFloat()
        val logicalHeight = state.optDouble("height", height.toDouble()).toFloat()
        if (logicalWidth <= 0f || logicalHeight <= 0f) return
        val sx = width / logicalWidth
        val sy = height / logicalHeight
        val config = state.optJSONObject("config") ?: return
        val editing = state.optBoolean("editing", false)
        val selected = state.optString("selected", "")
        val topInset = if (editing) state.optDouble("topInset", 0.0).toFloat() else 0f

        if (config.optBoolean("showMouseButtons", true)) {
            drawMouseRail(canvas, config, left = true, sx, sy, editing, selected)
            drawMouseRail(canvas, config, left = false, sx, sy, editing, selected)
        }
        if (config.optBoolean("showGamepad", false)) {
            for (id in stringList(state.optJSONArray("order"))) {
                val button = findById(config.optJSONArray("buttons"), id)
                if (button != null) {
                    drawButton(canvas, button, sx, sy, topInset, editing, selected)
                    continue
                }
                val stick = findById(config.optJSONArray("sticks"), id)
                if (stick != null) drawStick(canvas, stick, sx, sy, topInset, editing, selected)
            }
        }

        drawMenuButton(canvas, sx, sy)
        if (editing) drawToolbar(canvas, sx, sy, logicalWidth)
        drawCursor(canvas)
    }

    private fun findById(array: JSONArray?, id: String): JSONObject? {
        if (array == null) return null
        for (index in 0 until array.length()) {
            val item = array.optJSONObject(index) ?: continue
            if (item.optString("id") == id) return item
        }
        return null
    }

    private fun stringList(array: JSONArray?): List<String> {
        if (array == null) return emptyList()
        val result = ArrayList<String>(array.length())
        for (index in 0 until array.length()) result.add(array.optString(index))
        return result
    }

    private fun center(
        item: JSONObject,
        sx: Float,
        sy: Float,
        topInset: Float,
    ): Pair<Float, Float> {
        val x = item.optDouble("x", 0.5).toFloat() * width
        var y = item.optDouble("y", 0.5).toFloat() * height
        val logicalHeight = item.optDouble("height", item.optDouble("size", 54.0)).toFloat()
        if (topInset > 0f) {
            y = maxOf(y, (topInset + logicalHeight / 2f) * sy)
        }
        return x to y
    }

    private fun drawButton(
        canvas: Canvas,
        button: JSONObject,
        sx: Float,
        sy: Float,
        topInset: Float,
        editing: Boolean,
        selected: String,
    ) {
        val id = button.optString("id")
        val (x, y) = center(button, sx, sy, topInset)
        val w = button.optDouble("width", 54.0).toFloat() * sx
        val h = button.optDouble("height", 54.0).toFloat() * sy
        val rect = RectF(x - w / 2, y - h / 2, x + w / 2, y + h / 2)
        val circle = button.optString("kind") == "circleButton"
        val pressed = id in pressedButtons()
        fill.color = if (pressed) Color.argb(165, 34, 211, 197) else Color.argb(120, 8, 14, 18)
        if (circle) canvas.drawOval(rect, fill) else canvas.drawRoundRect(rect, 14f * sx, 14f * sx, fill)
        border.color = if (id == selected && editing) Color.argb(230, 154, 247, 237) else Color.argb(100, 255, 255, 255)
        if (circle) canvas.drawOval(rect, border) else canvas.drawRoundRect(rect, 14f * sx, 14f * sx, border)
        if (editing) drawSelection(canvas, id, rect, selected)
        val label = button.optString("label", "")
        text.textSize = minOf(w, h) * (if (label.length > 2) 0.22f else 0.34f)
        val baseline = y - (text.descent() + text.ascent()) / 2f
        canvas.drawText(label, x, baseline, text)
    }

    private fun drawStick(
        canvas: Canvas,
        stick: JSONObject,
        sx: Float,
        sy: Float,
        topInset: Float,
        editing: Boolean,
        selected: String,
    ) {
        val id = stick.optString("id")
        val (x, y) = center(stick, sx, sy, topInset)
        val w = stick.optDouble("width", 132.0).toFloat() * sx
        val h = stick.optDouble("height", 132.0).toFloat() * sy
        val rect = RectF(x - w / 2, y - h / 2, x + w / 2, y + h / 2)
        fill.color = if (editing) Color.argb(125, 8, 14, 18) else Color.argb(60, 0, 0, 0)
        canvas.drawOval(rect, fill)
        border.color = if (id == selected && editing) Color.argb(230, 154, 247, 237) else Color.argb(100, 255, 255, 255)
        canvas.drawOval(rect, border)
        val vector = state.optJSONObject("sticks")?.optJSONArray(id)
        val dx = vector?.optDouble(0, 0.0)?.toFloat() ?: 0f
        val dy = vector?.optDouble(1, 0.0)?.toFloat() ?: 0f
        val short = minOf(w, h)
        val knob = short * 0.38f
        val travel = short * 0.31f
        val kind = stick.optString("kind")
        when (kind) {
            "lookStick" -> {
                muted.color = Color.argb(90, 255, 255, 255)
                canvas.drawCircle(x, y, short * 0.17f, muted)
            }
            "dpad" -> drawArrows(canvas, x, y, short)
            else -> {
                muted.color = Color.argb(70, 255, 255, 255)
                canvas.drawLine(x - short * 0.13f, y, x + short * 0.13f, y, muted)
                canvas.drawLine(x, y - short * 0.13f, x, y + short * 0.13f, muted)
            }
        }
        accentFill.color = if (dx == 0f && dy == 0f) Color.argb(95, 8, 14, 18) else Color.argb(100, 34, 211, 197)
        canvas.drawCircle(x + dx * travel, y + dy * travel, knob / 2, accentFill)
        accent.strokeWidth = 1.7f * sx
        canvas.drawCircle(x + dx * travel, y + dy * travel, knob / 2, accent)
        if (editing) drawSelection(canvas, id, rect, selected)
    }

    private fun drawArrows(canvas: Canvas, x: Float, y: Float, size: Float) {
        muted.color = Color.argb(100, 255, 255, 255)
        muted.strokeWidth = 2f * resources.displayMetrics.density
        val r = size * 0.34f
        fun triangle(ax: Float, ay: Float, bx: Float, by: Float, cx: Float, cy: Float) {
            val p = Path()
            p.moveTo(ax, ay); p.lineTo(bx, by); p.lineTo(cx, cy); p.close()
            canvas.drawPath(p, muted)
        }
        triangle(x, y - r, x - r * 0.45f, y - r * 0.55f, x + r * 0.45f, y - r * 0.55f)
        triangle(x, y + r, x - r * 0.45f, y + r * 0.55f, x + r * 0.45f, y + r * 0.55f)
        triangle(x - r, y, x - r * 0.55f, y - r * 0.45f, x - r * 0.55f, y + r * 0.45f)
        triangle(x + r, y, x + r * 0.55f, y - r * 0.45f, x + r * 0.55f, y + r * 0.45f)
    }

    private fun drawMouseRail(
        canvas: Canvas,
        config: JSONObject,
        left: Boolean,
        sx: Float,
        sy: Float,
        editing: Boolean,
        selected: String,
    ) {
        val key = if (left) "leftMouse" else "rightMouse"
        val cx = config.optDouble("${key}X", if (left) 0.055 else 0.945).toFloat() * width
        val cy = config.optDouble("${key}Y", 0.78).toFloat() * height
        val w = config.optDouble("${key}Width", 0.06).toFloat() * width
        val h = config.optDouble("${key}Height", 0.10).toFloat() * height
        val rect = RectF(cx - w / 2, cy - h / 2, cx + w / 2, cy + h / 2)
        val down = state.optBoolean(if (left) "mouseLeft" else "mouseRight", false)
        fill.color = if (down) Color.argb(165, 34, 211, 197) else Color.argb(100, 8, 14, 18)
        canvas.drawOval(rect, fill)
        border.color = if (editing) Color.argb(180, 154, 247, 237) else Color.argb(100, 255, 255, 255)
        canvas.drawOval(rect, border)
        val body = RectF(cx - w * 0.18f, cy - h * 0.26f, cx + w * 0.18f, cy + h * 0.26f)
        muted.color = Color.argb(180, 255, 255, 255)
        muted.strokeWidth = 1.5f * sx
        canvas.drawRoundRect(body, w * 0.09f, w * 0.09f, muted)
        fill.color = Color.argb(220, 110, 231, 219)
        val half = RectF(
            if (left) body.left else body.centerX(),
            body.top,
            if (left) body.centerX() else body.right,
            body.top + body.height() * 0.34f,
        )
        canvas.drawRect(half, fill)
        if (editing) drawSelection(canvas, if (left) "leftMouse" else "rightMouse", rect, selected)
    }

    private fun drawMenuButton(canvas: Canvas, sx: Float, sy: Float) {
        val radius = 24f * sx
        val x = width - 28f * sx
        val y = height / 2f
        fill.color = Color.argb(190, 8, 14, 18)
        canvas.drawCircle(x, y, radius, fill)
        accent.color = Color.argb(210, 110, 231, 219)
        accent.strokeWidth = 1.4f * sx
        canvas.drawCircle(x, y, radius, accent)
        muted.color = Color.argb(230, 154, 247, 237)
        muted.strokeWidth = 2f * sx
        val line = radius * 0.45f
        for (offset in listOf(-line * 0.55f, 0f, line * 0.55f)) {
            canvas.drawLine(x - line, y + offset, x + line, y + offset, muted)
        }
    }

    private fun drawToolbar(canvas: Canvas, sx: Float, sy: Float, logicalWidth: Float) {
        val left = 16f * sx
        val top = 16f * sy
        val height = 52f * sy
        val width = minOf(500f * sx, width - 32f * sx)
        val rect = RectF(left, top, left + width, top + height)
        fill.color = Color.argb(205, 7, 12, 17)
        canvas.drawRoundRect(rect, 10f * sx, 10f * sx, fill)
        border.color = Color.argb(50, 255, 255, 255)
        canvas.drawRoundRect(rect, 10f * sx, 10f * sx, border)
        muted.color = Color.argb(200, 255, 255, 255)
        muted.strokeWidth = 2f * sx
        val iconX = left + 22f * sx
        val iconY = top + height / 2
        canvas.drawCircle(iconX, iconY, 7f * sx, muted)
        canvas.drawLine(iconX - 10f * sx, iconY, iconX + 10f * sx, iconY, muted)
        canvas.drawLine(iconX, iconY - 10f * sx, iconX, iconY + 10f * sx, muted)
        toolbarText.color = Color.argb(220, 255, 255, 255)
        toolbarText.textSize = 12f * sy
        canvas.drawText("拖动、缩放，点击编辑", left + 44f * sx, iconY - (toolbarText.ascent() + toolbarText.descent()) / 2, toolbarText)
        val addX = left + width - 92f * sx
        accent.strokeWidth = 2f * sx
        accent.color = Color.argb(230, 154, 247, 237)
        canvas.drawCircle(addX, iconY, 15f * sx, accent)
        canvas.drawLine(addX - 6f * sx, iconY, addX + 6f * sx, iconY, accent)
        canvas.drawLine(addX, iconY - 6f * sx, addX, iconY + 6f * sx, accent)
        toolbarText.color = Color.argb(230, 154, 247, 237)
        toolbarText.textSize = 12f * sy
        canvas.drawText("完成", left + width - 48f * sx, iconY - (toolbarText.ascent() + toolbarText.descent()) / 2, toolbarText)
    }

    private fun drawCursor(canvas: Canvas) {
        val cursor = state.optJSONObject("cursor") ?: return
        if (!cursor.optBoolean("visible", false)) return
        val x = cursor.optDouble("x", 0.5).toFloat() * width
        val y = cursor.optDouble("y", 0.5).toFloat() * height
        val bitmap = cursorBitmap
        if (bitmap == null || cursorWidth <= 0 || cursorHeight <= 0) {
            // Fallback arrow.
            val p = Path()
            p.moveTo(x, y)
            p.lineTo(x, y + 20f)
            p.lineTo(x + 6f, y + 14f)
            p.lineTo(x + 12f, y + 22f)
            p.lineTo(x + 16f, y + 19f)
            p.lineTo(x + 10f, y + 11f)
            p.lineTo(x + 18f, y + 10f)
            p.close()
            fill.color = Color.WHITE
            canvas.drawPath(p, fill)
            return
        }
        val scaleX = if (cursorDesktopWidth > 0) width / cursorDesktopWidth else 1f
        val scaleY = if (cursorDesktopHeight > 0) height / cursorDesktopHeight else 1f
        val w = cursorWidth * scaleX
        val h = cursorHeight * scaleY
        val dst = RectF(x - cursorHotspotX * scaleX, y - cursorHotspotY * scaleY, 0f, 0f)
        dst.right = dst.left + w
        dst.bottom = dst.top + h
        canvas.drawBitmap(bitmap, null, dst, null)
    }

    private fun drawSelection(canvas: Canvas, id: String, rect: RectF, selected: String) {
        if (id != selected) return
        accent.color = Color.argb(230, 154, 247, 237)
        accent.strokeWidth = 2f * resources.displayMetrics.density
        canvas.drawRoundRect(rect, 8f, 8f, accent)
        val r = 7f * resources.displayMetrics.density
        val points = arrayOf(
            floatArrayOf(rect.left, rect.top),
            floatArrayOf(rect.right, rect.top),
            floatArrayOf(rect.left, rect.bottom),
            floatArrayOf(rect.right, rect.bottom),
        )
        for (point in points) {
            canvas.drawCircle(point[0], point[1], r, accentFill)
            canvas.drawCircle(point[0], point[1], r, accent)
        }
    }

    private fun pressedButtons(): Set<String> {
        val array = state.optJSONArray("pressedButtons") ?: return emptySet()
        val result = HashSet<String>(array.length())
        for (index in 0 until array.length()) result.add(array.optString(index))
        return result
    }
}
