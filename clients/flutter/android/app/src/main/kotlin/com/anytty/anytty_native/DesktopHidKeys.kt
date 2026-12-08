package com.anytty.app

import android.view.KeyEvent
import org.json.JSONArray
import org.json.JSONObject

/**
 * Pure-Kotlin USB HID key mapping, action formatting and IME delta helpers.
 * Kept free of UI dependencies so JVM unit tests can exercise it directly.
 */
internal object DesktopHidKeys {
    const val MOD_CTRL = 0xe0
    const val MOD_SHIFT = 0xe1
    const val MOD_ALT = 0xe2
    const val MOD_META = 0xe3

    data class QuickKey(val label: String, val hid: Int)

    /** Quick-access keys shown in the native keyboard bar and editor key picker. */
    val KEYBOARD_QUICK_KEYS: List<QuickKey> = listOf(
        QuickKey("Esc", 0x29),
        QuickKey("Tab", 0x2b),
        QuickKey("↑", 0x52),
        QuickKey("↓", 0x51),
        QuickKey("←", 0x50),
        QuickKey("→", 0x4f),
        QuickKey("Del", 0x4c),
        QuickKey("Home", 0x4a),
        QuickKey("End", 0x4d),
        QuickKey("PgUp", 0x4b),
        QuickKey("PgDn", 0x4e),
    )

    val EDITOR_COMMON_KEYS: List<QuickKey> = listOf(
        QuickKey("W", 0x1a),
        QuickKey("A", 0x04),
        QuickKey("S", 0x16),
        QuickKey("D", 0x07),
        QuickKey("Space", 0x2c),
        QuickKey("Enter", 0x28),
        QuickKey("Esc", 0x29),
        QuickKey("Tab", 0x2b),
        QuickKey("E", 0x08),
        QuickKey("Q", 0x14),
        QuickKey("R", 0x15),
        QuickKey("F", 0x09),
        QuickKey("Shift", 0xe1),
        QuickKey("Ctrl", 0xe0),
        QuickKey("Alt", 0xe2),
        QuickKey("1", 0x1e),
        QuickKey("2", 0x1f),
        QuickKey("3", 0x20),
        QuickKey("4", 0x21),
        QuickKey("↑", 0x52),
        QuickKey("↓", 0x51),
        QuickKey("←", 0x50),
        QuickKey("→", 0x4f),
        QuickKey("Bksp", 0x2a),
    )

    private val hidNames: Map<Int, String> = mapOf(
        0x04 to "A", 0x05 to "B", 0x06 to "C", 0x07 to "D", 0x08 to "E",
        0x09 to "F", 0x0a to "G", 0x0b to "H", 0x0c to "I", 0x0d to "J",
        0x0e to "K", 0x0f to "L", 0x10 to "M", 0x11 to "N", 0x12 to "O",
        0x13 to "P", 0x14 to "Q", 0x15 to "R", 0x16 to "S", 0x17 to "T",
        0x18 to "U", 0x19 to "V", 0x1a to "W", 0x1b to "X", 0x1c to "Y",
        0x1d to "Z",
        0x1e to "1", 0x1f to "2", 0x20 to "3", 0x21 to "4", 0x22 to "5",
        0x23 to "6", 0x24 to "7", 0x25 to "8", 0x26 to "9", 0x27 to "0",
        0x28 to "Enter", 0x29 to "Esc", 0x2a to "Bksp", 0x2b to "Tab",
        0x2c to "Space", 0x2d to "-", 0x2e to "=", 0x2f to "[", 0x30 to "]",
        0x31 to "\\", 0x33 to ";", 0x34 to "'", 0x35 to "`", 0x36 to ",",
        0x37 to ".", 0x38 to "/", 0x39 to "Caps",
        0x3a to "F1", 0x3b to "F2", 0x3c to "F3", 0x3d to "F4",
        0x3e to "F5", 0x3f to "F6", 0x40 to "F7", 0x41 to "F8",
        0x42 to "F9", 0x43 to "F10", 0x44 to "F11", 0x45 to "F12",
        0x49 to "Ins", 0x4a to "Home", 0x4b to "PgUp", 0x4c to "Del",
        0x4d to "End", 0x4e to "PgDn",
        0x4f to "→", 0x50 to "←", 0x51 to "↓", 0x52 to "↑",
        0xe0 to "Ctrl", 0xe1 to "Shift", 0xe2 to "Alt", 0xe3 to "Meta",
        0xe4 to "RCtrl", 0xe5 to "RShift", 0xe6 to "RAlt", 0xe7 to "RMeta",
    )

