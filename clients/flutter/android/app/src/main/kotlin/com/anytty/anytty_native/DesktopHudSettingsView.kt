package com.anytty.app

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.RadioButton
import android.widget.RadioGroup
import android.widget.ScrollView
import android.widget.SeekBar
import android.widget.Spinner
import android.widget.Switch
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Native session settings surface. Android no longer opens the Flutter
 * DesktopSettingsSheet; this view reports only the resulting values back to
 * Flutter for the transport/session layer.
 */
internal class DesktopHudSettingsView(
    context: Context,
    private val onChanged: (Map<String, Any?>) -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private var state = JSONObject()
    private var tab = "stream"
    private var panelWidth = 0
    private var streamState = JSONObject()
    private var touchGuard = false
    private val density = resources.displayMetrics.density

    private val panelColor = Color.rgb(21, 27, 34)
    private val surfaceColor = Color.rgb(30, 38, 47)
    private val borderColor = Color.rgb(57, 68, 81)
    private val textColor = Color.rgb(230, 237, 243)
    private val mutedColor = Color.rgb(139, 152, 165)
    private val accentColor = Color.rgb(50, 213, 208)

    init {
        setBackgroundColor(Color.argb(118, 0, 0, 0))
        isClickable = true
        isFocusable = true
        isFocusableInTouchMode = true
        setOnClickListener { closeWithGuard() }
    }

    fun update(json: String, initialTab: String) {
        state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        tab = initialTab
        if (width == 0 || height == 0) {
            post { rebuild() }
        } else {
            rebuild()
        }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        post { rebuild() }
    }

    private fun dp(value: Int): Int = (value * density).roundToInt()

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        panelWidth = min((w * 0.62f).toInt(), dp(760)).coerceAtLeast(dp(340))
        rebuild()
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (touchGuard) return true
        if (event.keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
            closeWithGuard()
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    override fun onTouchEvent(event: android.view.MotionEvent): Boolean {
        if (touchGuard) return true
        return super.onTouchEvent(event)
    }

    private fun closeWithGuard() {
        if (touchGuard) return
        touchGuard = true
        alpha = 0f
        post { onClosed() }
    }

    private fun rebuild() {
        if (width == 0 || height == 0) return
        removeAllViews()
        panelWidth = min((width * 0.62f).toInt(), dp(760)).coerceAtLeast(dp(340))
        val panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = GradientDrawable().apply {
                setColor(panelColor)
                setStroke(dp(1), borderColor)
                cornerRadius = dp(18).toFloat()
            }
            isClickable = true
            elevation = dp(18).toFloat()
        }
        addView(
            panel,
            LayoutParams(panelWidth, LayoutParams.MATCH_PARENT, Gravity.END).apply {
                topMargin = dp(8)
                bottomMargin = dp(8)
                rightMargin = dp(8)
            },
        )
        panel.addView(header())
        panel.addView(tabs())
        panel.addView(ScrollView(context).apply {
            isFillViewport = true
            addView(content(), ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))
        if (tab == "stream") panel.addView(applyBar())
    }

    private fun header(): View = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        setPadding(dp(20), dp(10), dp(10), dp(8))
        addView(TextView(context).apply {
            text = "桌面设置"
            setTextColor(textColor)
            textSize = 22f
            setTypeface(typeface, android.graphics.Typeface.BOLD)
        }, LinearLayout.LayoutParams(0, dp(54), 1f))
        addView(TextView(context).apply {
            text = "×"
            setTextColor(mutedColor)
            textSize = 30f
            gravity = Gravity.CENTER
            isClickable = true
            setOnClickListener { closeWithGuard() }
        }, LinearLayout.LayoutParams(dp(52), dp(52)))
    }

    private fun tabs(): View = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        setPadding(dp(14), 0, dp(14), dp(10))
        for ((id, label) in listOf("stream" to "串流", "input" to "输入", "display" to "显示")) {
            addView(TextView(context).apply {
                text = label
                gravity = Gravity.CENTER
                textSize = 14f
                setTextColor(if (tab == id) Color.BLACK else textColor)
                background = GradientDrawable().apply {
                    setColor(if (tab == id) accentColor else surfaceColor)
                    cornerRadius = dp(9).toFloat()
                }
                isClickable = true
                setOnClickListener {
                    if (touchGuard) return@setOnClickListener
                    tab = id
                    rebuild()
                }
            }, LinearLayout.LayoutParams(0, dp(46), 1f).apply {
                leftMargin = dp(3)
                rightMargin = dp(3)
            })
        }
    }

    private fun content(): View {
        val root = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(12), dp(20), dp(24))
        }
        when (tab) {
            "stream" -> buildStream(root)
            "input" -> buildInput(root)
            "display" -> buildDisplay(root)
        }
        return root
    }

    private fun buildStream(root: LinearLayout) {
        val stream = JSONObject(state.optJSONObject("stream")?.toString() ?: "{}")
        streamState = stream
        val displays = state.optJSONArray("displays") ?: JSONArray()
        if (displays.length() > 0) {
            val labels = ArrayList<String>()
            val ids = ArrayList<Int>()
            labels += "自动（主显示器）"
            ids += 0
            for (i in 0 until displays.length()) {
                val d = displays.optJSONObject(i) ?: continue
                labels += d.optString("name", "显示器 ${d.optInt("id")}")
                ids += d.optInt("id")
            }
            val selected = ids.indexOf(stream.optInt("displayId", 0)).coerceAtLeast(0)
            section(root, "显示器", "应用后重连") {
                val spinner = Spinner(context, Spinner.MODE_DIALOG)
                spinner.adapter = DarkSpinnerAdapter(labels)
                spinner.background = GradientDrawable().apply {
                    setColor(surfaceColor)
                    setStroke(dp(1), borderColor)
                    cornerRadius = dp(12).toFloat()
                }
                spinner.setPopupBackgroundDrawable(GradientDrawable().apply {
                    setColor(panelColor)
                    setStroke(dp(1), borderColor)
                    cornerRadius = dp(12).toFloat()
                })
                spinner.setSelection(selected)
                spinner.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
                    override fun onItemSelected(parent: AdapterView<*>?, view: View?, position: Int, id: Long) {
                        stream.put("displayId", ids[position])
                    }

                    override fun onNothingSelected(parent: AdapterView<*>?) = Unit
                }
                addView(spinner)
            }
        }

        section(root, "码率", "默认 8 Mbps · GCC 动态调整") {
            val label = TextView(context).apply {
                text = "${stream.optInt("bitrateKbps", 8000) / 1000} Mbps"
                setTextColor(accentColor)
                textSize = 14f
                gravity = Gravity.END
            }
            val bar = SeekBar(context).apply {
                max = 28
                progress = (stream.optInt("bitrateKbps", 8000) / 1000 - 2).coerceIn(0, 28)
                styleSeekBar(this)
                setOnSeekBarChangeListener(object : SeekBar.OnSeekBarChangeListener {
                    override fun onProgressChanged(seek: SeekBar, progress: Int, fromUser: Boolean) {
                        label.text = "${progress + 2} Mbps"
                    }

                    override fun onStartTrackingTouch(seek: SeekBar) = Unit
                    override fun onStopTrackingTouch(seek: SeekBar) {
                        stream.put("bitrateKbps", (seek.progress + 2) * 1000)
                    }
                })
            }
            addView(bar)
            addView(label)
        }

        section(root, "编码格式", "H.265 优先，H.264 回退") {
            addView(radioRow(
                listOf("auto" to "Auto", "h264" to "H.264"),
                stream.optString("codecPreference", "auto"),
            ) { value -> stream.put("codecPreference", value) })
        }

        section(root, "分辨率", "应用后重连") {
            addView(radioRow(
                listOf("1280x832" to "1280×832", "1920x1200" to "1920×1200", "2560x1600" to "2560×1600"),
                "${stream.optInt("width", 1280)}x${stream.optInt("height", 832)}",
            ) { value ->
                val parts = value.split("x")
                stream.put("width", parts[0].toIntOrNull() ?: 1280)
                stream.put("height", parts[1].toIntOrNull() ?: 832)
            })
        }

        section(root, "帧率", "默认 30 fps") {
            val rates = ArrayList<Int>()
            val array = state.optJSONArray("supportedFps")
            if (array != null) {
                for (i in 0 until array.length()) rates += array.optInt(i)
            }
            if (rates.isEmpty()) rates += listOf(30, 60)
            addView(radioRow(
                rates.map { it.toString() to "$it fps" },
                stream.optInt("fps", 30).toString(),
            ) { value -> stream.put("fps", value.toIntOrNull() ?: 30) })
        }

        val audio = state.optJSONObject("audio")
        if (audio != null && audio.optBoolean("supported", false)) {
            section(root, "声音", if (audio.optBoolean("playing", false)) "播放中" else "等待主机音频") {
                switchRowInline(this, "静音", audio.optBoolean("muted", false)) {
                    audio.put("muted", it)
                    emitInput("audioMuted", it)
                }
                val volumeLabel = label("${(audio.optDouble("volume", 1.0) * 100).roundToInt()}%", accentColor, 13f)
                val bar = SeekBar(context).apply {
                    max = 100
                    progress = (audio.optDouble("volume", 1.0) * 100).roundToInt().coerceIn(0, 100)
                    styleSeekBar(this)
                    setOnSeekBarChangeListener(object : SeekBar.OnSeekBarChangeListener {
                        override fun onProgressChanged(seek: SeekBar, progress: Int, fromUser: Boolean) {
                            volumeLabel.text = "$progress%"
                        }

                        override fun onStartTrackingTouch(seek: SeekBar) = Unit
                        override fun onStopTrackingTouch(seek: SeekBar) {
                            val value = seek.progress / 100.0
                            audio.put("volume", value)
                            emitInput("audioVolume", value)
                        }
                    })
                }
                addView(bar)
                addView(volumeLabel)
            }
        }

        val current = state.optString("streamStats", "")
        if (current.isNotEmpty()) {
            section(root, "当前串流", null) {
                addView(label(current, mutedColor, 12f))
            }
        }
    }

    private fun buildInput(root: LinearLayout) {
        val input = state.optJSONObject("input") ?: JSONObject()
        section(root, "鼠标模式", "默认触摸板") {
            addView(radioRow(
                listOf("trackpad" to "触摸板", "direct" to "直接点击"),
                input.optString("touchMode", "trackpad"),
            ) { value -> emitInput("touchMode", value) })
        }
        section(root, "远端系统", null) {
            addView(radioRow(
                listOf("macOS" to "macOS", "windows" to "Windows", "custom" to "自定义"),
                input.optString("remoteOs", "macOS"),
            ) { value -> emitInput("remoteOs", value) })
        }
        switchRow(root, "自然滚动", input.optBoolean("naturalScroll", true)) {
            emitInput("naturalScroll", it)
        }
        switchRow(root, "三指拖拽", input.optBoolean("threeFingerDrag", false)) {
            emitInput("threeFingerDrag", it)
        }
        switchRow(root, "远程控制", input.optBoolean("controlMode", true)) {
            emitInput("controlMode", it)
        }
        section(root, "本地缩放", "${input.optDouble("zoom", 1.0)}×") {
            addView(Button(context).apply {
                text = "重置缩放"
                setTextColor(textColor)
                background = GradientDrawable().apply {
                    setColor(surfaceColor)
                    setStroke(dp(1), borderColor)
                    cornerRadius = dp(10).toFloat()
                }
                setOnClickListener { emitInput("resetZoom", true) }
            })
        }
    }

    private fun buildDisplay(root: LinearLayout) {
        val display = state.optJSONObject("display") ?: JSONObject()
        section(root, "屏幕方向", null) {
            addView(radioRow(
                listOf("true" to "横屏", "false" to "竖屏"),
                display.optBoolean("landscape", true).toString(),
            ) { value -> emitDisplay("landscape", value.toBoolean()) })
        }
        section(root, "画面适配", null) {
            addView(radioRow(
                listOf("contain" to "适应", "cover" to "裁切"),
                display.optString("fit", "contain"),
            ) { value -> emitDisplay("fit", value) })
        }
        switchRow(root, "全屏", display.optBoolean("fullscreen", true)) {
            emitDisplay("fullscreen", it)
        }
        switchRow(root, "调试浮窗", display.optBoolean("debugOverlay", false)) {
            emitDisplay("debugOverlay", it)
        }
        switchRow(root, "本地光标", display.optBoolean("localCursor", true)) {
            emitDisplay("localCursor", it)
        }
    }

    private fun applyBar(): View = LinearLayout(context).apply {
        setPadding(dp(20), dp(10), dp(20), dp(18))
        addView(Button(context).apply {
            text = "应用并重连"
            setTextColor(Color.BLACK)
            textSize = 15f
            background = GradientDrawable().apply {
                setColor(accentColor)
                cornerRadius = dp(12).toFloat()
            }
            setOnClickListener {
                if (touchGuard) return@setOnClickListener
                touchGuard = true
                alpha = 0f
                val values = mapOf(
                    "type" to "stream",
                    "width" to streamState.optInt("width", 1280),
                    "height" to streamState.optInt("height", 832),
                    "fps" to streamState.optInt("fps", 30),
                    "bitrateKbps" to streamState.optInt("bitrateKbps", 8000),
                    "codecPreference" to streamState.optString("codecPreference", "auto"),
                    "displayId" to streamState.optInt("displayId", 0),
                )
                post {
                    onChanged(values)
                    onClosed()
                }
            }
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48)))
    }

    private fun section(
        root: LinearLayout,
        title: String,
        subtitle: String?,
        content: LinearLayout.() -> Unit,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, dp(9), 0, dp(9))
            addView(label(title, textColor, 17f))
            if (subtitle != null) addView(label(subtitle, mutedColor, 12f).apply {
                setPadding(0, dp(2), 0, dp(4))
            })
            content()
        }
        root.addView(box, LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT)
    }

    private fun label(value: String, color: Int, size: Float): TextView = TextView(context).apply {
        text = value
        setTextColor(color)
        textSize = size
    }

    private fun radioRow(
        options: List<Pair<String, String>>,
        selected: String,
        onSelected: (String) -> Unit,
    ): RadioGroup {
        val group = RadioGroup(context).apply {
            orientation = RadioGroup.HORIZONTAL
        }
        for ((value, label) in options) {
            group.addView(RadioButton(context).apply {
                id = View.generateViewId()
                text = label
                setTextColor(textColor)
                textSize = 13f
                buttonTintList = ColorStateList.valueOf(accentColor)
                setPadding(dp(2), 0, dp(12), 0)
                tag = value
                isChecked = value == selected
                setOnClickListener { onSelected(value) }
            })
        }
        return group
    }

    private fun switchRow(root: LinearLayout, title: String, checked: Boolean, onChanged: (Boolean) -> Unit) {
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, dp(5), 0, dp(5))
            addView(label(title, textColor, 14f), LinearLayout.LayoutParams(0, dp(46), 1f))
            addView(Switch(context).apply {
                isChecked = checked
                thumbTintList = ColorStateList.valueOf(accentColor)
                trackTintList = ColorStateList.valueOf(Color.rgb(48, 59, 71))
                setOnCheckedChangeListener { _, value -> onChanged(value) }
            })
        }
        root.addView(row)
    }

    private fun switchRowInline(root: LinearLayout, title: String, checked: Boolean, onChanged: (Boolean) -> Unit) {
        switchRow(root, title, checked, onChanged)
    }

    private fun emitInput(key: String, value: Any) {
        val input = state.optJSONObject("input") ?: JSONObject()
        input.put(key, value)
        if (key == "resetZoom") input.put("zoom", 1.0)
        onChanged(mapOf("type" to "input", "key" to key, "value" to value))
    }

    private fun emitDisplay(key: String, value: Any) {
        state.optJSONObject("display")?.put(key, value)
        onChanged(mapOf("type" to "display", "key" to key, "value" to value))
    }

    private fun styleSeekBar(bar: SeekBar) {
        bar.progressTintList = ColorStateList.valueOf(accentColor)
        bar.progressBackgroundTintList = ColorStateList.valueOf(Color.rgb(48, 59, 71))
        bar.thumbTintList = ColorStateList.valueOf(accentColor)
    }

    private inner class DarkSpinnerAdapter(labels: List<String>) :
        ArrayAdapter<String>(context, android.R.layout.simple_spinner_item, labels) {
        override fun getView(position: Int, convertView: View?, parent: ViewGroup): View {
            return (super.getView(position, convertView, parent) as TextView).apply {
                setTextColor(textColor)
                textSize = 14f
                setPadding(dp(14), 0, dp(8), 0)
            }
        }

        override fun getDropDownView(position: Int, convertView: View?, parent: ViewGroup): View {
            return (super.getDropDownView(position, convertView, parent) as TextView).apply {
                setTextColor(textColor)
                textSize = 14f
                setPadding(dp(14), dp(10), dp(14), dp(10))
            }
        }
    }
}
