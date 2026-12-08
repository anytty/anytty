package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.text.InputType
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.KeyEvent
import android.view.View
import android.view.ViewTreeObserver
import android.view.Window
import android.view.inputmethod.EditorInfo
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
 * Native dual-mode keyboard dock for Android desktop sessions:
 *
 * 1. `system` mode: compose-and-send input bar paired with the Android system
 *    IME (supports Chinese/English/voice/clipboard cleanly without broken
 *    per-keystroke composing deltas).
 * 2. `shortcut` mode: compact, responsive multi-row shortcut keyboard (sticky
 *    modifiers, OS-aware one-tap combos, arrows, editing keys, F1-F12/symbols)
 *    with a clear view of the remote desktop above it.
 */
internal class DesktopHudKeyboardView(
    context: Context,
    initialMode: String,
    private val remoteOs: String,
    private val onSendText: (text: String, sendEnter: Boolean) -> Unit,
    private val onEnter: () -> Unit,
    private val onKeyTap: (hid: Int, modifiers: List<Int>) -> Unit,
    private val onSwitchToSystemIme: (() -> Unit)? = null,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private var mode: String = if (initialMode == MODE_SHORTCUT) MODE_SHORTCUT else MODE_SYSTEM
    private var shortcutPage = 0 // 0: main shortcuts, 1: F1-F12 & symbols
    private val isMacOs: Boolean = remoteOs.equals("macos", ignoreCase = true)

    private val dockContainer: LinearLayout
    private val bodyContainer: LinearLayout
    private var edit: EditText? = null
    private var hostWindow: Window? = null
    private var closed = false
    private var lastBottomOffset = -1
    private val activeModifiers = LinkedHashSet<Int>()
    private val modifierChips = LinkedHashMap<Int, TextView>()
    private var modifierStatusBadge: TextView? = null

    private val globalLayoutListener = ViewTreeObserver.OnGlobalLayoutListener {
        syncInsetsFromRoot()
    }

    init {
        isClickable = true
        isFocusable = false
        setOnClickListener { close() }

        dockContainer = LinearLayout(context).apply {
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
                HudTokens.dp(context, 12f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 12f),
                HudTokens.dp(context, 12f),
            )
            isClickable = true
        }

        bodyContainer = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
        }
        dockContainer.addView(
            bodyContainer,
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ),
        )

        addView(
            dockContainer,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM).apply {
                val margin = HudTokens.dp(context, 10f)
                leftMargin = margin
                rightMargin = margin
                bottomMargin = margin
            },
        )

        rebuildModeContent()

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
        post {
            syncInsetsFromRoot()
            if (!closed && mode == MODE_SYSTEM) {
                showSoftKeyboard()
            }
        }
    }

    override fun onDetachedFromWindow() {
        viewTreeObserver.removeOnGlobalLayoutListener(globalLayoutListener)
        super.onDetachedFromWindow()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        post { syncInsetsFromRoot() }
    }

    fun attachWindow(window: Window?) {
        hostWindow = window
    }

    fun open() {
        HudTokens.animatePanelEnter(dockContainer, fromBottom = true)
        if (mode == MODE_SYSTEM) {
            post { showSoftKeyboard() }
            postDelayed({
                if (!closed && mode == MODE_SYSTEM && !isImeVisible()) {
                    showSoftKeyboard()
                }
            }, 140)
            postDelayed({
                if (!closed && mode == MODE_SYSTEM && !isImeVisible()) {
                    showSoftKeyboard()
                }
            }, 340)
        }
    }

    fun hideIme() {
        val target = edit
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        val token = target?.windowToken ?: windowToken
        if (token != null) {
            imm.hideSoftInputFromWindow(token, 0)
        }
        target?.clearFocus()
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, target ?: this).hide(WindowInsetsCompat.Type.ime())
        }
    }

    fun close() {
        if (closed) return
        closed = true
        hideIme()
        onClosed()
    }

    private fun switchMode(nextMode: String) {
        if (closed || nextMode == mode) return
        mode = nextMode
        if (mode == MODE_SHORTCUT) {
            hideIme()
        }
        rebuildModeContent()
        lastBottomOffset = -1
        syncInsetsFromRoot()
        if (mode == MODE_SYSTEM) {
            post { showSoftKeyboard() }
            postDelayed({
                if (!closed && mode == MODE_SYSTEM && !isImeVisible()) {
                    showSoftKeyboard()
                }
            }, 160)
        }
    }

    private fun rebuildModeContent() {
        bodyContainer.removeAllViews()
        modifierChips.clear()
        modifierStatusBadge = null
        edit = null

        // Keep shortcut mode unobtrusive so users see the remote screen clearly.
        setBackgroundColor(if (mode == MODE_SYSTEM) HudTokens.SCRIM_LIGHT else Color.TRANSPARENT)

        if (mode == MODE_SYSTEM) {
            buildSystemKeyboardContent()
        } else {
            buildShortcutKeyboardContent()
        }
    }

    private fun buildSystemKeyboardContent() {
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        header.addView(
            TextView(context).apply {
                text = "系统键盘"
                setTextColor(HudTokens.TEXT_PRIMARY)
                textSize = 13.5f
                typeface = HudTokens.SANS_BOLD
            },
        )
        header.addView(
            TextView(context).apply {
                text = "输入后点发送，不逐字直发"
                setTextColor(HudTokens.TEXT_MUTED)
                textSize = 11f
                typeface = HudTokens.SANS_REGULAR
                setPadding(HudTokens.dp(context, 8f), 0, 0, 0)
            },
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
        )
        header.addView(
            buildModeSwitchPill("快捷键键盘") {
                switchMode(MODE_SHORTCUT)
            },
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                HudTokens.dp(context, 28f),
            ).apply {
                rightMargin = HudTokens.dp(context, 8f)
            },
        )
        header.addView(
            HudIconButton(
                context = context,
                icon = "close",
                tint = HudTokens.TEXT_SECONDARY,
                bgColor = HudTokens.CONTROL_BG,
                borderColor = HudTokens.BORDER_SUBTLE,
                sizeDp = 30f,
            ) { close() },
        )
        bodyContainer.addView(header)

        val inputField = EditText(context).apply {
            hint = "点击这里调用系统输入法，输入后点发送…"
            setHintTextColor(HudTokens.TEXT_MUTED)
            setTextColor(HudTokens.TEXT_PRIMARY)
            textSize = 15f
            typeface = HudTokens.SANS_REGULAR
            isSingleLine = true
            isFocusable = true
            isFocusableInTouchMode = true
            isClickable = true
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            imeOptions = EditorInfo.IME_ACTION_SEND or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
            setPadding(
                HudTokens.dp(context, 13f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 13f),
                HudTokens.dp(context, 10f),
            )
            background = HudTokens.rounded(
                context,
                HudTokens.CONTROL_BG,
                12f,
                HudTokens.BORDER_ACCENT,
                1.2f,
            )
            setOnClickListener { showSoftKeyboard() }
            setOnEditorActionListener { _, actionId, event ->
                val isSend = actionId == EditorInfo.IME_ACTION_SEND ||
                    actionId == EditorInfo.IME_ACTION_DONE ||
                    actionId == EditorInfo.IME_ACTION_GO ||
                    (event != null && event.keyCode == KeyEvent.KEYCODE_ENTER && event.action == KeyEvent.ACTION_DOWN)
                if (isSend) {
                    commitSystemText(sendEnter = true)
                    true
                } else {
                    false
                }
            }
        }
        edit = inputField

        val bkspBtn = buildQuickKey("⌫", minWidthDp = 42f, heightDp = 42f) {
            onKeyTap(0x2a, emptyList())
        }
        val sendBtn = HudComponents.button(
            context = context,
            label = "发送",
            variant = HudComponents.ButtonVariant.PRIMARY,
            heightDp = 42f,
        ) { commitSystemText(sendEnter = false) }
        val sendEnterBtn = HudComponents.button(
            context = context,
            label = "发送↵",
            variant = HudComponents.ButtonVariant.SECONDARY,
            heightDp = 42f,
        ) { commitSystemText(sendEnter = true) }

        val inputRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                inputField,
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 42f), 1f).apply {
                    rightMargin = HudTokens.dp(context, 6f)
                },
            )
            addView(
                bkspBtn,
                LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                    HudTokens.dp(context, 42f),
                ).apply {
                    rightMargin = HudTokens.dp(context, 6f)
                },
            )
            addView(
                sendBtn,
                LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                    HudTokens.dp(context, 42f),
                ).apply {
                    rightMargin = HudTokens.dp(context, 6f)
                },
            )
            addView(
                sendEnterBtn,
                LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                    HudTokens.dp(context, 42f),
                ),
            )
        }
        bodyContainer.addView(
            inputRow,
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = HudTokens.dp(context, 8f)
            },
        )
    }

    private fun buildShortcutKeyboardContent() {
        val primaryMod = if (isMacOs) DesktopHidKeys.MOD_META else DesktopHidKeys.MOD_CTRL
        val primaryPrefix = if (isMacOs) "⌘" else "^"
        val metaLabel = if (isMacOs) "⌘ Cmd" else "⊞ Win"

        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        header.addView(
            TextView(context).apply {
                text = "快捷键键盘"
                setTextColor(HudTokens.TEXT_PRIMARY)
                textSize = 13.5f
                typeface = HudTokens.SANS_BOLD
            },
        )
        val statusBadge = TextView(context).apply {
            setTextColor(HudTokens.ACCENT_BRIGHT)
            textSize = 11f
            typeface = HudTokens.MONO_MEDIUM
            setPadding(HudTokens.dp(context, 8f), 0, 0, 0)
        }
        modifierStatusBadge = statusBadge
        header.addView(
            statusBadge,
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
        )
        header.addView(
            buildModeSwitchPill(if (shortcutPage == 0) "F1–F12 / 符号" else "常用快捷键") {
                shortcutPage = if (shortcutPage == 0) 1 else 0
                rebuildModeContent()
            },
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                HudTokens.dp(context, 28f),
            ).apply {
                rightMargin = HudTokens.dp(context, 6f)
            },
        )
        header.addView(
            buildModeSwitchPill("系统键盘") {
                val switcher = onSwitchToSystemIme
                if (switcher != null) {
                    switcher()
                } else {
                    switchMode(MODE_SYSTEM)
                }
            },
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                HudTokens.dp(context, 28f),
            ).apply {
                rightMargin = HudTokens.dp(context, 8f)
            },
        )
        header.addView(
            HudIconButton(
                context = context,
                icon = "close",
                tint = HudTokens.TEXT_SECONDARY,
                bgColor = HudTokens.CONTROL_BG,
                borderColor = HudTokens.BORDER_SUBTLE,
                sizeDp = 30f,
            ) { close() },
        )
        bodyContainer.addView(header)

        // Row 1: Sticky modifiers + OS-aware one-tap combos
        val row1 = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val modifiers = listOf(
            DesktopHidKeys.MOD_CTRL to "Ctrl",
            DesktopHidKeys.MOD_ALT to "Alt",
            DesktopHidKeys.MOD_SHIFT to "Shift",
            DesktopHidKeys.MOD_META to metaLabel,
        )
        for ((hid, label) in modifiers) {
            val chip = buildQuickKey(label, isModifier = true, minWidthDp = 50f, heightDp = 38f) {
                toggleModifier(hid)
            }
            modifierChips[hid] = chip
            updateModifierChip(hid)
            row1.addView(chip, keyParams())
        }
        row1.addView(
            View(context).apply { setBackgroundColor(HudTokens.BORDER) },
            LinearLayout.LayoutParams(HudTokens.dp(context, 1f), HudTokens.dp(context, 22f)).apply {
                leftMargin = HudTokens.dp(context, 2f)
                rightMargin = HudTokens.dp(context, 8f)
            },
        )
        val combos = listOf(
            Triple("复制 ${primaryPrefix}C", 0x06, listOf(primaryMod)),
            Triple("粘贴 ${primaryPrefix}V", 0x19, listOf(primaryMod)),
            Triple("撤销 ${primaryPrefix}Z", 0x1d, listOf(primaryMod)),
            Triple("全选 ${primaryPrefix}A", 0x04, listOf(primaryMod)),
            Triple(
                if (isMacOs) "切窗 ⌘⇥" else "切窗 Alt⇥",
                0x2b,
                listOf(if (isMacOs) DesktopHidKeys.MOD_META else DesktopHidKeys.MOD_ALT),
            ),
            Triple("关闭 ${primaryPrefix}W", 0x1a, listOf(primaryMod)),
        )
        for ((label, hid, mods) in combos) {
            row1.addView(
                buildQuickKey(label, minWidthDp = 64f, heightDp = 38f, accentTint = true) {
                    onKeyTap(hid, mods)
                    clearModifiers()
                },
                keyParams(),
            )
        }
        bodyContainer.addView(wrapHorizontalRow(row1), rowMarginParams())

        if (shortcutPage == 0) {
            // Row 2: Core editing & control keys
            val row2 = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
            val row2Keys = listOf(
                Triple("Esc", 0x29, 54f),
                Triple("Tab", 0x2b, 54f),
                Triple("空格 Space", 0x2c, 108f),
                Triple("退格 ⌫", 0x2a, 74f),
                Triple("Del", 0x4c, 52f),
                Triple("Enter ↵", 0x28, 86f),
            )
            for ((label, hid, minW) in row2Keys) {
                row2.addView(
                    buildQuickKey(label, minWidthDp = minW, heightDp = 40f, primary = hid == 0x28) {
                        tapWithActiveModifiers(hid)
                    },
                    keyParams(),
                )
            }
            bodyContainer.addView(wrapHorizontalRow(row2), rowMarginParams())

            // Row 3: Arrows + Page navigation
            val row3 = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
            val row3Keys = listOf(
                Triple("←", 0x50, 54f),
                Triple("↑", 0x52, 54f),
                Triple("↓", 0x51, 54f),
                Triple("→", 0x4f, 54f),
                Triple("Home", 0x4a, 60f),
                Triple("End", 0x4d, 56f),
                Triple("PgUp", 0x4b, 58f),
                Triple("PgDn", 0x4e, 58f),
            )
            for ((label, hid, minW) in row3Keys) {
                row3.addView(
                    buildQuickKey(label, minWidthDp = minW, heightDp = 40f) {
                        tapWithActiveModifiers(hid)
                    },
                    keyParams(),
                )
            }
            bodyContainer.addView(wrapHorizontalRow(row3), rowMarginParams())
        } else {
            // Page 1 Row 2: F1-F12
            val fnRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
            for (i in 0 until 12) {
                val hid = 0x3a + i
                fnRow.addView(
                    buildQuickKey("F${i + 1}", minWidthDp = 46f, heightDp = 38f) {
                        tapWithActiveModifiers(hid)
                    },
                    keyParams(),
                )
            }
            bodyContainer.addView(wrapHorizontalRow(fnRow), rowMarginParams())

            // Page 1 Row 3: Common coding symbols
            val symRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
            val symbols = listOf(
                "`" to 0x35,
                "-" to 0x2d,
                "=" to 0x2e,
                "[" to 0x2f,
                "]" to 0x30,
                "\\" to 0x31,
                ";" to 0x33,
                "'" to 0x34,
                "," to 0x36,
                "." to 0x37,
                "/" to 0x38,
            )
            for ((label, hid) in symbols) {
                symRow.addView(
                    buildQuickKey(label, minWidthDp = 44f, heightDp = 38f) {
                        tapWithActiveModifiers(hid)
                    },
                    keyParams(),
                )
            }
            bodyContainer.addView(wrapHorizontalRow(symRow), rowMarginParams())
        }

        refreshModifierStatus()
    }

    private fun wrapHorizontalRow(row: LinearLayout): HorizontalScrollView =
        HorizontalScrollView(context).apply {
            isHorizontalScrollBarEnabled = false
            overScrollMode = OVER_SCROLL_NEVER
            addView(row)
        }

    private fun rowMarginParams() = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.MATCH_PARENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    ).apply {
        topMargin = HudTokens.dp(context, 7f)
    }

    private fun keyParams() = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.WRAP_CONTENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    ).apply {
        rightMargin = HudTokens.dp(context, 6f)
    }

    private fun tapWithActiveModifiers(hid: Int) {
        val mods = activeModifiers.toList()
        onKeyTap(hid, mods)
        clearModifiers()
    }

    private fun commitSystemText(sendEnter: Boolean) {
        if (closed) return
        val field = edit
        val text = field?.text?.toString().orEmpty()
        if (text.isNotEmpty()) {
            onSendText(text, sendEnter)
            field?.setText("")
        } else if (sendEnter) {
            onEnter()
        }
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
        val leftInset = max(
            cutout?.safeInsetLeft ?: 0,
            insets.getInsets(WindowInsetsCompat.Type.systemBars()).left,
        )
        val rightInset = max(
            cutout?.safeInsetRight ?: 0,
            insets.getInsets(WindowInsetsCompat.Type.systemBars()).right,
        )
        val bottomOffset = if (mode == MODE_SYSTEM) max(ime, nav) else nav
        val margin = HudTokens.dp(context, 10f)
        val lp = dockContainer.layoutParams as LayoutParams
        val maxW = if (width > 0) {
            min(width - leftInset - rightInset - margin * 2, HudTokens.dp(context, 780f))
        } else {
            LayoutParams.MATCH_PARENT
        }
        val targetW = if (width > 0) max(HudTokens.dp(context, 300f), maxW) else LayoutParams.MATCH_PARENT
        if (lastBottomOffset == bottomOffset &&
            lp.width == targetW &&
            lp.leftMargin == leftInset + margin &&
            lp.rightMargin == rightInset + margin
        ) {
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

    private fun isImeVisible(): Boolean {
        val insets = ViewCompat.getRootWindowInsets(this)
            ?: hostWindow?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
            ?: return false
        return insets.isVisible(WindowInsetsCompat.Type.ime())
    }

    @Suppress("DEPRECATION")
    private fun showSoftKeyboard() {
        if (closed || mode != MODE_SYSTEM) return
        val target = edit ?: return
        target.isFocusable = true
        target.isFocusableInTouchMode = true
        target.requestFocusFromTouch()
        target.requestFocus()
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.restartInput(target)
        imm.showSoftInput(target, InputMethodManager.SHOW_FORCED)
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, target).show(WindowInsetsCompat.Type.ime())
        }
    }

    private fun toggleModifier(hid: Int) {
        if (!activeModifiers.add(hid)) {
            activeModifiers.remove(hid)
        }
        updateModifierChip(hid)
        refreshModifierStatus()
    }

    private fun clearModifiers() {
        if (activeModifiers.isEmpty()) return
        val keys = activeModifiers.toList()
        activeModifiers.clear()
        for (hid in keys) updateModifierChip(hid)
        refreshModifierStatus()
    }

    private fun refreshModifierStatus() {
        val badge = modifierStatusBadge ?: return
        if (activeModifiers.isEmpty()) {
            badge.text = ""
            return
        }
        val labels = activeModifiers.map { hid ->
            when (hid) {
                DesktopHidKeys.MOD_CTRL -> "Ctrl"
                DesktopHidKeys.MOD_ALT -> "Alt"
                DesktopHidKeys.MOD_SHIFT -> "Shift"
                DesktopHidKeys.MOD_META -> if (isMacOs) "⌘" else "Win"
                else -> DesktopHidKeys.hidKeyName(hid)
            }
        }
        badge.text = "已锁: ${labels.joinToString("+")}"
    }

    private fun updateModifierChip(hid: Int) {
        val chip = modifierChips[hid] ?: return
        val active = hid in activeModifiers
        chip.setTextColor(if (active) HudTokens.ACCENT_ON else HudTokens.TEXT_PRIMARY)
        chip.background = HudTokens.rounded(
            context,
            if (active) HudTokens.ACCENT else HudTokens.CONTROL_BG,
            9f,
            if (active) HudTokens.ACCENT_BRIGHT else HudTokens.BORDER_SUBTLE,
            1f,
        )
    }

    private fun buildModeSwitchPill(label: String, onClick: () -> Unit): TextView =
        TextView(context).apply {
            text = label
            gravity = Gravity.CENTER
            textSize = 11.5f
            typeface = HudTokens.SANS_MEDIUM
            setTextColor(HudTokens.ACCENT_BRIGHT)
            setPadding(HudTokens.dp(context, 10f), 0, HudTokens.dp(context, 10f), 0)
            background = HudTokens.rounded(
                context,
                HudTokens.ACCENT_SUBTLE,
                8f,
                HudTokens.BORDER_ACCENT,
                1f,
            )
            isClickable = true
            HudTokens.applyPressScale(this, 0.94f)
            setOnClickListener {
                performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                onClick()
            }
        }

    private fun buildQuickKey(
        label: String,
        isModifier: Boolean = false,
        minWidthDp: Float = 44f,
        heightDp: Float = 38f,
        primary: Boolean = false,
        accentTint: Boolean = false,
        onClick: () -> Unit,
    ): TextView = TextView(context).apply {
        text = label
        gravity = Gravity.CENTER
        textSize = 12.5f
        typeface = if (isModifier || primary) HudTokens.SANS_BOLD else HudTokens.MONO_MEDIUM
        setTextColor(
            when {
                primary -> HudTokens.ACCENT_ON
                accentTint -> HudTokens.ACCENT_BRIGHT
                else -> HudTokens.TEXT_PRIMARY
            },
        )
        setPadding(
            HudTokens.dp(context, 11f),
            0,
            HudTokens.dp(context, 11f),
            0,
        )
        minWidth = HudTokens.dp(context, minWidthDp)
        minimumHeight = HudTokens.dp(context, heightDp)
        height = HudTokens.dp(context, heightDp)
        background = HudTokens.rounded(
            context,
            when {
                primary -> HudTokens.ACCENT
                accentTint -> HudTokens.ACCENT_SUBTLE
                else -> HudTokens.CONTROL_BG
            },
            9f,
            when {
                primary -> HudTokens.ACCENT_BRIGHT
                accentTint -> HudTokens.BORDER_ACCENT
                else -> HudTokens.BORDER_SUBTLE
            },
            1f,
        )
        isClickable = true
        HudTokens.applyPressScale(this, 0.93f)
        setOnClickListener {
            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            onClick()
        }
    }

    companion object {
        const val MODE_SYSTEM = "system"
        const val MODE_SHORTCUT = "shortcut"
    }
}
