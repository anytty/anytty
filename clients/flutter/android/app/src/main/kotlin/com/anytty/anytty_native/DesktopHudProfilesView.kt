package com.anytty.app

import android.content.Context
import android.graphics.Color
import android.text.InputFilter
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min

/**
 * Native control-profile manager supporting switch, save-as, update-current,
 * inline rename, and delete. Mounted inside the in-Activity modal host.
 */
internal class DesktopHudProfilesView(
    context: Context,
    private val onSwitch: (String) -> Unit,
    private val onSave: (String) -> Unit,
    private val onUpdate: () -> Unit,
    private val onRename: (id: String, name: String) -> Unit,
    private val onDelete: (id: String) -> Unit,
    private val onClosed: () -> Unit,
) : FrameLayout(context) {
    private var state = JSONObject()
    private var closed = false
    private var renamingId: String? = null
    private var imeBottom = 0

    private val panel: LinearLayout
    private val listHost: LinearLayout
    private val newNameInput: EditText
    private val updateCurrentButton: TextView

    init {
        setBackgroundColor(HudTokens.SCRIM)
        isClickable = true
        setOnClickListener { close() }

        panel = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = HudTokens.rounded(
                context,
                HudTokens.PANEL_BG,
                20f,
                HudTokens.BORDER,
                1f,
            )
            elevation = HudTokens.dpf(context, 20f)
            setPadding(
                HudTokens.dp(context, 18f),
                HudTokens.dp(context, 14f),
                HudTokens.dp(context, 18f),
                HudTokens.dp(context, 16f),
            )
            isClickable = true
        }

        // Header
        val header = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val col = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                addView(TextView(context).apply {
                    text = "控制配方"
                    setTextColor(HudTokens.TEXT_PRIMARY)
                    textSize = 19f
                    typeface = HudTokens.SANS_BOLD
                })
                addView(TextView(context).apply {
                    text = "切换、重命名或保存当前虚拟按键布局"
                    setTextColor(HudTokens.TEXT_MUTED)
                    textSize = 11.5f
                    typeface = HudTokens.SANS_REGULAR
                })
            }
            addView(col, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
            addView(
                HudIconButton(context, "close", sizeDp = 34f) { close() },
            )
        }
        panel.addView(header)

        // Profile list
        listHost = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, HudTokens.dp(context, 10f), 0, HudTokens.dp(context, 8f))
        }
        val scroll = ScrollView(context).apply {
            isVerticalScrollBarEnabled = false
            overScrollMode = OVER_SCROLL_NEVER
            addView(
                listHost,
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        panel.addView(scroll, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))

        // Bottom save / update section
        val footerCard = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = HudTokens.rounded(context, HudTokens.CARD_BG, 14f, HudTokens.BORDER_SUBTLE, 1f)
            setPadding(
                HudTokens.dp(context, 12f),
                HudTokens.dp(context, 10f),
                HudTokens.dp(context, 12f),
                HudTokens.dp(context, 10f),
            )
        }

        newNameInput = HudComponents.editText(context, "输入新配方名称…").apply {
            filters = arrayOf<InputFilter>(InputFilter.LengthFilter(32))
            imeOptions = EditorInfo.IME_ACTION_DONE or
                EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
            setOnEditorActionListener { _, actionId, _ ->
                if (actionId == EditorInfo.IME_ACTION_DONE) {
                    submitNewProfile()
                    true
                } else {
                    false
                }
            }
        }

        val saveBtn = HudComponents.button(
            context = context,
            label = "另存为",
            variant = HudComponents.ButtonVariant.PRIMARY,
            heightDp = 42f,
        ) { submitNewProfile() }

        val inputRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                newNameInput,
                LinearLayout.LayoutParams(0, HudTokens.dp(context, 42f), 1f).apply {
                    rightMargin = HudTokens.dp(context, 8f)
                },
            )
            addView(
                saveBtn,
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, HudTokens.dp(context, 42f)),
            )
        }
        footerCard.addView(inputRow)

        updateCurrentButton = HudComponents.button(
            context = context,
            label = "将当前布局覆盖保存到当前配方",
            variant = HudComponents.ButtonVariant.SECONDARY,
            heightDp = 40f,
        ) {
            if (closed) return@button
            hideIme()
            closed = true
            onUpdate()
            onClosed()
        }
        footerCard.addView(
            updateCurrentButton,
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, HudTokens.dp(context, 40f)).apply {
                topMargin = HudTokens.dp(context, 8f)
            },
        )
        panel.addView(
            footerCard,
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                topMargin = HudTokens.dp(context, 6f)
            },
        )

        addView(panel, panelLayoutParams())

        HudTokens.bindImeBottom(this) { nextIme ->
            imeBottom = nextIme
            updatePanelGeometry()
        }
    }

    fun update(json: String) {
        state = try {
            JSONObject(json)
        } catch (_: Throwable) {
            JSONObject()
        }
        rebuildList()
    }

    fun animateIn() {
        HudTokens.animatePanelEnter(panel)
    }

    fun close() {
        if (closed) return
        closed = true
        hideIme()
        onClosed()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        post { updatePanelGeometry() }
    }

    private fun panelLayoutParams(): LayoutParams {
        val m = HudTokens.dp(context, 14f)
        val availW = if (width > 0) width - m * 2 else HudTokens.dp(context, 480f)
        val availH = if (height > 0) max(HudTokens.dp(context, 240f), height - imeBottom - m * 2) else HudTokens.dp(context, 440f)
        val w = min(availW, HudTokens.dp(context, 520f)).coerceAtLeast(HudTokens.dp(context, 300f))
        val h = min(availH, HudTokens.dp(context, 500f))
        return LayoutParams(w, h, Gravity.CENTER).apply {
            bottomMargin = imeBottom
        }
    }

    private fun updatePanelGeometry() {
        if (width <= 0 || height <= 0) return
        panel.layoutParams = panelLayoutParams()
    }

    private fun submitNewProfile() {
        if (closed) return
        val name = newNameInput.text?.toString()?.trim().orEmpty()
        if (name.isEmpty()) {
            newNameInput.hint = "请输入配方名称"
            newNameInput.requestFocus()
            return
        }
        hideIme()
        newNameInput.setText("")
        onSave(name)
    }

    private fun hideIme() {
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(windowToken, 0)
    }

    private fun rebuildList() {
        listHost.removeAllViews()
        val profiles = state.optJSONArray("profiles") ?: JSONArray()
        val canDelete = profiles.length() > 1
        var activeName = "当前配方"

        for (index in 0 until profiles.length()) {
            val profile = profiles.optJSONObject(index) ?: continue
            val id = profile.optString("id")
            val name = profile.optString("name", "配方")
            val active = profile.optBoolean("active", false)
            val buttonCount = profile.optInt("buttons", -1)
            val stickCount = profile.optInt("sticks", -1)
            if (active) activeName = name

            val isRenaming = renamingId == id
            val card = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(
                    HudTokens.dp(context, 12f),
                    HudTokens.dp(context, 10f),
                    HudTokens.dp(context, 10f),
                    HudTokens.dp(context, 10f),
                )
                background = HudTokens.rounded(
                    context,
                    if (active) HudTokens.ACCENT_SUBTLE else HudTokens.CARD_BG,
                    13f,
                    if (active) HudTokens.BORDER_ACCENT else HudTokens.BORDER_SUBTLE,
                    1f,
                )
            }

            if (isRenaming) {
                val renameField = HudComponents.editText(context, "配方名称", initial = name).apply {
                    filters = arrayOf<InputFilter>(InputFilter.LengthFilter(32))
                    imeOptions = EditorInfo.IME_ACTION_DONE or
                        EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                        EditorInfo.IME_FLAG_NO_FULLSCREEN
                    setSelection(text.length)
                }
                fun commitRename() {
                    val trimmed = renameField.text?.toString()?.trim().orEmpty()
                    renamingId = null
                    hideIme()
                    if (trimmed.isNotEmpty() && trimmed != name) {
                        onRename(id, trimmed)
                    } else {
                        rebuildList()
                    }
                }
                renameField.setOnEditorActionListener { _, actionId, _ ->
                    if (actionId == EditorInfo.IME_ACTION_DONE) {
                        commitRename()
                        true
                    } else {
                        false
                    }
                }
                card.addView(
                    renameField,
                    LinearLayout.LayoutParams(0, HudTokens.dp(context, 38f), 1f).apply {
                        rightMargin = HudTokens.dp(context, 6f)
                    },
                )
                card.addView(
                    HudIconButton(
                        context = context,
                        icon = "check",
                        tint = HudTokens.ACCENT_ON,
                        bgColor = HudTokens.ACCENT,
                        borderColor = HudTokens.ACCENT_BRIGHT,
                        sizeDp = 34f,
                    ) { commitRename() },
                    LinearLayout.LayoutParams(HudTokens.dp(context, 34f), HudTokens.dp(context, 34f)).apply {
                        rightMargin = HudTokens.dp(context, 6f)
                    },
                )
                card.addView(
                    HudIconButton(context, "close", sizeDp = 34f) {
                        renamingId = null
                        hideIme()
                        rebuildList()
                    },
                )
                renameField.post {
                    renameField.requestFocus()
                    val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
                    imm.restartInput(renameField)
                    imm.showSoftInput(renameField, InputMethodManager.SHOW_IMPLICIT)
                }
            } else {
                card.isClickable = true
                card.setOnClickListener {
                    if (closed) return@setOnClickListener
                    performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    hideIme()
                    closed = true
                    onSwitch(id)
                    onClosed()
                }
                // Status indicator dot
                card.addView(
                    View(context).apply {
                        background = HudTokens.pill(
                            context,
                            if (active) HudTokens.ACCENT else HudTokens.TEXT_MUTED,
                        )
                    },
                    LinearLayout.LayoutParams(HudTokens.dp(context, 8f), HudTokens.dp(context, 8f)).apply {
                        rightMargin = HudTokens.dp(context, 10f)
                    },
                )
                // Title + metadata
                val textCol = LinearLayout(context).apply {
                    orientation = LinearLayout.VERTICAL
                    addView(TextView(context).apply {
                        text = name
                        setTextColor(HudTokens.TEXT_PRIMARY)
                        textSize = 14.5f
                        typeface = if (active) HudTokens.SANS_BOLD else HudTokens.SANS_MEDIUM
                    })
                    if (buttonCount >= 0 && stickCount >= 0) {
                        addView(TextView(context).apply {
                            text = "$buttonCount 个按键 · $stickCount 个摇杆"
                            setTextColor(HudTokens.TEXT_MUTED)
                            textSize = 11f
                            typeface = HudTokens.SANS_REGULAR
                        })
                    }
                }
                card.addView(textCol, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
                if (active) {
                    card.addView(
                        HudComponents.badge(context, "使用中", accent = true),
                        LinearLayout.LayoutParams(
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                        ).apply {
                            rightMargin = HudTokens.dp(context, 8f)
                        },
                    )
                }
                card.addView(
                    HudIconButton(
                        context = context,
                        icon = "edit",
                        tint = HudTokens.TEXT_SECONDARY,
                        bgColor = HudTokens.CONTROL_BG,
                        borderColor = HudTokens.BORDER_SUBTLE,
                        sizeDp = 32f,
                    ) {
                        renamingId = id
                        rebuildList()
                    },
                    LinearLayout.LayoutParams(HudTokens.dp(context, 32f), HudTokens.dp(context, 32f)).apply {
                        rightMargin = if (canDelete) HudTokens.dp(context, 6f) else 0
                    },
                )
                if (canDelete) {
                    card.addView(
                        HudIconButton(
                            context = context,
                            icon = "trash",
                            tint = HudTokens.DANGER,
                            bgColor = HudTokens.DANGER_SUBTLE,
                            borderColor = HudTokens.DANGER_BORDER,
                            sizeDp = 32f,
                        ) {
                            onDelete(id)
                        },
                    )
                }
            }

            listHost.addView(
                card,
                LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    bottomMargin = HudTokens.dp(context, 8f)
                },
            )
        }

        updateCurrentButton.text = "覆盖更新「$activeName」"
    }
}
