package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.text.Editable
import android.text.InputType
import android.text.TextWatcher
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.KeyEvent
import android.view.ViewTreeObserver
import android.view.Window
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.TextView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsAnimationCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import kotlin.math.max
import kotlin.math.min

/**
 * Native live keyboard dock for the Android desktop session.
 *
 * Mounted directly inside `MainActivity`'s `android.R.id.content` modal host
 * so the Android IME attaches cleanly to the Activity window without creating
 * a secondary Dialog window, while [WindowInsetsCompat.Type.ime] +
 * [WindowInsetsAnimationCompat] smoothly lift the floating dock above the soft
 * keyboard even when `windowSoftInputMode="adjustNothing"`.
 */
internal class DesktopHudKeyboardView(
    context: Context,
    private val onDelta: (removed: Int, inserted: String) -> Unit,
    private val onEnter: () -> Unit,
    private val onKeyTap: (hid: Int, modifiers: List<Int>) -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private val edit: RemoteInputEditText
    private val dockContainer: LinearLayout
    private var hostWindow: Window? = null
    private var previous = ""
    private var closed = false
    private var lastBottomOffset = -1
    private val activeModifiers = LinkedHashSet<Int>()
    private val modifierChips = LinkedHashMap<Int, TextView>()
    private val globalLayoutListener = ViewTreeObserver.OnGlobalLayoutListener {
        syncInsetsFromRoot()
    }

    init {
        setBackgroundColor(HudTokens.SCRIM_LIGHT)
        isClickable = true
        setOnClickListener { close() }

        val dock = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = HudTokens.rounded(
                context,
                HudTokens.PANEL_BG,
                18f,
                HudTokens.BORDER,
                1f,
            )
            elevation = HudTokens.dpf(context, 16f)
            setPadding(
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 12f),
            )
            isClickable = true
        }
        dockContainer = dock

        // Quick-key & sticky-modifier strip
        val quickRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val modifiers = listOf(
            DesktopHidKeys.MOD_CTRL to "Ctrl",
            DesktopHidKeys.MOD_ALT to "Alt",
            DesktopHidKeys.MOD_SHIFT to "Shift",
            DesktopHidKeys.MOD_META to "Cmd",
        )
        for ((hid, label) in modifiers) {
            val chip = buildQuickChip(label, isModifier = true) {
                toggleModifier(hid)
            }
            modifierChips[hid] = chip
            quickRow.addView(chip, quickChipParams())
        }
        // Subtle separator between modifiers and action keys
        quickRow.addView(
            android.view.View(context).apply {
                setBackgroundColor(HudTokens.BORDER)
            },
            LinearLayout.LayoutParams(HudTokens.dp(context, 1f), HudTokens.dp(context, 18f)).apply {
                leftMargin = HudTokens.dp(context, 4f)
                rightMargin = HudTokens.dp(context, 8f)
            },
        )
        for (qk in DesktopHidKeys.KEYBOARD_QUICK_KEYS) {
            quickRow.addView(
                buildQuickChip(qk.label, isModifier = false) {
                    val mods = activeModifiers.toList()
                    onKeyTap(qk.hid, mods)
                    clearModifiers()
                },
                quickChipParams(),
            )
        }

        val quickScroll = HorizontalScrollView(context).apply {
            isHorizontalScrollBarEnabled = false
            overScrollMode = OVER_SCROLL_NEVER
            addView(quickRow)
        }

        val topBar = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        topBar.addView(
            quickScroll,
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                rightMargin = HudTokens.dp(context, 8f)
            },
        )
        topBar.addView(
            HudIconButton(
                context = context,
                icon = "close",
                tint = HudTokens.TEXT_SECONDARY,
                bgColor = HudTokens.CONTROL_BG,
                borderColor = HudTokens.BORDER_SUBTLE,
                sizeDp = 32f,
            ) { close() },
        )
        dock.addView(topBar)

        // Input row: live EditText + Enter pill button
        edit = RemoteInputEditText(context, onEmptyBackspace = {
            if (!closed) onDelta(1, "")
        }).apply {
            hint = "输入内容实时发送到远端…"
            setHintTextColor(HudTokens.TEXT_MUTED)
            setTextColor(HudTokens.TEXT_PRIMARY)
            textSize = 15f
            typeface = HudTokens.SANS_REGULAR
            isSingleLine = true
            inputType = InputType.TYPE_CLASS_TEXT or
                InputType.TYPE_TEXT_VARIATION_NORMAL or
                InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            imeOptions = EditorInfo.IME_ACTION_SEND or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
            setPadding(
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 10f),
            )
            background = HudTokens.rounded(
                context,
                HudTokens.CONTROL_BG,
                12f,
                HudTokens.BORDER_ACCENT,
                1.2f,
            )
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
                override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) = Unit
                override fun afterTextChanged(s: Editable?) {
                    if (closed) return
                    handleTextChange(s?.toString().orEmpty())
                }
            })
            setOnClickListener { showSoftKeyboard() }
            setOnEditorActionListener { _, actionId, event ->
                val isEnter = actionId == EditorInfo.IME_ACTION_SEND ||
                    actionId == EditorInfo.IME_ACTION_DONE ||
                    actionId == EditorInfo.IME_ACTION_GO ||
                    (event != null && event.keyCode == KeyEvent.KEYCODE_ENTER && event.action == KeyEvent.ACTION_DOWN)
                if (isEnter) {
                    sendEnter()
                    true
                } else {
                    false
                }
            }
        }

        val enterBtn = HudComponents.button(
            context = context,
            label = "Enter ↵",
            variant = HudComponents.ButtonVariant.PRIMARY,
            heightDp = 42f,
        ) { sendEnter() }

        val inputRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                edit,
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 42f), 1f).apply {
                    rightMargin = HudTokens.dp(context, 8f)
                },
            )
            addView(
                enterBtn,
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, HudTokens.dp(context, 42f)),
            )
        }
        dock.addView(
            inputRow,
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                topMargin = HudTokens.dp(context, 8f)
            },
        )

        addView(
            dock,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM).apply {
                val margin = HudTokens.dp(context, 10f)
                leftMargin = margin
                rightMargin = margin
                bottomMargin = margin
            },
        )

        ViewCompat.setOnApplyWindowInsetsListener(this) { _, insets ->
            applyWindowInsets(insets)
            insets
        }
        ViewCompat.setWindowInsetsAnimationCallback(
            this,
            object : WindowInsetsAnimationCompat.Callback(DISPATCH_MODE_CONTINUE_ON_SUBTREE) {
                override fun onProgress(
                    insets: WindowInsetsCompat,
                    runningAnimations: MutableList<WindowInsetsAnimationCompat>,
                ): WindowInsetsCompat {
                    applyWindowInsets(insets)
                    return insets
                }

                override fun onEnd(animation: WindowInsetsAnimationCompat) {
                    super.onEnd(animation)
                    syncInsetsFromRoot()
                }
            },
        )
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        viewTreeObserver.addOnGlobalLayoutListener(globalLayoutListener)
        post { syncInsetsFromRoot() }
    }

    override fun onDetachedFromWindow() {
        viewTreeObserver.removeOnGlobalLayoutListener(globalLayoutListener)
        super.onDetachedFromWindow()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        post { syncInsetsFromRoot() }
    }

    private fun syncInsetsFromRoot() {
        val rootInsets = ViewCompat.getRootWindowInsets(this)
            ?: hostWindow?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
            ?: return
        applyWindowInsets(rootInsets)
    }

    private fun applyWindowInsets(insets: WindowInsetsCompat) {
        val ime = if (insets.isVisible(WindowInsetsCompat.Type.ime())) {
            insets.getInsets(WindowInsetsCompat.Type.ime()).bottom
        } else {
            0
        }
        val nav = insets.getInsets(WindowInsetsCompat.Type.navigationBars()).bottom
        val cutout = insets.displayCutout
        val leftInset = max(cutout?.safeInsetLeft ?: 0, insets.getInsets(WindowInsetsCompat.Type.systemBars()).left)
        val rightInset = max(cutout?.safeInsetRight ?: 0, insets.getInsets(WindowInsetsCompat.Type.systemBars()).right)
        val bottomOffset = max(ime, nav)
        val margin = HudTokens.dp(context, 10f)
        val lp = dockContainer.layoutParams as LayoutParams
        val maxW = if (width > 0) min(width - leftInset - rightInset - margin * 2, HudTokens.dp(context, 760f)) else LayoutParams.MATCH_PARENT
        val targetW = if (width > 0) max(HudTokens.dp(context, 300f), maxW) else LayoutParams.MATCH_PARENT
        if (lastBottomOffset == bottomOffset && lp.width == targetW && lp.leftMargin == leftInset + margin && lp.rightMargin == rightInset + margin) {
            return
        }
        lastBottomOffset = bottomOffset
        lp.width = targetW
        lp.gravity = Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL
        lp.leftMargin = leftInset + margin
        lp.rightMargin = rightInset + margin
        lp.bottomMargin = bottomOffset + margin
        dockContainer.layoutParams = lp
    }

    fun attachWindow(window: Window?) {
        hostWindow = window
    }

    fun open() {
        HudTokens.animatePanelEnter(dockContainer, fromBottom = true)
        edit.requestFocus()
        edit.post { showSoftKeyboard() }
        postDelayed({
            if (!closed && !isImeVisible()) showSoftKeyboard()
        }, 180)
    }

    fun hideIme() {
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(edit.windowToken ?: windowToken, 0)
        edit.clearFocus()
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, edit).hide(WindowInsetsCompat.Type.ime())
        }
    }

    fun close() {
        if (closed) return
        closed = true
        hideIme()
        onClosed()
    }

    private fun isImeVisible(): Boolean {
        val insets = ViewCompat.getRootWindowInsets(this)
            ?: hostWindow?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
            ?: return false
        return insets.isVisible(WindowInsetsCompat.Type.ime())
    }

    private fun showSoftKeyboard() {
        if (closed) return
        edit.requestFocus()
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.restartInput(edit)
        imm.showSoftInput(edit, InputMethodManager.SHOW_IMPLICIT)
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, edit).show(WindowInsetsCompat.Type.ime())
        }
    }

    private fun sendEnter() {
        if (closed) return
        val mods = activeModifiers.toList()
        if (mods.isNotEmpty()) {
            onKeyTap(0x28, mods)
            clearModifiers()
        } else {
            onEnter()
        }
        // Reset local buffer after sending Enter so the input bar stays tidy.
        if (edit.text?.isNotEmpty() == true) {
            previous = ""
            edit.setText("")
        }
    }

    private fun handleTextChange(value: String) {
        val (removed, inserted) = DesktopHidKeys.computeTextDelta(previous, value)
        previous = value
        if (removed > 0) onDelta(removed, "")
        if (inserted.isNotEmpty()) {
            // If a sticky modifier (Ctrl/Alt/Cmd) is toggled and the user types a
            // single character, dispatch it as a modified HID key shortcut!
            if (activeModifiers.isNotEmpty() && inserted.length == 1) {
                val hid = DesktopHidKeys.parseManualHid(inserted)
                if (hid != null) {
                    val mods = activeModifiers.toList()
                    onKeyTap(hid, mods)
                    clearModifiers()
                    previous = ""
                    edit.setText("")
                    return
                }
            }
            onDelta(0, inserted)
        }
    }

    private fun toggleModifier(hid: Int) {
        if (!activeModifiers.add(hid)) {
            activeModifiers.remove(hid)
        }
        updateModifierChip(hid)
    }

    private fun clearModifiers() {
        if (activeModifiers.isEmpty()) return
        val keys = activeModifiers.toList()
        activeModifiers.clear()
        for (hid in keys) updateModifierChip(hid)
    }

    private fun updateModifierChip(hid: Int) {
        val chip = modifierChips[hid] ?: return
        val active = hid in activeModifiers
        chip.setTextColor(if (active) HudTokens.ACCENT_ON else HudTokens.TEXT_PRIMARY)
        chip.background = HudTokens.rounded(
            context,
            if (active) HudTokens.ACCENT else HudTokens.CONTROL_BG,
            8f,
            if (active) HudTokens.ACCENT_BRIGHT else HudTokens.BORDER_SUBTLE,
            1f,
        )
    }

    private fun buildQuickChip(label: String, isModifier: Boolean, onClick: () -> Unit): TextView =
        TextView(context).apply {
            text = label
            gravity = Gravity.CENTER
            textSize = 12f
            typeface = if (isModifier) HudTokens.SANS_BOLD else HudTokens.MONO_MEDIUM
            setTextColor(HudTokens.TEXT_PRIMARY)
            setPadding(
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 6f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 6f),
            )
            minWidth = HudTokens.dp(context, 38f)
            background = HudTokens.rounded(context, HudTokens.CONTROL_BG, 8f, HudTokens.BORDER_SUBTLE, 1f)
            isClickable = true
            HudTokens.applyPressScale(this, 0.93f)
            setOnClickListener {
                performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                onClick()
            }
        }

    private fun quickChipParams() = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.WRAP_CONTENT,
        HudTokens.dp(context, 30f),
    ).apply {
        rightMargin = HudTokens.dp(context, 6f)
    }

    /**
     * EditText that forwards Backspace presses even when the local buffer is
     * already empty, so users can delete text already on the remote desktop.
     */
    private class RemoteInputEditText(
        context: Context,
        private val onEmptyBackspace: () -> Unit,
    ) : EditText(context) {
        override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection? {
            val base = super.onCreateInputConnection(outAttrs) ?: return null
            return object : InputConnectionWrapper(base, true) {
                override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean {
                    if (beforeLength > 0 && (text == null || text.isEmpty())) {
                        onEmptyBackspace()
                        return true
                    }
                    return super.deleteSurroundingText(beforeLength, afterLength)
                }

                override fun sendKeyEvent(event: KeyEvent): Boolean {
                    if (event.keyCode == KeyEvent.KEYCODE_DEL &&
                        event.action == KeyEvent.ACTION_DOWN &&
                        (text == null || text.isEmpty())
                    ) {
                        onEmptyBackspace()
                        return true
                    }
                    return super.sendKeyEvent(event)
                }
            }
        }
    }
}
