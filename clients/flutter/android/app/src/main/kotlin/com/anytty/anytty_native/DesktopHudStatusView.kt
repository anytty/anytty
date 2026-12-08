package com.anytty.app

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject
import kotlin.math.min

/**
 * Modern native connecting / failed / closed session status overlay.
 * Features a custom rotating arc spinner and explicit Retry + Back controls.
 */
internal class DesktopHudStatusView(
    context: Context,
    private val onRetry: () -> Unit,
    private val onExit: () -> Unit,
) : FrameLayout(context) {
    private var state = JSONObject()
    private var cardView: LinearLayout? = null

    init {
        setBackgroundColor(HudTokens.SCRIM)
        isClickable = true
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
        if (w > 0) {
            post { updateCardWidth() }
        }
    }

    private fun computeCardWidth(): Int {
        val avail = if (width > 0) width else resources.displayMetrics.widthPixels
        return min(avail - HudTokens.dp(context, 48f), HudTokens.dp(context, 400f))
            .coerceAtLeast(HudTokens.dp(context, 260f))
    }

    private fun updateCardWidth() {
        val card = cardView ?: return
        val lp = card.layoutParams as? LayoutParams ?: return
        val target = computeCardWidth()
        if (lp.width != target) {
            lp.width = target
            card.layoutParams = lp
        }
    }

    private fun rebuild() {
        removeAllViews()
        cardView = null
        val kind = state.optString("kind", "hidden")
        if (kind == "hidden") return

        val card = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            setPadding(
                HudTokens.dp(context, 28f),
                HudTokens.dp(context, 26f),
                HudTokens.dp(context, 28f),
                HudTokens.dp(context, 22f),
            )
            background = HudTokens.rounded(
                context,
                HudTokens.PANEL_BG,
                22f,
                HudTokens.BORDER,
                1f,
            )
            elevation = HudTokens.dpf(context, 20f)
            isClickable = true
        }
        cardView = card
        addView(card, LayoutParams(computeCardWidth(), LayoutParams.WRAP_CONTENT, Gravity.CENTER))

        // Leading visual badge
        if (kind == "busy") {
            card.addView(
                HudSpinnerView(context),
                LinearLayout.LayoutParams(HudTokens.dp(context, 44f), HudTokens.dp(context, 44f)),
            )
        } else {
            card.addView(
                StatusIconBadge(context, isError = kind == "failed"),
                LinearLayout.LayoutParams(HudTokens.dp(context, 48f), HudTokens.dp(context, 48f)),
            )
        }

        val defaultTitle = when (kind) {
            "busy" -> "正在连接桌面…"
            "closed" -> "会话已关闭"
            else -> "桌面会话失败"
        }
        card.addView(
            TextView(context).apply {
                text = state.optString("title", defaultTitle).ifEmpty { defaultTitle }
                setTextColor(HudTokens.TEXT_PRIMARY)
                textSize = 17.5f
                typeface = HudTokens.SANS_BOLD
                gravity = Gravity.CENTER
            },
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = HudTokens.dp(context, 14f)
            },
        )

        val message = state.optString("message", "")
        if (message.isNotEmpty()) {
            card.addView(
                TextView(context).apply {
                    text = message
                    setTextColor(HudTokens.TEXT_SECONDARY)
                    textSize = 12.5f
                    typeface = HudTokens.SANS_REGULAR
                    gravity = Gravity.CENTER
                    maxLines = 4
                },
                LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    topMargin = HudTokens.dp(context, 8f)
                },
            )
        }

        // Actions
        val actions = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        if (kind == "busy") {
            actions.addView(
                HudComponents.button(
                    context = context,
                    label = "返回",
                    variant = HudComponents.ButtonVariant.SECONDARY,
                    heightDp = 40f,
                ) { onExit() },
                LinearLayout.LayoutParams(HudTokens.dp(context, 128f), HudTokens.dp(context, 40f)),
            )
        } else {
            actions.addView(
                HudComponents.button(
                    context = context,
                    label = "返回",
                    variant = HudComponents.ButtonVariant.SECONDARY,
                    heightDp = 44f,
                ) { onExit() },
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 44f), 1f).apply {
                    rightMargin = HudTokens.dp(context, 10f)
                },
            )
            actions.addView(
                HudComponents.button(
                    context = context,
                    label = if (kind == "closed") "重新连接" else "重试",
                    variant = HudComponents.ButtonVariant.PRIMARY,
                    heightDp = 44f,
                ) { onRetry() },
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 44f), 1.35f),
            )
        }
        card.addView(
            actions,
            LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = HudTokens.dp(context, 20f)
            },
        )
    }

    private class StatusIconBadge(
        context: Context,
        private val isError: Boolean,
    ) : View(context) {
        private val density = resources.displayMetrics.density
        private val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = if (isError) HudTokens.WARNING_SUBTLE else HudTokens.CONTROL_BG
        }
        private val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = 1.5f * density
            color = if (isError) HudTokens.WARNING else HudTokens.BORDER_STRONG
        }
        private val glyph = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeCap = Paint.Cap.ROUND
            strokeWidth = 2.4f * density
            color = if (isError) HudTokens.WARNING else HudTokens.TEXT_SECONDARY
        }
        private val dot = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = if (isError) HudTokens.WARNING else HudTokens.TEXT_SECONDARY
        }

        override fun onDraw(canvas: Canvas) {
            super.onDraw(canvas)
            val cx = width / 2f
            val cy = height / 2f
            val r = min(width, height) / 2f - 2f * density
            canvas.drawCircle(cx, cy, r, fill)
            canvas.drawCircle(cx, cy, r, stroke)
            if (isError) {
                canvas.drawLine(cx, cy - 8f * density, cx, cy + 2f * density, glyph)
                canvas.drawCircle(cx, cy + 7.5f * density, 1.8f * density, dot)
            } else {
                val arc = RectF(cx - 8f * density, cy - 8f * density, cx + 8f * density, cy + 8f * density)
                canvas.drawArc(arc, 305f, 290f, false, glyph)
                canvas.drawLine(cx, cy - 10f * density, cx, cy - 1f * density, glyph)
            }
        }
    }
}
