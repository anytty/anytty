package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView

/** Native live keyboard surface for the desktop session. */
internal class DesktopHudKeyboardView(
    context: Context,
    private val onDelta: (removed: Int, inserted: String) -> Unit,
    private val onEnter: () -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private val density = resources.displayMetrics.density
    private val edit = EditText(context)
    private var previous = ""
    private var touchGuard = false

    init {
        setBackgroundColor(Color.argb(120, 0, 0, 0))
        isClickable = true
        isFocusable = true
        isFocusableInTouchMode = true
        setOnClickListener { closeWithGuard() }
        val panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = GradientDrawable().apply {
                setColor(Color.rgb(21, 27, 34))
                setStroke(dp(1), Color.rgb(57, 68, 81))
                cornerRadius = dp(20).toFloat()
            }
            setPadding(dp(20), dp(14), dp(20), dp(18))
            isClickable = true
        }
        addView(
            panel,
            LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM).apply {
                leftMargin = dp(12)
                rightMargin = dp(12)
                bottomMargin = dp(12)
            },
        )
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        header.addView(TextView(context).apply {
            text = "键盘"
            setTextColor(Color.rgb(230, 237, 243))
            textSize = 19f
            setTypeface(typeface, android.graphics.Typeface.BOLD)
        }, LinearLayout.LayoutParams(0, dp(44), 1f))
        header.addView(TextView(context).apply {
            text = "收起"
            setTextColor(Color.rgb(139, 152, 165))
            textSize = 14f
            gravity = Gravity.CENTER
            isClickable = true
            setOnClickListener { closeWithGuard() }
        }, LinearLayout.LayoutParams(dp(72), dp(44)))
        panel.addView(header)
        edit.apply {
            hint = "输入内容会实时发送到远端"
            setHintTextColor(Color.rgb(116, 128, 140))
            setTextColor(Color.rgb(230, 237, 243))
            textSize = 16f
            isSingleLine = true
            imeOptions = EditorInfo.IME_ACTION_DONE
            setPadding(dp(14), dp(12), dp(14), dp(12))
            background = GradientDrawable().apply {
                setColor(Color.rgb(30, 38, 47))
                setStroke(dp(1), Color.rgb(57, 68, 81))
                cornerRadius = dp(12).toFloat()
            }
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
                override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) = Unit
                override fun afterTextChanged(s: Editable?) {
                    sendDelta(s?.toString().orEmpty())
                }
            })
            setOnClickListener {
                val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
                imm.showSoftInput(this, InputMethodManager.SHOW_FORCED)
            }
            setOnEditorActionListener { _, actionId, event ->
                if (actionId == EditorInfo.IME_ACTION_DONE ||
                    (event != null && event.keyCode == KeyEvent.KEYCODE_ENTER && event.action == KeyEvent.ACTION_UP)
                ) {
                    onEnter()
                    true
                } else {
                    false
                }
            }
        }
        panel.addView(edit, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(54)))
        panel.addView(TextView(context).apply {
            text = "回车会发送 Enter；返回会收起键盘"
            setTextColor(Color.rgb(116, 128, 140))
            textSize = 11f
            setPadding(0, dp(8), 0, 0)
        })
    }

    fun open() {
        edit.requestFocus()
        postDelayed({
            val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
            imm.showSoftInput(edit, InputMethodManager.SHOW_FORCED)
        }, 80)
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

    private fun closeWithGuard() {
        if (touchGuard) return
        touchGuard = true
        alpha = 0f
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(edit.windowToken, 0)
        post { onClosed() }
    }

    private fun sendDelta(value: String) {
        if (value == previous) return
        var prefix = 0
        val minLength = minOf(value.length, previous.length)
        while (prefix < minLength && value[prefix] == previous[prefix]) prefix++
        val removed = previous.length - prefix
        val inserted = value.substring(prefix)
        previous = value
        if (removed > 0) onDelta(removed, "")
        if (inserted.isNotEmpty()) onDelta(0, inserted)
    }

    private fun dp(value: Int): Int = (value * density).toInt()
}