    private val nameToHid: Map<String, Int> = buildMap {
        for ((code, name) in hidNames) {
            put(name.lowercase(), code)
        }
        put("backspace", 0x2a)
        put("delete", 0x4c)
        put("return", 0x28)
        put("escape", 0x29)
        put("up", 0x52)
        put("down", 0x51)
        put("left", 0x50)
        put("right", 0x4f)
        put("cmd", 0xe3)
        put("win", 0xe3)
        put("super", 0xe3)
    }

    fun isModifierHid(hid: Int): Boolean = hid in 0xe0..0xe7

    fun isModifierKeyCode(keyCode: Int): Boolean = when (keyCode) {
        KeyEvent.KEYCODE_SHIFT_LEFT,
        KeyEvent.KEYCODE_SHIFT_RIGHT,
        KeyEvent.KEYCODE_CTRL_LEFT,
        KeyEvent.KEYCODE_CTRL_RIGHT,
        KeyEvent.KEYCODE_ALT_LEFT,
        KeyEvent.KEYCODE_ALT_RIGHT,
        KeyEvent.KEYCODE_META_LEFT,
        KeyEvent.KEYCODE_META_RIGHT,
        -> true
        else -> false
    }

    fun androidKeyCodeToHid(keyCode: Int): Int = when (keyCode) {
        in KeyEvent.KEYCODE_A..KeyEvent.KEYCODE_Z -> 0x04 + (keyCode - KeyEvent.KEYCODE_A)
        in KeyEvent.KEYCODE_1..KeyEvent.KEYCODE_9 -> 0x1e + (keyCode - KeyEvent.KEYCODE_1)
        KeyEvent.KEYCODE_0 -> 0x27
        in KeyEvent.KEYCODE_F1..KeyEvent.KEYCODE_F12 -> 0x3a + (keyCode - KeyEvent.KEYCODE_F1)
        KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> 0x28
        KeyEvent.KEYCODE_ESCAPE -> 0x29
        KeyEvent.KEYCODE_DEL -> 0x2a
        KeyEvent.KEYCODE_TAB -> 0x2b
        KeyEvent.KEYCODE_SPACE -> 0x2c
        KeyEvent.KEYCODE_MINUS -> 0x2d
        KeyEvent.KEYCODE_EQUALS -> 0x2e
        KeyEvent.KEYCODE_LEFT_BRACKET -> 0x2f
        KeyEvent.KEYCODE_RIGHT_BRACKET -> 0x30
        KeyEvent.KEYCODE_BACKSLASH -> 0x31
        KeyEvent.KEYCODE_SEMICOLON -> 0x33
        KeyEvent.KEYCODE_APOSTROPHE -> 0x34
        KeyEvent.KEYCODE_GRAVE -> 0x35
        KeyEvent.KEYCODE_COMMA -> 0x36
        KeyEvent.KEYCODE_PERIOD -> 0x37
        KeyEvent.KEYCODE_SLASH -> 0x38
        KeyEvent.KEYCODE_CAPS_LOCK -> 0x39
        KeyEvent.KEYCODE_INSERT -> 0x49
        KeyEvent.KEYCODE_MOVE_HOME -> 0x4a
        KeyEvent.KEYCODE_PAGE_UP -> 0x4b
        KeyEvent.KEYCODE_FORWARD_DEL -> 0x4c
        KeyEvent.KEYCODE_MOVE_END -> 0x4d
        KeyEvent.KEYCODE_PAGE_DOWN -> 0x4e
        KeyEvent.KEYCODE_DPAD_RIGHT -> 0x4f
        KeyEvent.KEYCODE_DPAD_LEFT -> 0x50
        KeyEvent.KEYCODE_DPAD_DOWN -> 0x51
        KeyEvent.KEYCODE_DPAD_UP -> 0x52
        KeyEvent.KEYCODE_CTRL_LEFT -> 0xe0
        KeyEvent.KEYCODE_SHIFT_LEFT -> 0xe1
        KeyEvent.KEYCODE_ALT_LEFT -> 0xe2
        KeyEvent.KEYCODE_META_LEFT -> 0xe3
        KeyEvent.KEYCODE_CTRL_RIGHT -> 0xe4
        KeyEvent.KEYCODE_SHIFT_RIGHT -> 0xe5
        KeyEvent.KEYCODE_ALT_RIGHT -> 0xe6
        KeyEvent.KEYCODE_META_RIGHT -> 0xe7
        else -> 0
    }

    fun hidKeyName(hid: Int): String =
        hidNames[hid] ?: "0x${hid.toString(16)}"

