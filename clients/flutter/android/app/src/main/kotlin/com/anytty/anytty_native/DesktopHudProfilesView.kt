package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.InputFilter
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONObject
import kotlin.math.min

/** Native control-profile picker. */
internal class DesktopHudProfilesView(
    context: Context,
    private val onSwitch: (String) -> Unit,
    private val onSave: (String) -> Unit,
    private val onUpdate: () -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private val density = resources.displayMetrics.density
    private var state = JSONObject()
    private var touchGuard = false

    init {
        setBackgroundColor(Color.argb(120, 0, 0, 0))
        isClickable = true
        isFocusable = true
        isFocusableInTouchMode = true
        setOnClickListener { closeWithGuard() }
    }

    fun update(json: String) {
        state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        rebuild()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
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

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (touchGuard) return true
        return super.onTouchEvent(event)
    }

    private fun rebuild() {
        if (width == 0 || height == 0) return
        removeAllViews()
        val panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = GradientDrawable().apply {
                setColor(Color.rgb(21, 27, 34))
                setStroke(dp(1), Color.rgb(57, 68, 81))
                cornerRadius = dp(20).toFloat()
            }
            setPadding(dp(20), dp(12), dp(20), dp(16))
            isClickable = true
        }
        addView(
            panel,
            LayoutParams(min(width - dp(24), dp(520)), min(height - dp(24), dp(560)), Gravity.CENTER).apply {
                topMargin = dp(12)
                bottomMargin = dp(12)
            },
        )
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        header.addView(TextView(context).apply {
            text = "配方"
            setTextColor(textColor())
            textSize = 20f
            setTypeface(typeface, android.graphics.Typeface.BOLD)
        }, LinearLayout.LayoutParams(0, dp(48), 1f))
        header.addView(TextView(context).apply {
            text = "×"
            setTextColor(mutedColor())
            textSize = 30f
            gravity = Gravity.CENTER
            isClickable = true
            setOnClickListener { closeWithGuard() }
        }, LinearLayout.LayoutParams(dp(48), dp(48)))
        panel.addView(header)

        val scroll = ScrollView(context)
        val list = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, dp(4), 0, dp(6))
        }
        val profiles = state.optJSONArray("profiles")
        if (profiles != null) {
            for (index in 0 until profiles.length()) {
                val profile = profiles.optJSONObject(index) ?: continue
                val id = profile.optString("id")
                val name = profile.optString("name", "配方")
                val active = profile.optBoolean("active", false)
                val row = LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    setPadding(dp(14), dp(10), dp(14), dp(10))
                    background = GradientDrawable().apply {
                        setColor(if (active) Color.rgb(34, 48, 56) else Color.rgb(30, 38, 47))
                        setStroke(dp(1), if (active) accentColor() else Color.rgb(48, 59, 71))
                        cornerRadius = dp(12).toFloat()
                    }
                    isClickable = true
                    setOnClickListener {
                        if (touchGuard) return@setOnClickListener
                        onSwitch(id)
                        closeWithGuard()
                    }
                }
                row.addView(TextView(context).apply {
                    text = name
                    setTextColor(textColor())
                    textSize = 15f
                    setTypeface(typeface, if (active) android.graphics.Typeface.BOLD else android.graphics.Typeface.NORMAL)
                }, LinearLayout.LayoutParams(0, dp(44), 1f))
                row.addView(TextView(context).apply {
                    text = if (active) "使用中" else "应用"
                    setTextColor(if (active) accentColor() else mutedColor())
                    textSize = 12f
                })
                list.addView(row, LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT)
            }
        }
        scroll.addView(list)
        panel.addView(scroll, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))

        val name = EditText(context).apply {
            hint = "新配方名称"
            setHintTextColor(mutedColor())
            setTextColor(textColor())
            textSize = 15f
            filters = arrayOf<InputFilter>(InputFilter.LengthFilter(32))
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = GradientDrawable().apply {
                setColor(Color.rgb(30, 38, 47))
                setStroke(dp(1), Color.rgb(57, 68, 81))
                cornerRadius = dp(10).toFloat()
            }
        }
        panel.addView(name, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(52)).apply {
            topMargin = dp(8)
        })
        val actions = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            setPadding(0, dp(8), 0, 0)
        }
        actions.addView(Button(context).apply {
            text = "保存为配方"
            setTextColor(Color.BLACK)
            backgroundTintList = android.content.res.ColorStateList.valueOf(accentColor())
            setOnClickListener {
                if (touchGuard) return@setOnClickListener
                val value = name.text?.toString()?.trim().orEmpty()
                if (value.isEmpty()) {
                    name.error = "请输入名称"
                    return@setOnClickListener
                }
                onSave(value)
                closeWithGuard()
            }
        }, LinearLayout.LayoutParams(0, dp(48), 1f))
        actions.addView(Button(context).apply {
            text = "更新当前"
            setTextColor(textColor())
            backgroundTintList = android.content.res.ColorStateList.valueOf(Color.rgb(40, 51, 62))
            setOnClickListener {
                if (touchGuard) return@setOnClickListener
                onUpdate()
                closeWithGuard()
            }
        }, LinearLayout.LayoutParams(0, dp(48), 1f).apply {
            leftMargin = dp(8)
        })
        panel.addView(actions)
    }

    private fun closeWithGuard() {
        if (touchGuard) return
        touchGuard = true
        alpha = 0f
        post { onClosed() }
    }

    private fun textColor() = Color.rgb(230, 237, 243)
    private fun mutedColor() = Color.rgb(139, 152, 165)
    private fun accentColor() = Color.rgb(50, 213, 208)
    private fun dp(value: Int): Int = (value * density).toInt()
}
