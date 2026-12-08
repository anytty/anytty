package com.anytty.app

import android.content.Context
import android.text.InputFilter
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Full-featured native control inspector & key/mouse/text/macro binder for
 * buttons, joysticks, D-pads, and look sticks.
 *
 * Mounted inside the in-Activity modal host so label, text-action, and
 * manual-key fields work seamlessly with the Android soft keyboard.
 */
internal class DesktopHudInspectorView(
    context: Context,
    private val controlJson: JSONObject,
    private val isStick: Boolean,
    private val onSaveButton: (id: String, label: String, action: Map<String, Any>) -> Unit,
    private val onSaveStick: (
        id: String,
        label: String,
        bindings: Map<String, Map<String, Any>>,
        deadZone: Double,
        hysteresis: Double,
        sensitivity: Double,
        invertX: Boolean,
        invertY: Boolean,
    ) -> Unit,
    private val onDelete: (id: String) -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private val controlId = controlJson.optString("id")
    private val stickKind = controlJson.optString("kind", "joystick")
    private val isLook = isStick && stickKind == "lookStick"
    private val isDpad = isStick && stickKind == "dpad"

    // Editable state
    private var labelValue: String = controlJson.optString("label", "")
    private var buttonAction: MutableMap<String, Any> =
        DesktopHidKeys.actionJsonToMap(controlJson.optJSONObject("action")).toMutableMap()

    private val stickBindings: MutableMap<String, MutableMap<String, Any>> = linkedMapOf(
        "up" to DesktopHidKeys.actionJsonToMap(controlJson.optJSONObject("bindings")?.optJSONObject("up")).toMutableMap(),
        "down" to DesktopHidKeys.actionJsonToMap(controlJson.optJSONObject("bindings")?.optJSONObject("down")).toMutableMap(),
        "left" to DesktopHidKeys.actionJsonToMap(controlJson.optJSONObject("bindings")?.optJSONObject("left")).toMutableMap(),
        "right" to DesktopHidKeys.actionJsonToMap(controlJson.optJSONObject("bindings")?.optJSONObject("right")).toMutableMap(),
    )
    private var selectedDirection = "up"
    private var deadZone = controlJson.optDouble("deadZone", 0.28).toFloat()
    private var hysteresis = controlJson.optDouble("hysteresis", 0.08).toFloat()
    private var sensitivity = controlJson.optDouble("sensitivity", 1.0).toFloat()
    private var invertX = controlJson.optBoolean("invertX", false)
    private var invertY = controlJson.optBoolean("invertY", false)

    private var capturingKey = false
    private var closed = false
    private var imeBottom = 0

    private val panel: LinearLayout
    private val bodyHost: LinearLayout
    private var labelInput: EditText? = null
    private var textActionInput: EditText? = null

    init {
        setBackgroundColor(HudTokens.SCRIM)
        isClickable = true
        isFocusable = true
        isFocusableInTouchMode = true
        setOnClickListener { closeWithoutSaving() }

        panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = HudTokens.rounded(
                context,
                HudTokens.PANEL_BG,
                20f,
                HudTokens.BORDER,
                1f,
            )
            elevation = HudTokens.dpf(context, 22f)
            isClickable = true
        }

        // Header
        val kindTitle = when {
            !isStick -> "按键配置"
            isLook -> "视角摇杆配置"
            isDpad -> "十字键配置"
            else -> "键盘摇杆配置"
        }
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(
                HudTokens.dp(context, 18f),
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 10f),
            )
            addView(
                TextView(context).apply {
                    text = kindTitle
                    setTextColor(HudTokens.TEXT_PRIMARY)
                    textSize = 18.5f
                    typeface = HudTokens.SANS_BOLD
                },
                LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
            )
            addView(HudIconButton(context, "close", sizeDp = 34f) { closeWithoutSaving() })
        }
        panel.addView(header)

        // Scrollable body
        bodyHost = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(
                HudTokens.dp(context, 16f),
                HudTokens.dp(context, 4f),
                HudTokens.dp(context, 16f),
                HudTokens.dp(context, 16f),
            )
        }
        val scroll = ScrollView(context).apply {
            isVerticalScrollBarEnabled = false
            overScrollMode = OVER_SCROLL_NEVER
            addView(
                bodyHost,
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        panel.addView(scroll, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))

        // Footer bar: Delete + Save
        val footer = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(
                HudTokens.dp(context, 16f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 16f),
                HudTokens.dp(context, 14f),
            )
            addView(
                HudComponents.button(
                    context = context,
                    label = "删除控件",
                    variant = HudComponents.ButtonVariant.DANGER,
                    heightDp = 44f,
                ) {
                    if (closed) return@button
                    closed = true
                    hideIme()
                    onDelete(controlId)
                    onClosed()
                },
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 44f), 0.9f).apply {
                    rightMargin = HudTokens.dp(context, 10f)
                },
            )
            addView(
                HudComponents.button(
                    context = context,
                    label = "保存配置",
                    variant = HudComponents.ButtonVariant.PRIMARY,
                    heightDp = 44f,
                ) { commitAndClose() },
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 44f), 1.4f),
            )
        }
        panel.addView(
            View(context).apply { setBackgroundColor(HudTokens.BORDER_SUBTLE) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, max(1, HudTokens.dp(context, 1f))),
        )
        panel.addView(footer)

        addView(panel, panelLayoutParams())

        HudTokens.bindImeBottom(this) { nextIme ->
            imeBottom = nextIme
            updatePanelGeometry()
        }

        rebuildBody()
    }

    fun animateIn() {
        HudTokens.animatePanelEnter(panel)
    }

    fun cancelCaptureIfActive(): Boolean {
        if (!capturingKey) return false
        capturingKey = false
        rebuildBody()
        return true
    }

    fun dismissFromSystem() {
        closeWithoutSaving()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        post { updatePanelGeometry() }
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (capturingKey && event.action == KeyEvent.ACTION_DOWN) {
            if (event.keyCode == KeyEvent.KEYCODE_BACK) {
                capturingKey = false
                rebuildBody()
                return true
            }
            if (DesktopHidKeys.isModifierKeyCode(event.keyCode)) {
                return true
            }
            val hid = DesktopHidKeys.androidKeyCodeToHid(event.keyCode)
            if (hid != 0) {
                val mods = buildList {
                    if (event.isCtrlPressed) add(DesktopHidKeys.MOD_CTRL)
                    if (event.isShiftPressed) add(DesktopHidKeys.MOD_SHIFT)
                    if (event.isAltPressed) add(DesktopHidKeys.MOD_ALT)
                    if (event.isMetaPressed) add(DesktopHidKeys.MOD_META)
                }
                capturingKey = false
                setActiveAction(DesktopHidKeys.keyActionMap(hid, mods))
                performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                rebuildBody()
                return true
            }
        }
        return super.dispatchKeyEvent(event)
    }

    private fun panelLayoutParams(): LayoutParams {
        val m = HudTokens.dp(context, 14f)
        val availW = if (width > 0) width - m * 2 else HudTokens.dp(context, 520f)
        val availH = if (height > 0) max(HudTokens.dp(context, 240f), height - imeBottom - m * 2) else HudTokens.dp(context, 500f)
        val w = min(availW, HudTokens.dp(context, 540f)).coerceAtLeast(HudTokens.dp(context, 310f))
        val h = min(availH, HudTokens.dp(context, 540f))
        return LayoutParams(w, h, Gravity.CENTER).apply {
            bottomMargin = imeBottom
        }
    }

    private fun updatePanelGeometry() {
        if (width <= 0 || height <= 0) return
        panel.layoutParams = panelLayoutParams()
    }

    private fun activeAction(): MutableMap<String, Any> =
        if (!isStick) buttonAction else stickBindings[selectedDirection]!!

    private fun setActiveAction(next: Map<String, Any>) {
        if (!isStick) {
            buttonAction = next.toMutableMap()
        } else {
            stickBindings[selectedDirection] = next.toMutableMap()
        }
    }

    private fun syncPendingInputs() {
        labelInput?.text?.toString()?.trim()?.let {
            if (it.isNotEmpty()) labelValue = it
        }
        val act = activeAction()
        if (act["kind"] == "text") {
            textActionInput?.text?.toString()?.let {
                act["text"] = it
            }
        }
    }

    private fun cardMargin() = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.MATCH_PARENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    ).apply {
        bottomMargin = HudTokens.dp(context, 10f)
    }

    private fun rebuildBody() {
        syncPendingInputs()
        bodyHost.removeAllViews()
        textActionInput = null

        // Label card
        val edit = HudComponents.editText(context, "输入显示标签…", initial = labelValue).apply {
            filters = arrayOf<InputFilter>(InputFilter.LengthFilter(16))
            imeOptions = EditorInfo.IME_ACTION_DONE or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
        }
        labelInput = edit
        bodyHost.addView(
            HudComponents.sectionCard(context, "显示名称") {
                addView(edit, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, HudTokens.dp(context, 42f)))
            },
            cardMargin(),
        )

        if (!isStick) {
            buildActionBinder(allowTextAndMacro = true)
        } else {
            if (!isLook) {
                buildDirectionSelector()
                buildActionBinder(allowTextAndMacro = false)
            }
            if (!isDpad) {
                buildStickTuning()
            }
        }
    }

    private fun buildDirectionSelector() {
        val dirs = listOf(
            "up" to "上 ↑",
            "down" to "下 ↓",
            "left" to "左 ←",
            "right" to "右 →",
        )
        bodyHost.addView(
            HudComponents.sectionCard(context, "方向绑定", "点击选择一个方向进行绑定") {
                val grid = LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                }
                for ((dir, label) in dirs) {
                    val selected = dir == selectedDirection
                    val summary = formatActionMap(stickBindings[dir]!!)
                    val cell = LinearLayout(context).apply {
                        orientation = LinearLayout.VERTICAL
                        gravity = Gravity.CENTER
                        setPadding(
                            HudTokens.dp(context, 6f),
                            HudTokens.dp(context, 8f),
                            HudTokens.dp(context, 6f),
                            HudTokens.dp(context, 8f),
                        )
                        background = HudTokens.rounded(
                            context,
                            if (selected) HudTokens.ACCENT_SUBTLE else HudTokens.CONTROL_BG,
                            11f,
                            if (selected) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE,
                            1f,
                        )
                        isClickable = true
                        HudTokens.applyPressScale(this, 0.95f)
                        setOnClickListener {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                            selectedDirection = dir
                            capturingKey = false
                            rebuildBody()
                        }
                        addView(TextView(context).apply {
                            text = label
                            gravity = Gravity.CENTER
                            setTextColor(HudTokens.TEXT_MUTED)
                            textSize = 11f
                            typeface = HudTokens.SANS_MEDIUM
                        })
                        addView(TextView(context).apply {
                            text = summary
                            gravity = Gravity.CENTER
                            setTextColor(if (selected) HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_PRIMARY)
                            textSize = 13f
                            typeface = HudTokens.MONO_MEDIUM
                            maxLines = 1
                            setPadding(0, HudTokens.dp(context, 3f), 0, 0)
                        })
                    }
                    grid.addView(
                        cell,
                        LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                            if (dir != "right") rightMargin = HudTokens.dp(context, 6f)
                        },
                    )
                }
                addView(grid)
            },
            cardMargin(),
        )
    }

    private fun buildActionBinder(allowTextAndMacro: Boolean) {
        val action = activeAction()
        val kind = (action["kind"] as? String) ?: "key"
        val dirTitle = if (!isStick) "触发动作" else when (selectedDirection) {
            "up" -> "「上 ↑」触发动作"
            "down" -> "「下 ↓」触发动作"
            "left" -> "「左 ←」触发动作"
            else -> "「右 →」触发动作"
        }

        val tabs = if (allowTextAndMacro) {
            listOf("key" to "按键", "mouse" to "鼠标", "text" to "文本", "macro" to "宏")
        } else {
            listOf("key" to "按键", "mouse" to "鼠标")
        }

        val currentBadge = HudComponents.badge(context, formatActionMap(action), accent = true)
        bodyHost.addView(
            HudComponents.sectionCard(context, dirTitle, null, currentBadge) {
                addView(
                    HudComponents.segmentedBar(context, tabs, kind) { nextKind ->
                        capturingKey = false
                        when (nextKind) {
                            "mouse" -> setActiveAction(DesktopHidKeys.mouseActionMap("left"))
                            "text" -> setActiveAction(DesktopHidKeys.textActionMap(""))
                            "macro" -> setActiveAction(DesktopHidKeys.macroActionMap(listOf(0x04, 0x05), 40))
                            else -> setActiveAction(DesktopHidKeys.keyActionMap(0x2c))
                        }
                        rebuildBody()
                    },
                )

                val detailBox = LinearLayout(context).apply {
                    orientation = LinearLayout.VERTICAL
                    setPadding(0, HudTokens.dp(context, 12f), 0, 0)
                }
                when (kind) {
                    "mouse" -> buildMouseSection(detailBox, action)
                    "text" -> buildTextSection(detailBox, action)
                    "macro" -> buildMacroSection(detailBox, action)
                    else -> buildKeySection(detailBox, action)
                }
                addView(detailBox)
            },
            cardMargin(),
        )
    }

    private fun buildKeySection(box: LinearLayout, action: MutableMap<String, Any>) {
        val currentHid = (action["keyCode"] as? Number)?.toInt() ?: 0x2c
        @Suppress("UNCHECKED_CAST")
        val currentMods = ((action["modifiers"] as? List<*>)?.mapNotNull { (it as? Number)?.toInt() } ?: emptyList()).toMutableSet()

        // Physical key capture banner
        val captureBtn = HudComponents.button(
            context = context,
            label = if (capturingKey) "正在等待实体键盘按键…（按返回取消）" else "捕获实体键盘按键",
            variant = if (capturingKey) HudComponents.ButtonVariant.PRIMARY else HudComponents.ButtonVariant.SECONDARY,
            heightDp = 40f,
        ) {
            capturingKey = !capturingKey
            if (capturingKey) {
                hideIme()
                this@DesktopHudInspectorView.requestFocus()
            }
            rebuildBody()
        }
        box.addView(
            captureBtn,
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, HudTokens.dp(context, 40f)).apply {
                bottomMargin = HudTokens.dp(context, 10f)
            },
        )

        // Modifier chips
        box.addView(TextView(context).apply {
            text = "修饰键（可多选）"
            setTextColor(HudTokens.TEXT_MUTED)
            textSize = 11.5f
            setPadding(0, 0, 0, HudTokens.dp(context, 6f))
        })
        val modEntries = listOf(
            DesktopHidKeys.MOD_CTRL to "Ctrl",
            DesktopHidKeys.MOD_SHIFT to "Shift",
            DesktopHidKeys.MOD_ALT to "Alt",
            DesktopHidKeys.MOD_META to "Cmd/Win",
        )
        box.addView(
            HudComponents.chipWrap(
                context,
                modEntries.map { (modHid, modLabel) ->
                    HudComponents.chip(context, modLabel, selected = modHid in currentMods) {
                        if (!currentMods.add(modHid)) currentMods.remove(modHid)
                        setActiveAction(DesktopHidKeys.keyActionMap(currentHid, currentMods.toList()))
                        rebuildBody()
                    }
                },
                spacingDp = 6f,
            ),
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                bottomMargin = HudTokens.dp(context, 10f)
            },
        )

        // Quick-pick common keys grid
        box.addView(TextView(context).apply {
            text = "常用按键速选"
            setTextColor(HudTokens.TEXT_MUTED)
            textSize = 11.5f
            setPadding(0, 0, 0, HudTokens.dp(context, 6f))
        })
        box.addView(
            HudComponents.chipWrap(
                context,
                DesktopHidKeys.EDITOR_COMMON_KEYS.map { qk ->
                    HudComponents.chip(context, qk.label, selected = currentHid == qk.hid, mono = true) {
                        capturingKey = false
                        setActiveAction(DesktopHidKeys.keyActionMap(qk.hid, currentMods.toList()))
                        rebuildBody()
                    }
                },
                spacingDp = 6f,
            ),
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                bottomMargin = HudTokens.dp(context, 10f)
            },
        )

        // Manual key input (character / key name / 0x..)
        val manualField = HudComponents.editText(context, "自定义字符、键名(F5)或 0x 码…", mono = true).apply {
            imeOptions = EditorInfo.IME_ACTION_DONE or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
        }
        val applyManual = HudComponents.button(
            context = context,
            label = "绑定",
            variant = HudComponents.ButtonVariant.SECONDARY,
            heightDp = 40f,
        ) {
            val hid = DesktopHidKeys.parseManualHid(manualField.text?.toString().orEmpty())
            if (hid != null) {
                hideIme()
                setActiveAction(DesktopHidKeys.keyActionMap(hid, currentMods.toList()))
                rebuildBody()
            } else {
                manualField.hint = "无法识别，请输入单字符或 0x…"
                manualField.setText("")
            }
        }
        box.addView(
            LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                addView(
                    manualField,
                    LinearLayout.LayoutParams(0, HudTokens.dp(context, 40f), 1f).apply {
                        rightMargin = HudTokens.dp(context, 8f)
                    },
                )
                addView(applyManual)
            },
        )
    }

    private fun buildMouseSection(box: LinearLayout, action: MutableMap<String, Any>) {
        val currentBtn = (action["button"] as? String) ?: "left"
        box.addView(
            HudComponents.segmentedBar(
                context = context,
                options = listOf("left" to "鼠标左键", "middle" to "鼠标中键", "right" to "鼠标右键"),
                selectedValue = currentBtn,
            ) { chosen ->
                setActiveAction(DesktopHidKeys.mouseActionMap(chosen))
                rebuildBody()
            },
        )
    }

    private fun buildTextSection(box: LinearLayout, action: MutableMap<String, Any>) {
        val initial = (action["text"] as? String).orEmpty()
        val field = HudComponents.editText(context, "按下按钮时自动输入的文本…", initial = initial).apply {
            imeOptions = EditorInfo.IME_ACTION_DONE or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
        }
        textActionInput = field
        box.addView(field, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, HudTokens.dp(context, 42f)))
    }

    private fun buildMacroSection(box: LinearLayout, action: MutableMap<String, Any>) {
        val keys = ((action["keys"] as? List<*>)?.mapNotNull { (it as? Number)?.toInt() } ?: emptyList()).toMutableList()
        val delay = ((action["delayMs"] as? Number)?.toInt() ?: 40).coerceIn(0, 400)

        // Current sequence chips (tap chip to remove)
        val seqHeader = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                TextView(context).apply {
                    text = "按键序列（点击项移除）"
                    setTextColor(HudTokens.TEXT_MUTED)
                    textSize = 11.5f
                },
                LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
            )
            if (keys.isNotEmpty()) {
                addView(
                    HudComponents.button(context, "清空", HudComponents.ButtonVariant.GHOST, heightDp = 28f) {
                        setActiveAction(DesktopHidKeys.macroActionMap(emptyList(), delay))
                        rebuildBody()
                    },
                )
            }
        }
        box.addView(seqHeader)

        if (keys.isEmpty()) {
            box.addView(TextView(context).apply {
                text = "暂无步骤，请从下方点击添加按键"
                setTextColor(HudTokens.TEXT_MUTED)
                textSize = 12f
                setPadding(0, HudTokens.dp(context, 6f), 0, HudTokens.dp(context, 10f))
            })
        } else {
            box.addView(
                HudComponents.chipWrap(
                    context,
                    keys.mapIndexed { idx, hid ->
                        HudComponents.chip(context, "${idx + 1}. ${DesktopHidKeys.hidKeyName(hid)} ×", selected = true, mono = true) {
                            keys.removeAt(idx)
                            setActiveAction(DesktopHidKeys.macroActionMap(keys, delay))
                            rebuildBody()
                        }
                    },
                    spacingDp = 6f,
                ),
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = HudTokens.dp(context, 6f)
                    bottomMargin = HudTokens.dp(context, 10f)
                },
            )
        }

        // Quick-add keys
        box.addView(TextView(context).apply {
            text = "点击追加按键"
            setTextColor(HudTokens.TEXT_MUTED)
            textSize = 11.5f
            setPadding(0, 0, 0, HudTokens.dp(context, 6f))
        })
        box.addView(
            HudComponents.chipWrap(
                context,
                DesktopHidKeys.EDITOR_COMMON_KEYS.take(16).map { qk ->
                    HudComponents.chip(context, "+ ${qk.label}", selected = false, mono = true) {
                        if (keys.size < 16) {
                            keys += qk.hid
                            setActiveAction(DesktopHidKeys.macroActionMap(keys, delay))
                            rebuildBody()
                        }
                    }
                },
                spacingDp = 6f,
            ),
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                bottomMargin = HudTokens.dp(context, 10f)
            },
        )

        // Step interval slider
        val delayBadge = HudComponents.badge(context, "${delay} ms", accent = true)
        val delayHeader = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                TextView(context).apply {
                    text = "步骤间隔"
                    setTextColor(HudTokens.TEXT_SECONDARY)
                    textSize = 13f
                },
                LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
            )
            addView(delayBadge)
        }
        box.addView(delayHeader)
        box.addView(
            HudSlider(
                context = context,
                minValue = 10f,
                maxValue = 300f,
                initialValue = delay.toFloat(),
                step = 10f,
                onChanging = { v -> delayBadge.text = "${v.roundToInt()} ms" },
                onCommitted = { v ->
                    setActiveAction(DesktopHidKeys.macroActionMap(keys, v.roundToInt()))
                },
            ),
        )
    }

    private fun buildStickTuning() {
        val dzBadge = HudComponents.badge(context, String.format("%.2f", deadZone), accent = true)
        bodyHost.addView(
            HudComponents.sectionCard(context, "摇杆参数调校") {
                // Dead zone
                addView(sliderHeader("死区", dzBadge))
                addView(
                    HudSlider(
                        context = context,
                        minValue = 0.05f,
                        maxValue = 0.55f,
                        initialValue = deadZone,
                        step = 0.01f,
                        onChanging = { v -> dzBadge.text = String.format("%.2f", v) },
                        onCommitted = { v -> deadZone = v },
                    ),
                )

                if (!isLook) {
                    val hysBadge = HudComponents.badge(context, String.format("%.2f", hysteresis), accent = false)
                    addView(HudComponents.divider(context))
                    addView(sliderHeader("回差", hysBadge))
                    addView(
                        HudSlider(
                            context = context,
                            minValue = 0.00f,
                            maxValue = 0.30f,
                            initialValue = hysteresis,
                            step = 0.01f,
                            onChanging = { v -> hysBadge.text = String.format("%.2f", v) },
                            onCommitted = { v -> hysteresis = v },
                        ),
                    )
                } else {
                    val sensBadge = HudComponents.badge(context, String.format("%.2f×", sensitivity), accent = true)
                    addView(HudComponents.divider(context))
                    addView(sliderHeader("视角灵敏度", sensBadge))
                    addView(
                        HudSlider(
                            context = context,
                            minValue = 0.20f,
                            maxValue = 3.00f,
                            initialValue = sensitivity,
                            step = 0.05f,
                            onChanging = { v -> sensBadge.text = String.format("%.2f×", v) },
                            onCommitted = { v -> sensitivity = v },
                        ),
                    )
                    addView(HudComponents.divider(context))
                    addView(
                        HudComponents.toggleRow(context, "反转 X 轴", checked = invertX) { invertX = it },
                    )
                    addView(
                        HudComponents.toggleRow(context, "反转 Y 轴", checked = invertY) { invertY = it },
                    )
                }
            },
            cardMargin(),
        )
    }

    private fun sliderHeader(title: String, badge: TextView): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        setPadding(0, HudTokens.dp(context, 4f), 0, 0)
        addView(
            TextView(context).apply {
                text = title
                setTextColor(HudTokens.TEXT_SECONDARY)
                textSize = 13f
                typeface = HudTokens.SANS_MEDIUM
            },
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
        )
        addView(badge)
    }

    private fun formatActionMap(map: Map<String, Any>): String {
        val json = JSONObject()
        for ((k, v) in map) {
            if (v is List<*>) {
                val arr = org.json.JSONArray()
                for (item in v) arr.put(item)
                json.put(k, arr)
            } else {
                json.put(k, v)
            }
        }
        return DesktopHidKeys.actionSummary(json)
    }

    private fun commitAndClose() {
        if (closed) return
        syncPendingInputs()
        closed = true
        hideIme()
        val finalLabel = labelValue.ifBlank { controlJson.optString("label", "Key") }
        if (!isStick) {
            onSaveButton(controlId, finalLabel, buttonAction)
        } else {
            onSaveStick(
                controlId,
                finalLabel,
                stickBindings.mapValues { it.value.toMap() },
                deadZone.toDouble(),
                hysteresis.toDouble(),
                sensitivity.toDouble(),
                invertX,
                invertY,
            )
        }
        onClosed()
    }

    private fun closeWithoutSaving() {
        if (closed) return
        closed = true
        hideIme()
        onClosed()
    }

    private fun hideIme() {
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(windowToken, 0)
    }
}