    fun parseManualHid(raw: String): Int? {
        val text = raw.trim()
        if (text.isEmpty()) return null
        if (text.startsWith("0x", ignoreCase = true)) {
            return text.substring(2).toIntOrNull(16)?.takeIf { it in 1..0xff }
        }
        nameToHid[text.lowercase()]?.let { return it }
        if (text.length == 1) {
            val ch = text[0]
            return when {
                ch in 'a'..'z' -> 0x04 + (ch - 'a')
                ch in 'A'..'Z' -> 0x04 + (ch - 'A')
                ch in '1'..'9' -> 0x1e + (ch - '1')
                ch == '0' -> 0x27
                ch == ' ' -> 0x2c
                ch == '-' -> 0x2d
                ch == '=' -> 0x2e
                ch == '[' -> 0x2f
                ch == ']' -> 0x30
                ch == '\\' -> 0x31
                ch == ';' -> 0x33
                ch == '\'' -> 0x34
                ch == '`' -> 0x35
                ch == ',' -> 0x36
                ch == '.' -> 0x37
                ch == '/' -> 0x38
                else -> null
            }
        }
        return text.toIntOrNull()?.takeIf { it in 1..0xff }
    }

    fun actionSummary(action: JSONObject?): String {
        if (action == null) return "未绑定"
        return when (action.optString("kind", "key")) {
            "mouse" -> when (action.optString("button", "left")) {
                "middle" -> "鼠标中键"
                "right" -> "鼠标右键"
                else -> "鼠标左键"
            }
            "text" -> {
                val t = action.optString("text", "")
                if (t.isEmpty()) "文本 (空)"
                else if (t.length <= 16) "\"$t\""
                else "\"${t.substring(0, 14)}…\""
            }
            "macro" -> {
                val keys = action.optJSONArray("keys")
                if (keys == null || keys.length() == 0) "宏 (空)"
                else buildString {
                    for (i in 0 until keys.length()) {
                        if (i > 0) append(" → ")
                        append(hidKeyName(keys.optInt(i)))
                    }
                }
            }
            else -> {
                val code = action.optInt("keyCode", 0)
                val mods = action.optJSONArray("modifiers")
                val parts = ArrayList<String>()
                if (mods != null) {
                    for (i in 0 until mods.length()) {
                        parts += hidKeyName(mods.optInt(i))
                    }
                }
                parts += hidKeyName(code)
                parts.joinToString("+")
            }
        }
    }

    fun keyActionMap(hid: Int, modifiers: List<Int> = emptyList()): Map<String, Any> = buildMap {
        put("kind", "key")
        put("keyCode", hid)
        if (modifiers.isNotEmpty()) put("modifiers", modifiers)
    }

    fun mouseActionMap(button: String): Map<String, Any> = mapOf(
        "kind" to "mouse",
        "button" to button,
    )

    fun textActionMap(text: String): Map<String, Any> = mapOf(
        "kind" to "text",
        "text" to text,
    )

    fun macroActionMap(keys: List<Int>, delayMs: Int = 40): Map<String, Any> = mapOf(
        "kind" to "macro",
        "keys" to keys,
        "delayMs" to delayMs.coerceIn(0, 1000),
    )

    fun actionJsonToMap(action: JSONObject?): Map<String, Any> {
        if (action == null) return keyActionMap(0x2c)
        return when (action.optString("kind", "key")) {
            "mouse" -> mouseActionMap(action.optString("button", "left"))
            "text" -> textActionMap(action.optString("text", ""))
            "macro" -> {
                val keys = intList(action.optJSONArray("keys"))
                macroActionMap(keys, action.optInt("delayMs", 40))
            }
            else -> keyActionMap(
                action.optInt("keyCode", 0x2c),
                intList(action.optJSONArray("modifiers")),
            )
        }
    }

    fun intList(array: JSONArray?): List<Int> {
        if (array == null) return emptyList()
        val out = ArrayList<Int>(array.length())
        for (i in 0 until array.length()) out += array.optInt(i)
        return out
    }

    /** Computes (removedChars, insertedText) between two snapshots of an input field. */
    fun computeTextDelta(previous: String, current: String): Pair<Int, String> {
        if (current == previous) return 0 to ""
        var prefix = 0
        val minLength = minOf(current.length, previous.length)
        while (prefix < minLength && current[prefix] == previous[prefix]) {
            prefix++
        }
        val removed = previous.length - prefix
        val inserted = current.substring(prefix)
        return removed to inserted
    }
}
