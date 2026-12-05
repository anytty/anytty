package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import org.json.JSONObject

/** Native connecting / failed / closed session status card. */
internal class DesktopHudStatusView(
    context: Context,
    private val onRetry: () -> Unit,
) : FrameLayout(context) {
    private val density = resources.displayMetrics.density
    private var state = JSONObject()

    init {
        setBackgroundColor(Color.argb(150, 0, 0, 0))
        isClickable = true
    }

    fun update(json: String) {
        state = try { JSONObject(json) } catch (_: Throwable) { JSONObject() }
        rebuild()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        rebuild()
    }

    private fun rebuild() {
        if (width == 0 || height == 0) return
        removeAllViews()
        val kind = state.optString("kind", "hidden")
        if (kind == "hidden") return
        val card = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            setPadding(dp(30), dp(26), dp(30), dp(24))
            background = GradientDrawable().apply {
                setColor(Color.rgb(21, 27, 34))
                setStroke(dp(1), Color.rgb(57, 68, 81))
                cornerRadius = dp(18).toFloat()
            }
            isClickable = true
        }
        addView(card, LayoutParams(minOf(width - dp(48), dp(520)), LayoutParams.WRAP_CONTENT, Gravity.CENTER))
        if (kind == "busy") {
            card.addView(ProgressBar(context).apply {
                indeterminateTintList = android.content.res.ColorStateList.valueOf(Color.rgb(50, 213, 208))
            }, LinearLayout.LayoutParams(dp(40), dp(40)))
        } else {
            card.addView(TextView(context).apply {
                text = "!"
                gravity = Gravity.CENTER
                setTextColor(Color.rgb(255, 196, 92))
                textSize = 28f
            }, LinearLayout.LayoutParams(dp(42), dp(42)))
        }
        card.addView(TextView(context).apply {
            text = state.optString(
                "title",
                if (kind == "busy") "正在连接桌面…" else if (kind == "closed") "会话已关闭" else "桌面会话失败",
            )
            setTextColor(Color.rgb(230, 237, 243))
            textSize = 17f
            gravity = Gravity.CENTER
            setPadding(0, dp(12), 0, 0)
        })
        val message = state.optString("message", "")
        if (message.isNotEmpty()) {
            card.addView(TextView(context).apply {
                text = message
                setTextColor(Color.rgb(139, 152, 165))
                textSize = 12f
                gravity = Gravity.CENTER
                setPadding(0, dp(8), 0, 0)
            })
        }
        if (kind != "busy") {
            card.addView(Button(context).apply {
                text = if (kind == "closed") "重新连接" else "重试"
                setTextColor(Color.BLACK)
                textSize = 14f
                background = GradientDrawable().apply {
                    setColor(Color.rgb(50, 213, 208))
                    cornerRadius = dp(10).toFloat()
                }
                setOnClickListener { onRetry() }
            }, LinearLayout.LayoutParams(dp(150), dp(46)).apply {
                topMargin = dp(18)
            })
        }
    }

    private fun dp(value: Int): Int = (value * density).toInt()
}
