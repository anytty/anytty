package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.core.view.ViewCompat
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Compact, categorized native right-side settings drawer for Android desktop sessions.
 * Uses [HudTokens] and [HudComponents] — zero stock Android switches/radios/spinners.
 */
internal class DesktopHudSettingsView(
    context: Context,
    private val onChanged: (Map<String, Any?>) -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private var state = JSONObject()
    private var streamState = JSONObject()
    private var tab = "stream"
    private var closed = false
    private var displayPickerExpanded = false
    private var rightCutout = 0
    private var topCutout = 0
    private var bottomCutout = 0

    private val panel: LinearLayout
    private val tabHost: FrameLayout
    private val contentHost: LinearLayout
    private val footerHost: FrameLayout

    init {
        setBackgroundColor(HudTokens.SCRIM)
        isClickable = true
        setOnClickListener { close() }

        panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = HudTokens.rounded(
                context,
                HudTokens.PANEL_BG,
                16f,
                HudTokens.BORDER,
                1f,
            )
            elevation = HudTokens.dpf(context, 18f)
            isClickable = true
        }

        // Compact header
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(
                HudTokens.dp(context, 13f),
                HudTokens.dp(context, 9f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 6f),
            )
            addView(
                TextView(context).apply {
                    text = "桌面设置"
                    setTextColor(HudTokens.TEXT_PRIMARY)
                    textSize = 15.5f
                    typeface = HudTokens.SANS_BOLD
                },
                LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
            )
            addView(
                HudIconButton(
                    context = context,
                    icon = "close",
                    tint = HudTokens.TEXT_SECONDARY,
                    sizeDp = 28f,
                ) { close() },
            )
        }
        panel.addView(header)

        // Compact tab bar
        tabHost = FrameLayout(context).apply {
            setPadding(
                HudTokens.dp(context, 11f),
                0,
                HudTokens.dp(context, 11f),
                HudTokens.dp(context, 6f),
            )
        }
        panel.addView(tabHost)

        // Compact scrollable body
        contentHost = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(
                HudTokens.dp(context, 11f),
                HudTokens.dp(context, 2f),
                HudTokens.dp(context, 11f),
                HudTokens.dp(context, 10f),
            )
        }
        val scroll = ScrollView(context).apply {
            isFillViewport = true
            isVerticalScrollBarEnabled = false
            overScrollMode = OVER_SCROLL_NEVER
            addView(
                contentHost,
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        panel.addView(scroll, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))

        // Compact footer (Apply & Reconnect on stream tab)
        footerHost = FrameLayout(context)
        panel.addView(footerHost)

        addView(panel, panelLayoutParams())

        ViewCompat.setOnApplyWindowInsetsListener(this) { _, insets ->
            val cutout = insets.displayCutout
            rightCutout = cutout?.safeInsetRight ?: 0
            topCutout = cutout?.safeInsetTop ?: 0
            bottomCutout = cutout?.safeInsetBottom ?: 0
            updatePanelGeometry()
            insets
        }
    }

    fun update(json: String, initialTab: String) {
        state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        streamState = JSONObject(state.optJSONObject("stream")?.toString() ?: "{}")
        tab = initialTab
        displayPickerExpanded = false
        rebuildTabs()
        rebuildBody()
    }

    fun animateIn() {
        HudTokens.animatePanelEnter(panel, fromRight = true)
    }

    fun close() {
        if (closed) return
        closed = true
        onClosed()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        post { updatePanelGeometry() }
    }

    private fun panelLayoutParams(): LayoutParams {
        val m = HudTokens.dp(context, 8f)
        val w = if (width > 0) {
            val landscape = width > height
            if (landscape) {
                min((width * 0.43f).roundToInt(), HudTokens.dp(context, 410f))
                    .coerceAtLeast(HudTokens.dp(context, 290f))
            } else {
                min(width - m * 2, HudTokens.dp(context, 380f))
            }
        } else {
            HudTokens.dp(context, 360f)
        }
        return LayoutParams(w, LayoutParams.MATCH_PARENT, Gravity.END).apply {
            topMargin = max(m, topCutout + HudTokens.dp(context, 4f))
            bottomMargin = max(m, bottomCutout + HudTokens.dp(context, 4f))
            rightMargin = max(m, rightCutout + HudTokens.dp(context, 4f))
            leftMargin = m
        }
    }

    private fun updatePanelGeometry() {
        if (width <= 0 || height <= 0) return
        panel.layoutParams = panelLayoutParams()
    }

    private fun rebuildTabs() {
        tabHost.removeAllViews()
        tabHost.addView(
            HudComponents.segmentedBar(
                context = context,
                options = listOf(
                    "stream" to "串流",
                    "input" to "输入",
                    "display" to "显示与控件",
                ),
                selectedValue = tab,
                accentActive = true,
                heightDp = 30f,
            ) { next ->
                if (closed || next == tab) return@segmentedBar
                tab = next
                rebuildBody()
            },
        )
    }

    private fun rebuildBody() {
        contentHost.removeAllViews()
        footerHost.removeAllViews()
        when (tab) {
            "stream" -> {
                buildStream(contentHost)
                buildApplyFooter()
            }
            "input" -> buildInput(contentHost)
            "display" -> buildDisplay(contentHost)
        }
    }

    private fun cardMargin() = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.MATCH_PARENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    ).apply {
        bottomMargin = HudTokens.dp(context, 7f)
    }

    private fun subLabel(title: String, badge: TextView? = null): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        setPadding(0, HudTokens.dp(context, 2f), 0, HudTokens.dp(context, 4f))
        addView(
            TextView(context).apply {
                text = title
                setTextColor(HudTokens.TEXT_SECONDARY)
                textSize = 11.5f
                typeface = HudTokens.SANS_MEDIUM
            },
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
        )
        if (badge != null) addView(badge)
    }

    private fun buildStream(root: LinearLayout) {
        // 1. Display selector (only when displays available)
        val displays = state.optJSONArray("displays") ?: JSONArray()
        if (displays.length() > 0) {
            val entries = ArrayList<Pair<Int, String>>()
            entries += 0 to "自动（主显示器）"
            for (i in 0 until displays.length()) {
                val d = displays.optJSONObject(i) ?: continue
                entries += d.optInt("id") to d.optString("name", "显示器 ${d.optInt("id")}")
            }
            val currentId = streamState.optInt("displayId", 0)
            val currentLabel = entries.firstOrNull { it.first == currentId }?.second ?: entries.first().second
            root.addView(
                HudComponents.sectionCard(context, "采集显示器") {
                    val selector = LinearLayout(context).apply {
                        orientation = LinearLayout.HORIZONTAL
                        gravity = Gravity.CENTER_VERTICAL
                        setPadding(
                            HudTokens.dp(context, 10f),
                            HudTokens.dp(context, 6.5f),
                            HudTokens.dp(context, 8f),
                            HudTokens.dp(context, 6.5f),
                        )
                        background = HudTokens.rounded(
                            context,
                            HudTokens.CONTROL_BG,
                            9f,
                            if (displayPickerExpanded) HudTokens.BORDER_ACCENT else HudTokens.BORDER,
                            1f,
                        )
                        isClickable = true
                        setOnClickListener {
                            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                            displayPickerExpanded = !displayPickerExpanded
                            rebuildBody()
                        }
                        addView(
                            TextView(context).apply {
                                text = currentLabel
                                setTextColor(HudTokens.TEXT_PRIMARY)
                                textSize = 12.5f
                                typeface = HudTokens.SANS_MEDIUM
                            },
                            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
                        )
                        addView(
                            HudIconButton(
                                context = context,
                                icon = "chevronDown",
                                tint = HudTokens.TEXT_SECONDARY,
                                bgColor = Color.TRANSPARENT,
                                borderColor = Color.TRANSPARENT,
                                sizeDp = 20f,
                            ) {
                                displayPickerExpanded = !displayPickerExpanded
                                rebuildBody()
                            },
                        )
                    }
                    addView(selector)
                    if (displayPickerExpanded) {
                        val list = LinearLayout(context).apply {
                            orientation = LinearLayout.VERTICAL
                            setPadding(0, HudTokens.dp(context, 4f), 0, 0)
                        }
                        for ((id, label) in entries) {
                            val selected = id == currentId
                            val row = LinearLayout(context).apply {
                                orientation = LinearLayout.HORIZONTAL
                                gravity = Gravity.CENTER_VERTICAL
                                setPadding(
                                    HudTokens.dp(context, 10f),
                                    HudTokens.dp(context, 7f),
                                    HudTokens.dp(context, 10f),
                                    HudTokens.dp(context, 7f),
                                )
                                background = HudTokens.rounded(
                                    context,
                                    if (selected) HudTokens.ACCENT_SUBTLE else HudTokens.PANEL_BG_ELEVATED,
                                    8f,
                                    if (selected) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE,
                                    1f,
                                )
                                isClickable = true
                                setOnClickListener {
                                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                                    streamState.put("displayId", id)
                                    displayPickerExpanded = false
                                    rebuildBody()
                                }
                                addView(
                                    TextView(context).apply {
                                        text = label
                                        setTextColor(if (selected) HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_PRIMARY)
                                        textSize = 12f
                                        typeface = if (selected) HudTokens.SANS_BOLD else HudTokens.SANS_REGULAR
                                    },
                                    LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f),
                                )
                                if (selected) {
                                    addView(HudComponents.badge(context, "已选", accent = true))
                                }
                            }
                            list.addView(
                                row,
                                LinearLayout.LayoutParams(
                                    LinearLayout.LayoutParams.MATCH_PARENT,
                                    LinearLayout.LayoutParams.WRAP_CONTENT,
                                ).apply {
                                    topMargin = HudTokens.dp(context, 3f)
                                },
                            )
                        }
                        addView(list)
                    }
                },
                cardMargin(),
            )
        }

        // 2. Grouped Video Quality & Encoding card (Bitrate 2–100 Mbps, Codec, Resolution, FPS)
        val initialMbps = (streamState.optInt("bitrateKbps", 8000) / 1000).coerceIn(2, 100)
        val bitrateBadge = HudComponents.badge(context, "$initialMbps Mbps", accent = true)
        root.addView(
            HudComponents.sectionCard(context, "画质与编码", "修改后点击底部应用并重连", bitrateBadge) {
                addView(subLabel("码率上限（2–100 Mbps · 自适应）"))
                addView(
                    HudSlider(
                        context = context,
                        minValue = 2f,
                        maxValue = 100f,
                        initialValue = initialMbps.toFloat(),
                        step = 1f,
                        onChanging = { v -> bitrateBadge.text = "${v.roundToInt()} Mbps" },
                        onCommitted = { v -> streamState.put("bitrateKbps", v.roundToInt() * 1000) },
                    ),
                )
                // Quick bitrate presets for fast jumping across the 2–100 Mbps range
                addView(
                    HudComponents.chipWrap(
                        context,
                        listOf(8, 20, 40, 60, 100).map { preset ->
                            HudComponents.chip(context, "${preset}M", selected = initialMbps == preset, mono = true) {
                                streamState.put("bitrateKbps", preset * 1000)
                                rebuildBody()
                            }
                        },
                        spacingDp = 5f,
                    ),
                )

                addView(HudComponents.divider(context))
                val pyrowaveSupported = state.optBoolean("pyrowaveSupported", PyroWaveDecoder.isAvailable())
                var selectedCodec = streamState.optString("codecPreference", "auto")
                if (selectedCodec == "pyrowave" && !pyrowaveSupported) {
                    selectedCodec = "auto"
                    streamState.put("codecPreference", "auto")
                }
                val codecOptions = buildList {
                    add("auto" to "自动")
                    add("h265" to "H.265")
                    add("h264" to "H.264")
                    if (pyrowaveSupported) {
                        add("pyrowave" to "PyroWave")
                    }
                }
                addView(subLabel("编码器"))
                addView(
                    HudComponents.segmentedBar(
                        context = context,
                        options = codecOptions,
                        selectedValue = selectedCodec,
                    ) { value ->
                        streamState.put("codecPreference", value)
                        rebuildBody()
                    },
                )
                val codecHint = when {
                    selectedCodec == "pyrowave" ->
                        "适合局域网/高带宽环境；需双端支持硬件加速（macOS Metal / Windows Vulkan + 本机 Vulkan），不支持时自动回退 H.265/H.264"
                    pyrowaveSupported ->
                        "自动优先 H.265，其次 H.264；PyroWave 需手动选择，建议带宽充足且双端支持 Metal/Vulkan 硬件加速时使用"
                    else ->
                        "自动优先 H.265，其次 H.264（当前设备不支持 Vulkan 硬件加速，PyroWave 不可用）"
                }
                addView(
                    TextView(context).apply {
                        text = codecHint
                        setTextColor(
                            if (selectedCodec == "pyrowave") HudTokens.ACCENT_BRIGHT else HudTokens.TEXT_MUTED,
                        )
                        textSize = 11f
                        typeface = HudTokens.SANS_REGULAR
                        setPadding(0, HudTokens.dp(context, 4f), 0, HudTokens.dp(context, 4f))
                    },
                )
                addView(
                    HudComponents.toggleRow(
                        context = context,
                        title = "显示实时性能 HUD",
                        checked = streamState.optBoolean("performanceHud", true),
                    ) { visible ->
                        streamState.put("performanceHud", visible)
                        onChanged(
                            mapOf(
                                "type" to "hud",
                                "performanceHud" to visible,
                            ),
                        )
                    },
                )

                addView(HudComponents.divider(context))
                val resOptions = listOf(
                    "1280x832" to "1280×832",
                    "1920x1200" to "1920×1200",
                    "2560x1600" to "2560×1600",
                )
                val curRes = "${streamState.optInt("width", 1280)}x${streamState.optInt("height", 832)}"
                addView(subLabel("分辨率"))
                addView(
                    HudComponents.chipWrap(
                        context,
                        resOptions.map { (value, label) ->
                            HudComponents.chip(context, label, selected = curRes == value, mono = true) {
                                val parts = value.split("x")
                                streamState.put("width", parts[0].toIntOrNull() ?: 1280)
                                streamState.put("height", parts[1].toIntOrNull() ?: 832)
                                rebuildBody()
                            }
                        },
                        spacingDp = 5f,
                    ),
                )

                addView(HudComponents.divider(context))
                val rates = ArrayList<Int>()
                val array = state.optJSONArray("supportedFps")
                if (array != null) {
                    for (i in 0 until array.length()) rates += array.optInt(i)
                }
                if (rates.isEmpty()) rates += listOf(30, 60)
                val curFps = streamState.optInt("fps", 30)
                addView(subLabel("帧率"))
                addView(
                    HudComponents.chipWrap(
                        context,
                        rates.map { fps ->
                            HudComponents.chip(context, "$fps fps", selected = curFps == fps, mono = true) {
                                streamState.put("fps", fps)
                                rebuildBody()
                            }
                        },
                        spacingDp = 5f,
                    ),
                )
            },
            cardMargin(),
        )

        // 3. Audio controls
        val audio = state.optJSONObject("audio")
        if (audio != null) {
            val supported = audio.optBoolean("supported", false)
            val playing = audio.optBoolean("playing", false)
            val err = audio.optString("error", "")
            val statusBadge = HudComponents.badge(
                context,
                when {
                    !supported -> "不可用"
                    err.isNotEmpty() -> "异常"
                    playing -> "播放中"
                    else -> "等待音频"
                },
                accent = supported && playing && err.isEmpty(),
            )
            root.addView(
                HudComponents.sectionCard(
                    context,
                    "系统声音",
                    err.ifEmpty { if (supported) null else "当前会话未协商音频轨道" },
                    statusBadge,
                ) {
                    if (supported) {
                        addView(
                            HudComponents.toggleRow(
                                context = context,
                                title = "静音",
                                checked = audio.optBoolean("muted", false),
                            ) { muted ->
                                audio.put("muted", muted)
                                emitInput("audioMuted", muted)
                            },
                        )
                        val volPct = (audio.optDouble("volume", 1.0) * 100).roundToInt().coerceIn(0, 100)
                        val volRow = LinearLayout(context).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                        }
                        val volText = TextView(context).apply {
                            text = "$volPct%"
                            setTextColor(HudTokens.ACCENT_BRIGHT)
                            textSize = 11.5f
                            typeface = HudTokens.MONO_MEDIUM
                            gravity = Gravity.END
                            minWidth = HudTokens.dp(context, 38f)
                        }
                        val slider = HudSlider(
                            context = context,
                            minValue = 0f,
                            maxValue = 100f,
                            initialValue = volPct.toFloat(),
                            step = 1f,
                            onChanging = { v -> volText.text = "${v.roundToInt()}%" },
                            onCommitted = { v ->
                                val normalized = (v / 100.0).coerceIn(0.0, 1.0)
                                audio.put("volume", normalized)
                                emitInput("audioVolume", normalized)
                            },
                        )
                        volRow.addView(slider, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
                        volRow.addView(volText)
                        addView(volRow)
                    }
                },
                cardMargin(),
            )
        }

        // 4. Compact stream telemetry
        val current = state.optString("streamStats", "")
        if (current.isNotEmpty()) {
            root.addView(
                LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    background = HudTokens.rounded(context, HudTokens.CARD_BG, 10f, HudTokens.BORDER_SUBTLE, 1f)
                    setPadding(
                        HudTokens.dp(context, 10f),
                        HudTokens.dp(context, 6.5f),
                        HudTokens.dp(context, 10f),
                        HudTokens.dp(context, 6.5f),
                    )
                    addView(TextView(context).apply {
                        text = current
                        setTextColor(HudTokens.TEXT_SECONDARY)
                        textSize = 11f
                        typeface = HudTokens.MONO_MEDIUM
                    })
                },
                cardMargin(),
            )
        }
    }

    private fun buildInput(root: LinearLayout) {
        val input = state.optJSONObject("input") ?: JSONObject()

        root.addView(
            HudComponents.sectionCard(context, "触控与系统") {
                addView(subLabel("触控模式"))
                addView(
                    HudComponents.segmentedBar(
                        context = context,
                        options = listOf("trackpad" to "触摸板", "direct" to "直接点击"),
                        selectedValue = input.optString("touchMode", "trackpad"),
                    ) { value -> emitInput("touchMode", value) },
                )
                addView(HudComponents.divider(context))
                addView(subLabel("远端系统手势"))
                addView(
                    HudComponents.segmentedBar(
                        context = context,
                        options = listOf("macOS" to "macOS", "windows" to "Windows", "custom" to "自定义"),
                        selectedValue = input.optString("remoteOs", "macOS"),
                    ) { value -> emitInput("remoteOs", value) },
                )
            },
            cardMargin(),
        )

        root.addView(
            HudComponents.sectionCard(context, "手势与控制") {
                addView(
                    HudComponents.toggleRow(
                        context,
                        title = "自然滚动",
                        subtitle = "双指方向与内容一致",
                        checked = input.optBoolean("naturalScroll", true),
                    ) { emitInput("naturalScroll", it) },
                )
                addView(HudComponents.divider(context))
                addView(
                    HudComponents.toggleRow(
                        context,
                        title = "三指拖拽",
                        subtitle = "三指拖曳窗口或选区",
                        checked = input.optBoolean("threeFingerDrag", false),
                    ) { emitInput("threeFingerDrag", it) },
                )
                addView(HudComponents.divider(context))
                addView(
                    HudComponents.toggleRow(
                        context,
                        title = "远程控制",
                        subtitle = "关闭后为仅查看模式",
                        checked = input.optBoolean("controlMode", true),
                    ) { emitInput("controlMode", it) },
                )
            },
            cardMargin(),
        )

        val zoom = input.optDouble("zoom", 1.0)
        val zoomBadge = HudComponents.badge(context, String.format("%.1f×", zoom), accent = zoom > 1.01)
        root.addView(
            HudComponents.sectionCard(context, "本地画面缩放", null, zoomBadge) {
                addView(
                    HudComponents.button(
                        context = context,
                        label = "重置缩放为 1.0×",
                        variant = HudComponents.ButtonVariant.SECONDARY,
                        heightDp = 34f,
                    ) {
                        zoomBadge.text = "1.0×"
                        emitInput("resetZoom", true)
                    },
                )
            },
            cardMargin(),
        )
    }

    private fun buildDisplay(root: LinearLayout) {
        val display = state.optJSONObject("display") ?: JSONObject()

        root.addView(
            HudComponents.sectionCard(context, "画面与指针") {
                addView(subLabel("屏幕方向"))
                addView(
                    HudComponents.segmentedBar(
                        context = context,
                        options = listOf("true" to "横屏", "false" to "竖屏"),
                        selectedValue = display.optBoolean("landscape", true).toString(),
                    ) { value -> emitDisplay("landscape", value.toBoolean()) },
                )
                addView(HudComponents.divider(context))
                addView(subLabel("画面适配"))
                addView(
                    HudComponents.segmentedBar(
                        context = context,
                        options = listOf("contain" to "适应", "cover" to "裁切"),
                        selectedValue = display.optString("fit", "contain"),
                    ) { value -> emitDisplay("fit", value) },
                )
                addView(HudComponents.divider(context))
                addView(
                    HudComponents.toggleRow(
                        context,
                        title = "本地光标",
                        subtitle = "原生零延迟绘制指针",
                        checked = display.optBoolean("localCursor", true),
                    ) { emitDisplay("localCursor", it) },
                )
            },
            cardMargin(),
        )

        val opacityPct = (display.optDouble("controlOpacity", 1.0) * 100.0).roundToInt().coerceIn(20, 100)
        val opacityBadge = HudComponents.badge(context, "$opacityPct%", accent = true)
        root.addView(
            HudComponents.sectionCard(context, "虚拟控件外观", "按键、摇杆与鼠标侧键样式", opacityBadge) {
                addView(subLabel("控件透明度"))
                addView(
                    HudSlider(
                        context = context,
                        minValue = 20f,
                        maxValue = 100f,
                        initialValue = opacityPct.toFloat(),
                        step = 5f,
                        onChanging = { v ->
                            opacityBadge.text = "${v.roundToInt()}%"
                            val normalized = (v / 100.0).coerceIn(0.2, 1.0)
                            display.put("controlOpacity", normalized)
                            emitDisplay("controlOpacity", normalized)
                        },
                        onCommitted = { v ->
                            val normalized = (v / 100.0).coerceIn(0.2, 1.0)
                            display.put("controlOpacity", normalized)
                            emitDisplay("controlOpacity", normalized)
                        },
                    ),
                )
                addView(HudComponents.divider(context))
                addView(
                    HudComponents.toggleRow(
                        context,
                        title = "显示控件外圈",
                        subtitle = "为按钮、摇杆与侧键绘制边框轮廓",
                        checked = display.optBoolean("showControlBorders", true),
                    ) { show ->
                        display.put("showControlBorders", show)
                        emitDisplay("showControlBorders", show)
                    },
                )
                addView(HudComponents.divider(context))
                addView(
                    HudComponents.button(
                        context = context,
                        label = "重置虚拟控件默认布局与外观",
                        variant = HudComponents.ButtonVariant.DANGER,
                        heightDp = 34f,
                    ) {
                        display.put("controlOpacity", 1.0)
                        display.put("showControlBorders", true)
                        emitDisplay("resetControls", true)
                        rebuildBody()
                    },
                )
            },
            cardMargin(),
        )
    }

    private fun buildApplyFooter() {
        val bar = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(
                HudTokens.dp(context, 11f),
                HudTokens.dp(context, 6f),
                HudTokens.dp(context, 11f),
                HudTokens.dp(context, 9f),
            )
            addView(
                View(context).apply { setBackgroundColor(HudTokens.BORDER_SUBTLE) },
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, max(1, HudTokens.dp(context, 1f))).apply {
                    bottomMargin = HudTokens.dp(context, 7f)
                },
            )
            addView(
                HudComponents.button(
                    context = context,
                    label = "应用串流设置并重连",
                    variant = HudComponents.ButtonVariant.PRIMARY,
                    heightDp = 38f,
                ) {
                    if (closed) return@button
                    val values = mapOf(
                        "type" to "stream",
                        "width" to streamState.optInt("width", 1280),
                        "height" to streamState.optInt("height", 832),
                        "fps" to streamState.optInt("fps", 30),
                        "bitrateKbps" to streamState.optInt("bitrateKbps", 8000),
                        "codecPreference" to streamState.optString("codecPreference", "auto"),
                        "displayId" to streamState.optInt("displayId", 0),
                        "performanceHud" to streamState.optBoolean("performanceHud", true),
                    )
                    closed = true
                    onChanged(values)
                    onClosed()
                },
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, HudTokens.dp(context, 38f)),
            )
        }
        footerHost.addView(bar)
    }

    private fun emitInput(key: String, value: Any) {
        val input = state.optJSONObject("input") ?: JSONObject().also { state.put("input", it) }
        input.put(key, value)
        if (key == "resetZoom") input.put("zoom", 1.0)
        onChanged(mapOf("type" to "input", "key" to key, "value" to value))
    }

    private fun emitDisplay(key: String, value: Any) {
        val display = state.optJSONObject("display") ?: JSONObject().also { state.put("display", it) }
        display.put(key, value)
        onChanged(mapOf("type" to "display", "key" to key, "value" to value))
    }
}
