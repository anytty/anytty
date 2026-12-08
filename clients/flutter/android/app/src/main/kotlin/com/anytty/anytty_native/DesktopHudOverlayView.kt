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
import android.util.Base64
import android.util.Log
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.PopupWindow
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import kotlin.math.abs
import kotlin.math.hypot
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Bridge between Flutter's headless desktop session logic and all native
 * Android streaming surfaces.
 *
 * - The zero-latency HUD (gamepad controls, mouse rails, cursor, right menu
 *   button, native toast) renders in a non-touchable transparent [PopupWindow].
 * - All modal interactive surfaces (session menu, settings drawer, live
 *   keyboard dock, profile manager, layout editor, control inspector, session
 *   status) are hosted inside a single in-Activity [FrameLayout] attached to
 *   `android.R.id.content`. This avoids creating secondary `Dialog` windows
 *   (which can disrupt Hybrid Composition `SurfaceView` and Activity focus on
 *   OEM ROMs), guarantees airtight touch isolation, natively participates in
 *   `MainActivity` Back handling, and binds the system IME directly to the
 *   Activity window just like [AndroidTerminalInputBridge].
 */
class DesktopHudOverlayBridge(
    private val activity: Activity,
    messenger: BinaryMessenger,
) {
    companion object {
        private const val TAG = "AnyTTYDesktopHud"
    }

    private val channel = MethodChannel(messenger, "com.anytty.app/desktop-hud")
    private var hudView: DesktopHudOverlayView? = null
    private var hudPopup: PopupWindow? = null

    private var modalHost: ModalHostLayout? = null
    private var directImeView: DesktopDirectImeView? = null
    private var menuView: DesktopHudMenuView? = null
    private var settingsView: DesktopHudSettingsView? = null
    private var keyboardView: DesktopHudKeyboardView? = null
    private var profilesView: DesktopHudProfilesView? = null
    private var editorView: DesktopHudEditorView? = null
    private var inspectorView: DesktopHudInspectorView? = null
    private var statusView: DesktopHudStatusView? = null

    private var attached = false
    private var pendingState = "{}"
    private var pendingCursorStyle: Map<*, *>? = null
    private var lastStatusKind = "hidden"

    init {
        channel.setMethodCallHandler { call: MethodCall, result: MethodChannel.Result ->
            when (call.method) {
                "update" -> {
                    val state = call.arguments as? Map<*, *>
                    pendingState = state?.get("state") as? String ?: "{}"
                    hudView?.update(pendingState)
                    result.success(null)
                }
                "cursorStyle" -> {
                    val args = call.arguments as? Map<*, *>
                    pendingCursorStyle = args
                    hudView?.updateCursorStyle(args)
                    result.success(null)
                }
                "showMenu" -> {
                    val args = call.arguments as? Map<*, *>
                    showMenu(args?.get("state") as? String ?: "{}")
                    result.success(null)
                }
                "hideMenu" -> {
                    hideMenu(notify = false)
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
                    val args = call.arguments as? Map<*, *>
                    val mode = args?.get("mode") as? String ?: DesktopHudKeyboardView.MODE_SYSTEM
                    val remoteOs = args?.get("remoteOs") as? String ?: "macos"
                    showKeyboard(mode = mode, remoteOs = remoteOs)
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
                "updateProfiles" -> {
                    val args = call.arguments as? Map<*, *>
                    profilesView?.update(args?.get("state") as? String ?: "{}")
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
                        ensureAttached()
                        hudView?.showToast(message)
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
        ensureModalHost()
        if (attached && hudPopup?.isShowing == true && hudView?.isAttachedToWindow == true) {
            return
        }
        if (activity.isFinishing || activity.isDestroyed) return
        val decor = activity.window?.decorView ?: run {
            Log.w(TAG, "decorView unavailable")
            return
        }
        if (decor.windowToken == null) {
            decor.postDelayed({ ensureAttached() }, 150)
            return
        }
        val hud = hudView ?: DesktopHudOverlayView(activity).also { hudView = it }
        hud.update(pendingState)
        pendingCursorStyle?.let { hud.updateCursorStyle(it) }
        hudPopup?.dismiss()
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
        hudPopup = window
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
        syncHudModalSuppression()
        Log.i(TAG, "native HUD popup attached size=${decor.width}x${decor.height}")
    }

    private fun ensureModalHost(): ModalHostLayout? {
        if (activity.isFinishing || activity.isDestroyed) return null
        val content = activity.findViewById<ViewGroup>(android.R.id.content) ?: return null
        val existing = modalHost
        if (existing != null && existing.parent === content) {
            return existing
        }
        (existing?.parent as? ViewGroup)?.removeView(existing)
        val host = existing ?: ModalHostLayout(activity)
        content.addView(
            host,
            FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            ),
        )
        modalHost = host
        return host
    }

    private fun mountModal(view: View) {
        val host = ensureModalHost() ?: return
        (view.parent as? ViewGroup)?.removeView(view)
        host.addView(
            view,
            FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            ),
        )
        host.visibility = View.VISIBLE
        host.bringToFront()
        syncHudModalSuppression()
    }

    private fun unmountModal(view: View?) {
        if (view == null) return
        val host = modalHost
        host?.removeView(view)
        if (host != null && host.childCount == 0) {
            host.visibility = View.GONE
        }
        syncHudModalSuppression()
    }

    private fun syncHudModalSuppression() {
        val suppress = menuView != null ||
            settingsView != null ||
            keyboardView != null ||
            profilesView != null ||
            editorView != null ||
            inspectorView != null ||
            statusView != null
        hudView?.setSuppressedByModal(suppress)
    }

    private fun showMenu(state: String) {
        Log.i(TAG, "showMenu")
        hideMenu(notify = false)
        val menu = DesktopHudMenuView(
            activity,
            onAction = { action ->
                Log.i(TAG, "menuAction=$action")
                hideMenu(notify = false)
                channel.invokeMethod("menuAction", action)
            },
            onDismissed = {
                hideMenu(notify = true)
            },
        )
        menu.update(state)
        menuView = menu
        mountModal(menu)
        menu.animateIn()
    }

    private fun hideMenu(notify: Boolean) {
        val view = menuView
        menuView = null
        unmountModal(view)
        if (notify) channel.invokeMethod("menuDismissed", null)
    }

    private fun showSettings(state: String, tab: String) {
        Log.i(TAG, "showSettings tab=$tab")
        hideSettings(notify = false)
        val settings = DesktopHudSettingsView(
            activity,
            onChanged = { values -> channel.invokeMethod("settingsChanged", values) },
            onClosed = { hideSettings(notify = true) },
        )
        settings.update(state, tab)
        settingsView = settings
        mountModal(settings)
        settings.animateIn()
    }

    private fun hideSettings(notify: Boolean) {
        val view = settingsView
        settingsView = null
        unmountModal(view)
        if (notify) channel.invokeMethod("settingsClosed", null)
    }

    private fun showKeyboard(mode: String, remoteOs: String) {
        Log.i(TAG, "showKeyboard mode=$mode remoteOs=$remoteOs")
        if (mode == DesktopHudKeyboardView.MODE_SYSTEM) {
            hideShortcutKeyboard(notify = false)
            showDirectIme()
            return
        }
        hideDirectIme(notify = false)
        hideShortcutKeyboard(notify = false)
        val keyboard = DesktopHudKeyboardView(
            activity,
            initialMode = DesktopHudKeyboardView.MODE_SHORTCUT,
            remoteOs = remoteOs,
            onSendText = { text, sendEnter ->
                channel.invokeMethod(
                    "keyboardSendText",
                    mapOf("text" to text, "sendEnter" to sendEnter),
                )
            },
            onEnter = { channel.invokeMethod("keyboardEnter", null) },
            onKeyTap = { hid, modifiers ->
                channel.invokeMethod(
                    "keyboardKeyTap",
                    mapOf("hid" to hid, "modifiers" to modifiers),
                )
            },
            onSwitchToSystemIme = {
                hideShortcutKeyboard(notify = true)
                channel.invokeMethod("menuAction", "keyboard")
            },
            onClosed = { hideShortcutKeyboard(notify = true) },
        )
        keyboard.attachWindow(activity.window)
        keyboardView = keyboard
        mountModal(keyboard)
        keyboard.open()
    }

    private fun showDirectIme() {
        hideDirectIme(notify = false)
        if (activity.isFinishing || activity.isDestroyed) return
        val content = activity.findViewById<ViewGroup>(android.R.id.content) ?: return
        val ime = DesktopDirectImeView(
            context = activity,
            onDelta = { removed, inserted ->
                channel.invokeMethod(
                    "keyboardDelta",
                    mapOf("removed" to removed, "inserted" to inserted),
                )
            },
            onEnter = { channel.invokeMethod("keyboardEnter", null) },
            onKeyTap = { hid, modifiers ->
                channel.invokeMethod(
                    "keyboardKeyTap",
                    mapOf("hid" to hid, "modifiers" to modifiers),
                )
            },
            onClosed = { hideDirectIme(notify = true) },
        )
        ime.attachWindow(activity.window)
        directImeView = ime
        // Mount as a 1x1 non-touchable view directly on android.R.id.content so
        // there is NO visible input box, NO modal scrim, and NO touch blocking
        // over the remote desktop.
        content.addView(
            ime,
            FrameLayout.LayoutParams(1, 1, Gravity.START or Gravity.BOTTOM),
        )
        ime.open()
    }

    private fun hideDirectIme(notify: Boolean) {
        val view = directImeView
        directImeView = null
        view?.hideIme()
        (view?.parent as? ViewGroup)?.removeView(view)
        if (notify) channel.invokeMethod("keyboardClosed", null)
    }

    private fun hideShortcutKeyboard(notify: Boolean) {
        val view = keyboardView
        keyboardView = null
        view?.hideIme()
        unmountModal(view)
        if (notify) channel.invokeMethod("keyboardClosed", null)
    }

    private fun hideKeyboard(notify: Boolean) {
        val hadDirect = directImeView != null
        val hadShortcut = keyboardView != null
        hideDirectIme(notify = false)
        hideShortcutKeyboard(notify = false)
        if (notify && (hadDirect || hadShortcut)) {
            channel.invokeMethod("keyboardClosed", null)
        }
    }

    private fun showProfiles(state: String) {
        Log.i(TAG, "showProfiles")
        hideProfiles(notify = false)
        val profiles = DesktopHudProfilesView(
            activity,
            onSwitch = { id -> channel.invokeMethod("profileSwitch", id) },
            onSave = { name -> channel.invokeMethod("profileSave", name) },
            onUpdate = { channel.invokeMethod("profileUpdate", null) },
            onRename = { id, name ->
                channel.invokeMethod("profileRename", mapOf("id" to id, "name" to name))
            },
            onDelete = { id -> channel.invokeMethod("profileDelete", id) },
            onClosed = { hideProfiles(notify = true) },
        )
        profiles.update(state)
        profilesView = profiles
        mountModal(profiles)
        profiles.animateIn()
    }

    private fun hideProfiles(notify: Boolean) {
        val view = profilesView
        profilesView = null
        unmountModal(view)
        if (notify) channel.invokeMethod("profilesClosed", null)
    }

    private fun showEditor(state: String) {
        Log.i(TAG, "showEditor")
        if (editorView != null) {
            editorView?.update(state)
            return
        }
        hideEditor(notify = false)
        val editor = DesktopHudEditorView(
            activity,
            onGeometry = { id, x, y, width, height ->
                channel.invokeMethod(
                    "editGeometry",
                    mapOf("id" to id, "x" to x, "y" to y, "width" to width, "height" to height),
                )
            },
            onMouseRail = { side, x, y ->
                channel.invokeMethod(
                    "editMouseRail",
                    mapOf("side" to side, "x" to x, "y" to y),
                )
            },
            onAdd = { kind -> channel.invokeMethod("editAdd", kind) },
            onDelete = { id -> channel.invokeMethod("editDelete", id) },
            onInspect = { controlJson, isStick -> showInspector(controlJson, isStick) },
            onReset = { channel.invokeMethod("editReset", null) },
            onDone = { hideEditor(notify = true) },
        )
        editor.update(state)
        editorView = editor
        mountModal(editor)
    }

    private fun showInspector(controlJson: JSONObject, isStick: Boolean) {
        hideInspector()
        val inspector = DesktopHudInspectorView(
            context = activity,
            controlJson = controlJson,
            isStick = isStick,
            onSaveButton = { id, label, action ->
                channel.invokeMethod(
                    "editUpdateButton",
                    mapOf("id" to id, "label" to label, "action" to action),
                )
            },
            onSaveStick = { id, label, bindings, deadZone, hysteresis, sensitivity, invertX, invertY ->
                channel.invokeMethod(
                    "editUpdateStick",
                    mapOf(
                        "id" to id,
                        "label" to label,
                        "bindings" to bindings,
                        "deadZone" to deadZone,
                        "hysteresis" to hysteresis,
                        "sensitivity" to sensitivity,
                        "invertX" to invertX,
                        "invertY" to invertY,
                    ),
                )
            },
            onDelete = { id -> channel.invokeMethod("editDelete", id) },
            onClosed = { hideInspector() },
        )
        inspectorView = inspector
        mountModal(inspector)
        inspector.animateIn()
    }

    private fun hideInspector() {
        val view = inspectorView
        inspectorView = null
        unmountModal(view)
    }

    private fun hideEditor(notify: Boolean) {
        hideInspector()
        val view = editorView
        editorView = null
        unmountModal(view)
        if (notify) channel.invokeMethod("editDone", null)
    }

    private fun updateStatus(state: String) {
        val parsed = try {
            JSONObject(state)
        } catch (_: Throwable) {
            JSONObject()
        }
        val kind = parsed.optString("kind", "hidden")
        if (kind != lastStatusKind) {
            lastStatusKind = kind
            Log.i(TAG, "updateStatus kind=$kind msg=${parsed.optString("message", "")}")
        }
        if (kind == "hidden") {
            val view = statusView
            statusView = null
            unmountModal(view)
            return
        }
        val existing = statusView
        if (existing != null) {
            existing.update(state)
            return
        }
        val view = DesktopHudStatusView(
            context = activity,
            onRetry = { channel.invokeMethod("retry", null) },
            onExit = { channel.invokeMethod("exitSession", null) },
        )
        view.update(state)
        statusView = view
        mountModal(view)
    }

    fun hasActiveModal(): Boolean =
        inspectorView != null ||
            menuView != null ||
            settingsView != null ||
            keyboardView != null ||
            directImeView != null ||
            profilesView != null ||
            editorView != null

    fun dismissMenuFromSystem(): Boolean {
        return when {
            inspectorView != null -> {
                if (inspectorView?.cancelCaptureIfActive() == true) {
                    true
                } else {
                    inspectorView?.dismissFromSystem() ?: hideInspector()
                    true
                }
            }
            menuView != null -> {
                hideMenu(notify = true)
                true
            }
            settingsView != null -> {
                settingsView?.close() ?: hideSettings(notify = true)
                true
            }
            keyboardView != null -> {
                keyboardView?.close() ?: hideShortcutKeyboard(notify = true)
                true
            }
            directImeView != null -> {
                directImeView?.close() ?: hideDirectIme(notify = true)
                true
            }
            profilesView != null -> {
                profilesView?.close() ?: hideProfiles(notify = true)
                true
            }
            editorView != null -> {
                editorView?.handleBack() ?: hideEditor(notify = true)
                true
            }
            else -> false
        }
    }

    fun close() {
        val hadMenu = menuView != null
        val hadSettings = settingsView != null
        val hadKeyboard = keyboardView != null || directImeView != null
        val hadProfiles = profilesView != null
        val hadEditor = editorView != null

        unmountModal(statusView)
        statusView = null
        hideMenu(notify = false)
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
        hudPopup?.dismiss()
        hudPopup = null
        attached = false
        hudView = null
        (modalHost?.parent as? ViewGroup)?.removeView(modalHost)
        modalHost = null
    }

    /**
     * Full-screen overlay host added inside `android.R.id.content`.
     * Absorbs all touch events while visible so zero touches ever reach
     * Flutter or the remote desktop underneath.
     */
    private class ModalHostLayout(context: Context) : FrameLayout(context) {
        init {
            visibility = GONE
            isClickable = true
            isFocusable = false
            descendantFocusability = ViewGroup.FOCUS_AFTER_DESCENDANTS
            setBackgroundColor(Color.TRANSPARENT)
        }

        override fun onTouchEvent(event: MotionEvent): Boolean = childCount > 0
    }
}

/**
 * Non-touchable transparent HUD surface painted directly on Canvas at zero
 * latency: gamepad controls, mouse rails, right-edge session menu pill,
 * local cursor, and floating native toast.
 */
private class DesktopHudOverlayView(context: Context) : View(context) {
    private val density = resources.displayMetrics.density
    private var state = JSONObject()
    private var suppressedByModal = false
    private var cursorBitmap: Bitmap? = null
    private var cursorWidth = 0f
    private var cursorHeight = 0f
    private var cursorHotspotX = 0f
    private var cursorHotspotY = 0f
    private var cursorDesktopWidth = 0f
    private var cursorDesktopHeight = 0f
    private var toastText: String? = null
    private val clearToastRunnable = Runnable {
        toastText = null
        invalidate()
    }

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val border = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
    private val accent = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
    private val accentFill = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_PRIMARY
        textAlign = Paint.Align.CENTER
        typeface = HudTokens.SANS_BOLD
    }
    private val muted = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }
    private val toastPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_PRIMARY
        textAlign = Paint.Align.CENTER
        typeface = HudTokens.SANS_MEDIUM
        textSize = 13f * density
    }
    private val telemetryLabel = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.ACCENT_BRIGHT
        textAlign = Paint.Align.LEFT
        typeface = HudTokens.SANS_BOLD
        textSize = 10f * density
    }
    private val telemetryValue = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_PRIMARY
        textAlign = Paint.Align.LEFT
        typeface = HudTokens.MONO_MEDIUM
        textSize = 10f * density
    }
    private val telemetryMuted = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = HudTokens.TEXT_SECONDARY
        textAlign = Paint.Align.LEFT
        typeface = HudTokens.MONO_MEDIUM
        textSize = 9f * density
    }

    init {
        isClickable = false
        isFocusable = false
        isFocusableInTouchMode = false
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        setBackgroundColor(Color.TRANSPARENT)
    }

    fun setSuppressedByModal(suppressed: Boolean) {
        if (suppressedByModal == suppressed) return
        suppressedByModal = suppressed
        invalidate()
    }

    fun showToast(message: String) {
        removeCallbacks(clearToastRunnable)
        toastText = message
        invalidate()
        postDelayed(clearToastRunnable, 2200)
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

    override fun onTouchEvent(event: MotionEvent): Boolean = false

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        if (width <= 0 || height <= 0) return

        val hasVisibleState = !suppressedByModal &&
            state.length() > 0 &&
            state.optBoolean("visible", false)
        if (hasVisibleState) {
            val logicalWidth = state.optDouble("width", width.toDouble()).toFloat()
            val logicalHeight = state.optDouble("height", height.toDouble()).toFloat()
            if (logicalWidth > 0f && logicalHeight > 0f) {
                val sx = width / logicalWidth
                val sy = height / logicalHeight
                val config = state.optJSONObject("config")
                if (config != null) {
                    val pressed = pressedButtons()
                    val opacity = config.optDouble("controlOpacity", 1.0).toFloat().coerceIn(0.2f, 1.0f)
                    val showBorders = config.optBoolean("showControlBorders", true)
                    if (config.optBoolean("showMouseButtons", true)) {
                        DesktopControlCanvas.drawMouseRail(
                            canvas, config, width.toFloat(), height.toFloat(),
                            left = true, sx = sx,
                            down = state.optBoolean("mouseLeft", false),
                            opacity = opacity, showBorders = showBorders,
                            fill = fill, border = border, icon = muted,
                        )
                        DesktopControlCanvas.drawMouseRail(
                            canvas, config, width.toFloat(), height.toFloat(),
                            left = false, sx = sx,
                            down = state.optBoolean("mouseRight", false),
                            opacity = opacity, showBorders = showBorders,
                            fill = fill, border = border, icon = muted,
                        )
                    }
                    if (config.optBoolean("showQuickActions", true)) {
                        val zoomActive = state.optBoolean("zoomHoldActive", false)
                        val zoomScale = state.optDouble("zoomScale", 1.0).toFloat()
                        val zoomLabel = if (zoomScale > 1.02f) {
                            String.format(Locale.US, "%.1f×", zoomScale)
                        } else {
                            "缩放"
                        }
                        DesktopControlCanvas.drawQuickAction(
                            canvas, config, width.toFloat(), height.toFloat(),
                            kind = "zoomHold", label = zoomLabel,
                            sx = sx,
                            active = zoomActive,
                            highlighted = zoomScale > 1.02f,
                            opacity = opacity, showBorders = showBorders,
                            fill = fill, border = border, icon = muted, text = text,
                        )
                        DesktopControlCanvas.drawQuickAction(
                            canvas, config, width.toFloat(), height.toFloat(),
                            kind = "systemKeyboard", label = "输入",
                            sx = sx,
                            active = false, highlighted = false,
                            opacity = opacity, showBorders = showBorders,
                            fill = fill, border = border, icon = muted, text = text,
                        )
                        DesktopControlCanvas.drawQuickAction(
                            canvas, config, width.toFloat(), height.toFloat(),
                            kind = "shortcutKeyboard", label = "快捷",
                            sx = sx,
                            active = false, highlighted = false,
                            opacity = opacity, showBorders = showBorders,
                            fill = fill, border = border, icon = muted, text = text,
                        )
                    }
                    if (config.optBoolean("showGamepad", false)) {
                        for (id in stringList(state.optJSONArray("order"))) {
                            val button = findById(config.optJSONArray("buttons"), id)
                            if (button != null) {
                                DesktopControlCanvas.drawButton(
                                    canvas, button, width.toFloat(), height.toFloat(),
                                    sx = sx, sy = sy, pressed = id in pressed,
                                    opacity = opacity, showBorders = showBorders,
                                    fill = fill, border = border, text = text,
                                )
                                continue
                            }
                            val stick = findById(config.optJSONArray("sticks"), id)
                            if (stick != null) {
                                val vec = state.optJSONObject("sticks")?.optJSONArray(id)
                                val dx = vec?.optDouble(0, 0.0)?.toFloat() ?: 0f
                                val dy = vec?.optDouble(1, 0.0)?.toFloat() ?: 0f
                                DesktopControlCanvas.drawStick(
                                    canvas, stick, width.toFloat(), height.toFloat(),
                                    sx = sx, sy = sy, dx = dx, dy = dy,
                                    opacity = opacity, showBorders = showBorders,
                                    fill = fill, border = border, icon = muted,
                                    knobFill = accentFill, knobStroke = accent,
                                )
                            }
                        }
                    }
                    if (!state.optBoolean("editing", false)) {
                        drawMenuButton(canvas, sx)
                    }
                }
                if (!state.optBoolean("editing", false)) {
                    drawCursor(canvas)
                    drawTelemetry(canvas, sx)
                }
            }
        }

        drawToast(canvas)
    }

    private fun drawTelemetry(canvas: Canvas, sx: Float) {
        val telemetry = state.optJSONObject("telemetry") ?: return
        if (!telemetry.optBoolean("visible", true)) return

        val margin = 8f * sx
        val barH = 34f * sx
        val left = margin
        val right = width - margin
        val top = margin
        val rect = RectF(left, top, right, top + barH)

        // A single wide, quiet strip. No boxed border: the translucent fill
        // and one hairline of accent are enough to read it over any desktop.
        fill.color = Color.argb(188, 8, 14, 20)
        canvas.drawRoundRect(rect, 7f * sx, 7f * sx, fill)
        accentFill.color = Color.argb(185, 94, 234, 212)
        canvas.drawRoundRect(
            RectF(left + 10f * sx, top + barH - 1.5f * sx, right - 10f * sx, top + barH),
            0.75f * sx,
            0.75f * sx,
            accentFill,
        )

        val centerY = top + barH / 2f
        val dotX = left + 17f * sx
        canvas.drawCircle(dotX, centerY, 3.3f * sx, accentFill)

        telemetryLabel.textSize = 9.3f * sx
        telemetryLabel.color = HudTokens.ACCENT_BRIGHT
        telemetryLabel.textAlign = Paint.Align.LEFT
        val liveX = dotX + 9f * sx
        canvas.drawText("LIVE", liveX, centerY + 3.2f * sx, telemetryLabel)

        val rawCodec = telemetry.optString("codec", "")
        val codec = when (rawCodec.lowercase(Locale.US)) {
            "pyrowave", "pyro" -> "PYROWAVE"
            "h265", "hevc" -> "H.265"
            "h264", "avc" -> "H.264"
            else -> rawCodec.ifEmpty { "CODEC —" }.uppercase(Locale.US)
        }
        telemetryValue.textSize = 11.5f * sx
        telemetryValue.color = HudTokens.TEXT_PRIMARY
        telemetryValue.textAlign = Paint.Align.LEFT
        val codecX = liveX + telemetryLabel.measureText("LIVE") + 14f * sx
        canvas.drawText(codec, codecX, centerY + 4f * sx, telemetryValue)

        val backend = telemetry.optString("backend", "")
        var metricsX = codecX + telemetryValue.measureText(codec) + 12f * sx
        if (backend.isNotEmpty()) {
            telemetryMuted.textSize = 8.5f * sx
            telemetryMuted.color = HudTokens.TEXT_SECONDARY
            telemetryMuted.textAlign = Paint.Align.LEFT
            canvas.drawText("· $backend", metricsX, centerY + 3.2f * sx, telemetryMuted)
            metricsX += telemetryMuted.measureText("· $backend") + 18f * sx
        }

        val fps = telemetry.optInt("fps", -1)
        val fpsText = if (fps >= 0) "$fps FPS" else "FPS —"
        telemetryValue.textSize = 11.5f * sx
        telemetryValue.color = HudTokens.ACCENT_BRIGHT
        telemetryValue.textAlign = Paint.Align.LEFT
        canvas.drawText(fpsText, metricsX, centerY + 4f * sx, telemetryValue)
        metricsX += telemetryValue.measureText(fpsText) + 20f * sx

        val rtt = telemetry.optInt("rttMs", -1)
        val decode = telemetry.optInt("decodeMs", -1)
        val encode = telemetry.optInt("encodeMs", -1)
        fun ms(value: Int): String = if (value >= 0) "${value}ms" else "—"
        telemetryMuted.textSize = 9.3f * sx
        telemetryMuted.color = HudTokens.TEXT_SECONDARY
        telemetryMuted.textAlign = Paint.Align.LEFT
        val details = "RTT ${ms(rtt)}   DEC ${ms(decode)}   ENC ${ms(encode)}"
        canvas.drawText(details, metricsX, centerY + 3.4f * sx, telemetryMuted)

        val bitrate = telemetry.optDouble("bitrateMbps", -1.0)
        val bitrateText = when {
            bitrate < 0.0 -> "—"
            bitrate < 1.0 -> "${(bitrate * 1000.0).roundToInt()} Kbps"
            else -> String.format(Locale.US, "%.1f Mbps", bitrate)
        }
        telemetryValue.textSize = 10.5f * sx
        telemetryValue.color = HudTokens.TEXT_PRIMARY
        telemetryValue.textAlign = Paint.Align.RIGHT
        canvas.drawText(bitrateText, right - 14f * sx, centerY + 3.6f * sx, telemetryValue)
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

    private fun drawMenuButton(canvas: Canvas, sx: Float) {
        val radius = 22f * sx
        val cx = width - 26f * sx
        val cy = height / 2f
        fill.color = Color.argb(95, 0, 0, 0)
        canvas.drawCircle(cx, cy + 2f * sx, radius, fill)
        fill.color = Color.argb(210, 15, 21, 29)
        canvas.drawCircle(cx, cy, radius, fill)
        accent.color = Color.argb(185, 45, 212, 191)
        accent.strokeWidth = 1.35f * sx
        canvas.drawCircle(cx, cy, radius, accent)
        muted.color = HudTokens.ACCENT_BRIGHT
        muted.strokeWidth = 2f * sx
        val lineW = radius * 0.44f
        canvas.drawLine(cx - lineW, cy - lineW * 0.56f, cx + lineW, cy - lineW * 0.56f, muted)
        canvas.drawLine(cx - lineW * 0.72f, cy, cx + lineW, cy, muted)
        canvas.drawLine(cx - lineW, cy + lineW * 0.56f, cx + lineW, cy + lineW * 0.56f, muted)
    }

    private fun drawCursor(canvas: Canvas) {
        val cursor = state.optJSONObject("cursor") ?: return
        if (!cursor.optBoolean("visible", false)) return
        val x = cursor.optDouble("x", 0.5).toFloat() * width
        val y = cursor.optDouble("y", 0.5).toFloat() * height
        val bitmap = cursorBitmap
        if (bitmap == null || cursorWidth <= 0 || cursorHeight <= 0) {
            val s = density
            val p = Path().apply {
                moveTo(x, y)
                lineTo(x, y + 15f * s)
                lineTo(x + 4.2f * s, y + 11f * s)
                lineTo(x + 8.5f * s, y + 17.5f * s)
                lineTo(x + 11f * s, y + 16f * s)
                lineTo(x + 7f * s, y + 9.5f * s)
                lineTo(x + 12.5f * s, y + 9f * s)
                close()
            }
            border.color = Color.argb(200, 0, 0, 0)
            border.strokeWidth = 2.4f * s
            canvas.drawPath(p, border)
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

    private fun drawToast(canvas: Canvas) {
        val msg = toastText ?: return
        val maxTextW = width - 80f * density
        val textW = min(maxTextW, toastPaint.measureText(msg))
        val pillW = textW + 32f * density
        val pillH = 38f * density
        val cx = width / 2f
        val bottom = height - 28f * density
        val rect = RectF(cx - pillW / 2f, bottom - pillH, cx + pillW / 2f, bottom)

        fill.color = Color.argb(242, 16, 22, 30)
        canvas.drawRoundRect(rect, pillH / 2f, pillH / 2f, fill)
        border.color = HudTokens.BORDER_ACCENT
        border.strokeWidth = 1f * density
        canvas.drawRoundRect(rect, pillH / 2f, pillH / 2f, border)
        val m = toastPaint.fontMetrics
        canvas.drawText(msg, cx, rect.centerY() - (m.ascent + m.descent) / 2f, toastPaint)
    }

    private fun pressedButtons(): Set<String> {
        val array = state.optJSONArray("pressedButtons") ?: return emptySet()
        val result = HashSet<String>(array.length())
        for (index in 0 until array.length()) result.add(array.optString(index))
        return result
    }
}

/** Shared zero-allocation Canvas renderer for virtual controls (used by both HUD and Editor). */
internal object DesktopControlCanvas {
    private fun scaleAlpha(color: Int, opacity: Float): Int {
        val a = (Color.alpha(color) * opacity).roundToInt().coerceIn(0, 255)
        return Color.argb(a, Color.red(color), Color.green(color), Color.blue(color))
    }

    fun drawButton(
        canvas: Canvas,
        button: JSONObject,
        viewW: Float,
        viewH: Float,
        sx: Float,
        sy: Float,
        pressed: Boolean,
        opacity: Float,
        showBorders: Boolean,
        fill: Paint,
        border: Paint,
        text: Paint,
    ) {
        val x = button.optDouble("x", 0.5).toFloat() * viewW
        val y = button.optDouble("y", 0.5).toFloat() * viewH
        val w = button.optDouble("width", 54.0).toFloat() * sx
        val h = button.optDouble("height", 54.0).toFloat() * sy
        val rect = RectF(x - w / 2f, y - h / 2f, x + w / 2f, y + h / 2f)
        val circle = button.optString("kind") == "circleButton"
        val r = 14f * sx

        if (pressed) {
            fill.color = scaleAlpha(Color.argb(155, 45, 212, 191), opacity)
            border.color = scaleAlpha(HudTokens.ACCENT_BRIGHT, opacity)
            border.strokeWidth = 2f * sx
        } else {
            fill.color = scaleAlpha(Color.argb(138, 12, 18, 25), opacity)
            border.color = scaleAlpha(Color.argb(86, 255, 255, 255), opacity)
            border.strokeWidth = 1.25f * sx
        }
        val drawBorder = pressed || showBorders
        if (circle) {
            canvas.drawOval(rect, fill)
            if (drawBorder) canvas.drawOval(rect, border)
        } else {
            canvas.drawRoundRect(rect, r, r, fill)
            if (drawBorder) canvas.drawRoundRect(rect, r, r, border)
        }

        val label = button.optString("label", "")
        text.textAlign = Paint.Align.CENTER
        text.typeface = HudTokens.SANS_BOLD
        text.color = scaleAlpha(if (pressed) HudTokens.ACCENT_ON else HudTokens.TEXT_PRIMARY, opacity)
        text.textSize = min(w, h) * (if (label.length > 2) 0.24f else 0.34f)
        val baseline = y - (text.descent() + text.ascent()) / 2f
        canvas.drawText(label, x, baseline, text)
    }

    fun drawStick(
        canvas: Canvas,
        stick: JSONObject,
        viewW: Float,
        viewH: Float,
        sx: Float,
        sy: Float,
        dx: Float,
        dy: Float,
        opacity: Float,
        showBorders: Boolean,
        fill: Paint,
        border: Paint,
        icon: Paint,
        knobFill: Paint,
        knobStroke: Paint,
    ) {
        val x = stick.optDouble("x", 0.5).toFloat() * viewW
        val y = stick.optDouble("y", 0.5).toFloat() * viewH
        val w = stick.optDouble("width", 132.0).toFloat() * sx
        val h = stick.optDouble("height", 132.0).toFloat() * sy
        val rect = RectF(x - w / 2f, y - h / 2f, x + w / 2f, y + h / 2f)
        val kind = stick.optString("kind")
        val isLook = kind == "lookStick"

        fill.color = scaleAlpha(Color.argb(88, 10, 15, 22), opacity)
        canvas.drawOval(rect, fill)
        if (showBorders) {
            border.color = scaleAlpha(
                if (isLook) Color.argb(150, 167, 139, 250) else Color.argb(85, 255, 255, 255),
                opacity,
            )
            border.strokeWidth = 1.3f * sx
            canvas.drawOval(rect, border)
        }

        val active = dx != 0f || dy != 0f
        val deadZone = stick.optDouble("deadZone", 0.28).toFloat().coerceAtLeast(0.18f)
        val short = min(w, h)
        val knob = short * 0.38f
        val travel = short * 0.31f

        when (kind) {
            "lookStick" -> {
                icon.color = scaleAlpha(Color.argb(95, 196, 181, 253), opacity)
                icon.strokeWidth = 1.4f * sx
                canvas.drawCircle(x, y, short * 0.17f, icon)
                canvas.drawLine(x - short * 0.24f, y, x - short * 0.11f, y, icon)
                canvas.drawLine(x + short * 0.11f, y, x + short * 0.24f, y, icon)
                canvas.drawLine(x, y - short * 0.24f, x, y - short * 0.11f, icon)
                canvas.drawLine(x, y + short * 0.11f, x, y + short * 0.24f, icon)
            }
            "dpad" -> {
                val r = short * 0.34f
                val mag = hypot(dx, dy)
                val horiz = mag >= deadZone && abs(dx) >= abs(dy)
                val vert = mag >= deadZone && abs(dy) > abs(dx)
                fun arrow(ax: Float, ay: Float, bx: Float, by: Float, cx: Float, cy: Float, lit: Boolean) {
                    val p = Path().apply {
                        moveTo(ax, ay)
                        lineTo(bx, by)
                        lineTo(cx, cy)
                        close()
                    }
                    fill.color = scaleAlpha(if (lit) HudTokens.ACCENT_BRIGHT else Color.argb(85, 255, 255, 255), opacity)
                    canvas.drawPath(p, fill)
                }
                arrow(x, y - r, x - r * 0.24f, y - r * 0.66f, x + r * 0.24f, y - r * 0.66f, vert && dy < 0f)
                arrow(x, y + r, x - r * 0.24f, y + r * 0.66f, x + r * 0.24f, y + r * 0.66f, vert && dy > 0f)
                arrow(x - r, y, x - r * 0.66f, y - r * 0.24f, x - r * 0.66f, y + r * 0.24f, horiz && dx < 0f)
                arrow(x + r, y, x + r * 0.66f, y - r * 0.24f, x + r * 0.66f, y + r * 0.24f, horiz && dx > 0f)
            }
            else -> {
                icon.color = scaleAlpha(Color.argb(65, 255, 255, 255), opacity)
                icon.strokeWidth = 1.5f * sx
                canvas.drawLine(x - short * 0.14f, y, x + short * 0.14f, y, icon)
                canvas.drawLine(x, y - short * 0.14f, x, y + short * 0.14f, icon)
            }
        }

        val kx = x + dx * travel
        val ky = y + dy * travel
        knobFill.color = scaleAlpha(
            when {
                isLook && active -> Color.argb(125, 167, 139, 250)
                isLook -> Color.argb(95, 28, 22, 46)
                active -> Color.argb(125, 45, 212, 191)
                else -> Color.argb(115, 15, 22, 30)
            },
            opacity,
        )
        knobStroke.color = scaleAlpha(
            when {
                isLook -> HudTokens.PURPLE
                active -> HudTokens.ACCENT_BRIGHT
                else -> Color.argb(165, 94, 234, 212)
            },
            opacity,
        )
        knobStroke.strokeWidth = 1.75f * sx
        canvas.drawCircle(kx, ky, knob / 2f, knobFill)
        if (showBorders || active) canvas.drawCircle(kx, ky, knob / 2f, knobStroke)
    }

    fun drawMouseRail(
        canvas: Canvas,
        config: JSONObject,
        viewW: Float,
        viewH: Float,
        left: Boolean,
        sx: Float,
        down: Boolean,
        opacity: Float,
        showBorders: Boolean,
        fill: Paint,
        border: Paint,
        icon: Paint,
    ) {
        val key = if (left) "leftMouse" else "rightMouse"
        val cx = config.optDouble("${key}X", if (left) 0.055 else 0.945).toFloat() * viewW
        val cy = config.optDouble("${key}Y", 0.78).toFloat() * viewH
        val w = config.optDouble("${key}Width", 0.06).toFloat() * viewW
        val h = config.optDouble("${key}Height", 0.10).toFloat() * viewH
        val rect = RectF(cx - w / 2f, cy - h / 2f, cx + w / 2f, cy + h / 2f)

        fill.color = scaleAlpha(if (down) Color.argb(150, 45, 212, 191) else Color.argb(122, 12, 18, 25), opacity)
        canvas.drawOval(rect, fill)
        if (down || showBorders) {
            border.color = scaleAlpha(if (down) HudTokens.ACCENT_BRIGHT else Color.argb(92, 255, 255, 255), opacity)
            border.strokeWidth = (if (down) 2f else 1.25f) * sx
            canvas.drawOval(rect, border)
        }

        val body = RectF(cx - w * 0.18f, cy - h * 0.25f, cx + w * 0.18f, cy + h * 0.25f)
        icon.color = scaleAlpha(if (down) HudTokens.ACCENT_ON else Color.argb(190, 255, 255, 255), opacity)
        icon.strokeWidth = 1.5f * sx
        canvas.drawRoundRect(body, w * 0.11f, w * 0.11f, icon)
        fill.color = scaleAlpha(if (down) HudTokens.ACCENT_ON else HudTokens.ACCENT_BRIGHT, opacity)
        val half = RectF(
            if (left) body.left + 1.5f else body.centerX(),
            body.top + 1.5f,
            if (left) body.centerX() else body.right - 1.5f,
            body.top + body.height() * 0.36f,
        )
        canvas.drawRoundRect(half, w * 0.06f, w * 0.06f, fill)
    }

    fun quickActionDefaultPos(kind: String): Pair<Double, Double> = when (kind) {
        "zoomHold" -> 0.055 to 0.32
        "systemKeyboard" -> 0.945 to 0.23
        "shortcutKeyboard" -> 0.945 to 0.36
        else -> 0.5 to 0.5
    }

    fun quickActionRect(
        config: JSONObject,
        viewW: Float,
        viewH: Float,
        kind: String,
        sx: Float,
    ): RectF {
        val (defX, defY) = quickActionDefaultPos(kind)
        val cx = config.optDouble("${kind}X", defX).toFloat() * viewW
        val cy = config.optDouble("${kind}Y", defY).toFloat() * viewH
        val size = 46f * sx
        return RectF(cx - size / 2f, cy - size / 2f, cx + size / 2f, cy + size / 2f)
    }

    fun drawQuickAction(
        canvas: Canvas,
        config: JSONObject,
        viewW: Float,
        viewH: Float,
        kind: String,
        label: String,
        sx: Float,
        active: Boolean,
        highlighted: Boolean,
        opacity: Float,
        showBorders: Boolean,
        fill: Paint,
        border: Paint,
        icon: Paint,
        text: Paint,
    ) {
        val rect = quickActionRect(config, viewW, viewH, kind, sx)
        val r = rect.width() / 2f
        val cx = rect.centerX()
        val cy = rect.centerY()

        fill.color = scaleAlpha(
            when {
                active -> Color.argb(185, 45, 212, 191)
                highlighted -> Color.argb(150, 18, 48, 48)
                else -> Color.argb(132, 12, 18, 25)
            },
            opacity,
        )
        canvas.drawCircle(cx, cy, r, fill)

        if (active || highlighted || showBorders) {
            border.color = scaleAlpha(
                when {
                    active -> HudTokens.ACCENT_BRIGHT
                    highlighted -> HudTokens.BORDER_ACCENT
                    else -> Color.argb(96, 255, 255, 255)
                },
                opacity,
            )
            border.strokeWidth = (if (active) 2.2f else 1.25f) * sx
            canvas.drawCircle(cx, cy, r, border)
        }

        val glyphColor = scaleAlpha(
            when {
                active -> HudTokens.ACCENT_ON
                highlighted -> HudTokens.ACCENT_BRIGHT
                else -> Color.argb(230, 240, 246, 252)
            },
            opacity,
        )
        icon.color = glyphColor
        icon.strokeWidth = 1.6f * sx
        val iconY = cy - 5.5f * sx
        when (kind) {
            "zoomHold" -> {
                val lensR = 5.8f * sx
                canvas.drawCircle(cx - 1.5f * sx, iconY - 1f * sx, lensR, icon)
                canvas.drawLine(
                    cx + 2.8f * sx,
                    iconY + 3.2f * sx,
                    cx + 7.2f * sx,
                    iconY + 7.5f * sx,
                    icon,
                )
            }
            "systemKeyboard" -> {
                val kb = RectF(cx - 9f * sx, iconY - 5.5f * sx, cx + 9f * sx, iconY + 5.5f * sx)
                canvas.drawRoundRect(kb, 2.5f * sx, 2.5f * sx, icon)
                // Mini key dots inside
                for (dx in listOf(-4.5f, 0f, 4.5f)) {
                    canvas.drawPoint(cx + dx * sx, iconY - 1.5f * sx, icon)
                }
                canvas.drawLine(cx - 4.5f * sx, iconY + 2.5f * sx, cx + 4.5f * sx, iconY + 2.5f * sx, icon)
            }
            "shortcutKeyboard" -> {
                // Command / shortcut badge glyph
                val box = RectF(cx - 5f * sx, iconY - 4.5f * sx, cx + 5f * sx, iconY + 4.5f * sx)
                canvas.drawRoundRect(box, 2f * sx, 2f * sx, icon)
                val loopR = 2.4f * sx
                canvas.drawCircle(box.left - loopR * 0.6f, box.top - loopR * 0.6f, loopR, icon)
                canvas.drawCircle(box.right + loopR * 0.6f, box.top - loopR * 0.6f, loopR, icon)
                canvas.drawCircle(box.left - loopR * 0.6f, box.bottom + loopR * 0.6f, loopR, icon)
                canvas.drawCircle(box.right + loopR * 0.6f, box.bottom + loopR * 0.6f, loopR, icon)
            }
        }

        text.textAlign = Paint.Align.CENTER
        text.typeface = if (active || highlighted) HudTokens.SANS_BOLD else HudTokens.SANS_MEDIUM
        text.textSize = 9.5f * sx
        text.color = glyphColor
        canvas.drawText(label, cx, cy + 14.5f * sx, text)
    }
}
