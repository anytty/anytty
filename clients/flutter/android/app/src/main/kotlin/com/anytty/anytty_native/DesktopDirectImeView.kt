package com.anytty.app

import android.content.Context
import android.os.Build
import android.text.Editable
import android.text.InputType
import android.text.Selection
import android.view.KeyEvent
import android.view.View
import android.view.ViewTreeObserver
import android.view.Window
import android.view.inputmethod.BaseInputConnection
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputMethodManager
import android.view.inputmethod.TextAttribute
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat

/**
 * Invisible 1x1 direct IME passthrough view for Android desktop sessions.
 *
 * Unlike a compose bar, this view renders NO visible input box and absorbs NO
 * touches on the remote desktop. Opening it directly raises the user's system
 * keyboard / IME (Chinese Pinyin, English, swipe, voice-to-text dictation, and
 * hardware keyboards) and streams committed text, voice revisions, backspaces,
 * Enter, and control keys straight to the remote host in real time.
 */
internal class DesktopDirectImeView(
    context: Context,
    private val onDelta: (removed: Int, inserted: String) -> Unit,
    private val onEnter: () -> Unit,
    private val onKeyTap: (hid: Int, modifiers: List<Int>) -> Unit,
    private val onClosed: () -> Unit,
) : View(context) {
    private var hostWindow: Window? = null
    private var active = false
    private var closed = false
    private var imeHasShown = false
    private var imeOpenStartedAtMs = 0L

    private val globalLayoutListener = ViewTreeObserver.OnGlobalLayoutListener {
        checkImeVisibility()
    }

    init {
        id = generateViewId()
        isFocusable = true
        isFocusableInTouchMode = true
        isClickable = false
        alpha = 0.01f
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS

        ViewCompat.setOnApplyWindowInsetsListener(this) { _, insets ->
            handleWindowInsets(insets)
            insets
        }
    }

    fun attachWindow(window: Window?) {
        hostWindow = window
    }

    fun open() {
        if (closed) return
        active = true
        imeHasShown = false
        imeOpenStartedAtMs = System.currentTimeMillis()
        post { showSoftKeyboard() }
        postDelayed({
            if (!closed && active && !isImeVisible()) {
                showSoftKeyboard()
            }
        }, 140)
        postDelayed({
            if (!closed && active && !isImeVisible()) {
                showSoftKeyboard()
            }
        }, 340)
    }

    fun hideIme() {
        active = false
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        val token = windowToken
        if (token != null) {
            imm.hideSoftInputFromWindow(token, 0)
        }
        clearFocus()
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, this).hide(WindowInsetsCompat.Type.ime())
        }
    }

    fun close() {
        if (closed) return
        closed = true
        hideIme()
        onClosed()
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        viewTreeObserver.addOnGlobalLayoutListener(globalLayoutListener)
        if (!closed && active) {
            post { showSoftKeyboard() }
        }
    }

    override fun onDetachedFromWindow() {
        viewTreeObserver.removeOnGlobalLayoutListener(globalLayoutListener)
        super.onDetachedFromWindow()
    }

    override fun onCheckIsTextEditor(): Boolean = true

    override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection {
        // Keep suggestions & multi-line enabled so Chinese Pinyin candidate bars,
        // swipe typing, and Android voice-to-text dictation buttons remain
        // available on Gboard, Sogou, Baidu, Xiaomi, WeChat IME, and iFlytek.
        outAttrs.inputType = InputType.TYPE_CLASS_TEXT or
            InputType.TYPE_TEXT_VARIATION_NORMAL or
            InputType.TYPE_TEXT_FLAG_MULTI_LINE
        // Never allow Android's full-screen extract EditText in landscape mode.
        outAttrs.imeOptions = EditorInfo.IME_ACTION_NONE or
            EditorInfo.IME_FLAG_NO_FULLSCREEN or
            EditorInfo.IME_FLAG_NO_EXTRACT_UI
        outAttrs.initialSelStart = 0
        outAttrs.initialSelEnd = 0
        return DirectInputConnection()
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean =
        handleKeyEvent(event, editable = null) || super.onKeyDown(keyCode, event)

    override fun onKeyUp(keyCode: Int, event: KeyEvent): Boolean =
        handleKeyEvent(event, editable = null) || super.onKeyUp(keyCode, event)

    private fun checkImeVisibility() {
        val insets = ViewCompat.getRootWindowInsets(this)
            ?: hostWindow?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
            ?: return
        handleWindowInsets(insets)
    }

    private fun handleWindowInsets(insets: WindowInsetsCompat) {
        if (closed || !active) return
        val visible = insets.isVisible(WindowInsetsCompat.Type.ime())
        if (visible) {
            imeHasShown = true
            return
        }
        // Once the system keyboard has appeared and the user subsequently hides
        // it (via the keyboard's down button or system Back gesture), close our
        // passthrough session cleanly so Flutter state stays in sync.
        if (imeHasShown && System.currentTimeMillis() - imeOpenStartedAtMs > 450L) {
            close()
        }
    }

    private fun isImeVisible(): Boolean {
        val insets = ViewCompat.getRootWindowInsets(this)
            ?: hostWindow?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
            ?: return false
        return insets.isVisible(WindowInsetsCompat.Type.ime())
    }

    @Suppress("DEPRECATION")
    private fun showSoftKeyboard() {
        if (closed || !active) return
        isFocusable = true
        isFocusableInTouchMode = true
        requestFocusFromTouch()
        requestFocus()
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.restartInput(this)
        imm.showSoftInput(this, InputMethodManager.SHOW_FORCED)
        hostWindow?.let { win ->
            WindowInsetsControllerCompat(win, this).show(WindowInsetsCompat.Type.ime())
        }
    }

    private fun emitCommittedText(removed: Int, rawText: String) {
        if (closed) return
        if (rawText.isEmpty()) {
            if (removed > 0) {
                onDelta(removed, "")
            }
            return
        }
        val normalized = rawText.replace("\r\n", "\n").replace('\r', '\n')
        if (!normalized.contains('\n')) {
            onDelta(removed, normalized)
            return
        }
        val parts = normalized.split('\n')
        for (i in parts.indices) {
            val part = parts[i]
            val rem = if (i == 0) removed else 0
            if (rem > 0 || part.isNotEmpty()) {
                onDelta(rem, part)
            }
            if (i < parts.lastIndex) {
                onEnter()
            }
        }
    }

    private fun extractModifiers(event: KeyEvent): List<Int> {
        val mods = ArrayList<Int>(4)
        if (event.isCtrlPressed) mods += DesktopHidKeys.MOD_CTRL
        if (event.isAltPressed) mods += DesktopHidKeys.MOD_ALT
        if (event.isShiftPressed) mods += DesktopHidKeys.MOD_SHIFT
        if (event.isMetaPressed) mods += DesktopHidKeys.MOD_META
        return mods
    }

    private fun handleKeyEvent(event: KeyEvent, editable: Editable?): Boolean {
        val keyCode = event.keyCode
        // Never swallow Back or hardware volume/media keys.
        if (keyCode == KeyEvent.KEYCODE_BACK ||
            keyCode == KeyEvent.KEYCODE_VOLUME_UP ||
            keyCode == KeyEvent.KEYCODE_VOLUME_DOWN ||
            keyCode == KeyEvent.KEYCODE_VOLUME_MUTE
        ) {
            return false
        }
        if (DesktopHidKeys.isModifierKeyCode(keyCode)) {
            return false
        }
        if (event.action != KeyEvent.ACTION_DOWN && event.action != KeyEvent.ACTION_UP) {
            return false
        }

        val hasShortcutMod = event.isCtrlPressed || event.isAltPressed || event.isMetaPressed

        if (keyCode == KeyEvent.KEYCODE_DEL) {
            // If the IME still has composing/buffered text locally, let
            // BaseInputConnection edit it instead of backspacing on the host.
            if (editable != null && editable.isNotEmpty()) {
                return false
            }
            if (event.action == KeyEvent.ACTION_DOWN) {
                onKeyTap(0x2a, extractModifiers(event))
            }
            return true
        }

        if (keyCode == KeyEvent.KEYCODE_ENTER || keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER) {
            if (event.action == KeyEvent.ACTION_DOWN) {
                val mods = extractModifiers(event)
                if (mods.isEmpty()) {
                    onEnter()
                } else {
                    onKeyTap(0x28, mods)
                }
            }
            return true
        }

        val hid = DesktopHidKeys.androidKeyCodeToHid(keyCode)
        val isControlKey = keyCode in CONTROL_KEY_CODES ||
            keyCode in KeyEvent.KEYCODE_F1..KeyEvent.KEYCODE_F12
        if (hid > 0 && (isControlKey || hasShortcutMod)) {
            if (event.action == KeyEvent.ACTION_DOWN) {
                onKeyTap(hid, extractModifiers(event))
            }
            return true
        }

        val unicode = event.unicodeChar
        if (unicode > 0 && Character.isValidCodePoint(unicode)) {
            if (event.action == KeyEvent.ACTION_DOWN) {
                emitCommittedText(0, String(Character.toChars(unicode)))
            }
            return true
        }

        if (hid > 0) {
            if (event.action == KeyEvent.ACTION_DOWN) {
                onKeyTap(hid, extractModifiers(event))
            }
            return true
        }

        return false
    }

    private inner class DirectInputConnection :
        BaseInputConnection(this@DesktopDirectImeView, true) {
        private var batchDepth = 0
        private var pendingBackspaces = 0

        override fun beginBatchEdit(): Boolean {
            batchDepth++
            return super.beginBatchEdit()
        }

        override fun endBatchEdit(): Boolean {
            val result = super.endBatchEdit()
            if (batchDepth > 0) {
                batchDepth--
            }
            if (batchDepth == 0) {
                flushIfReady()
            }
            return result
        }

        override fun setComposingText(text: CharSequence?, newCursorPosition: Int): Boolean {
            val ok = super.setComposingText(text ?: "", newCursorPosition)
            // Keep composing text local while user types Pinyin or dictates
            // partial speech so we never leak raw Pinyin letters to the host.
            if (batchDepth == 0 && !hasComposingSpan()) {
                flushIfReady()
            }
            return ok
        }

        override fun commitText(text: CharSequence?, newCursorPosition: Int): Boolean {
            val ok = super.commitText(text ?: "", newCursorPosition)
            if (batchDepth == 0) {
                flushIfReady()
            }
            return ok
        }

        override fun commitText(
            text: CharSequence,
            newCursorPosition: Int,
            textAttribute: TextAttribute?,
        ): Boolean {
            val ok = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                super.commitText(text, newCursorPosition, textAttribute)
            } else {
                super.commitText(text, newCursorPosition)
            }
            if (batchDepth == 0) {
                flushIfReady()
            }
            return ok
        }

        override fun finishComposingText(): Boolean {
            val ok = super.finishComposingText()
            if (batchDepth == 0) {
                flushIfReady()
            }
            return ok
        }

        override fun replaceText(
            start: Int,
            end: Int,
            text: CharSequence,
            newCursorPosition: Int,
            textAttribute: TextAttribute?,
        ): Boolean {
            val content = editable
            if (content != null && content.isEmpty() && end > start) {
                // Voice/autocorrect IME asked to replace text that was already
                // flushed to the remote host: convert the replaced length into
                // remote backspaces and send the replacement text atomically.
                val removeCount = (end - start).coerceAtMost(MAX_DELETE_REPEAT)
                pendingBackspaces = (pendingBackspaces + removeCount).coerceAtMost(MAX_DELETE_REPEAT)
                content.append(text)
                Selection.setSelection(content, content.length)
                if (batchDepth == 0) {
                    flushIfReady()
                }
                return true
            }
            val ok = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                super.replaceText(start, end, text, newCursorPosition, textAttribute)
            } else {
                commitText(text, newCursorPosition)
            }
            if (batchDepth == 0) {
                flushIfReady()
            }
            return ok
        }

        override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean =
            deleteSurrounding(beforeLength, afterLength, inCodePoints = false)

        override fun deleteSurroundingTextInCodePoints(
            beforeLength: Int,
            afterLength: Int,
        ): Boolean = deleteSurrounding(beforeLength, afterLength, inCodePoints = true)

        override fun performEditorAction(actionCode: Int): Boolean {
            flushIfReady(forceFinishComposing = true)
            onEnter()
            return true
        }

        override fun sendKeyEvent(event: KeyEvent): Boolean {
            if (event.keyCode == KeyEvent.KEYCODE_ENTER || event.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER) {
                if (event.action == KeyEvent.ACTION_DOWN) {
                    flushIfReady(forceFinishComposing = true)
                }
            }
            if (handleKeyEvent(event, editable)) {
                return true
            }
            return super.sendKeyEvent(event)
        }

        private fun deleteSurrounding(
            beforeLength: Int,
            afterLength: Int,
            inCodePoints: Boolean,
        ): Boolean {
            val content = editable
            if (content != null && content.isNotEmpty()) {
                val selStart = Selection.getSelectionStart(content).coerceIn(0, content.length)
                val localAvailable = if (inCodePoints) {
                    Character.codePointCount(content, 0, selStart)
                } else {
                    selStart
                }
                val ok = if (inCodePoints) {
                    super.deleteSurroundingTextInCodePoints(beforeLength, afterLength)
                } else {
                    super.deleteSurroundingText(beforeLength, afterLength)
                }
                val overflow = (beforeLength - localAvailable).coerceAtLeast(0)
                if (overflow > 0) {
                    pendingBackspaces = (pendingBackspaces + overflow).coerceAtMost(MAX_DELETE_REPEAT)
                    if (batchDepth == 0) {
                        flushIfReady()
                    }
                }
                return ok
            }

            // Editable is empty: forward backspaces directly to the remote host
            // (covers normal Backspace taps and voice-input word revisions).
            val count = when {
                beforeLength > 0 -> beforeLength
                beforeLength == 0 && afterLength == 0 -> 1
                else -> 0
            }.coerceAtMost(MAX_DELETE_REPEAT)
            if (count > 0) {
                pendingBackspaces = (pendingBackspaces + count).coerceAtMost(MAX_DELETE_REPEAT)
                if (batchDepth == 0) {
                    flushIfReady()
                }
            }
            return true
        }

        private fun hasComposingSpan(): Boolean {
            val content = editable ?: return false
            val start = getComposingSpanStart(content)
            val end = getComposingSpanEnd(content)
            return start >= 0 && end > start
        }

        private fun flushIfReady(forceFinishComposing: Boolean = false) {
            val content = editable
            if (forceFinishComposing && content != null && hasComposingSpan()) {
                removeComposingSpans(content)
            }
            if (content != null && hasComposingSpan()) {
                // Wait for IME to commit or finish composing before sending
                // buffered text; still flush any standalone backspaces.
                if (pendingBackspaces > 0) {
                    val rem = pendingBackspaces
                    pendingBackspaces = 0
                    emitCommittedText(rem, "")
                }
                return
            }
            val text = content?.toString().orEmpty()
            content?.clear()
            val rem = pendingBackspaces
            pendingBackspaces = 0
            if (rem > 0 || text.isNotEmpty()) {
                emitCommittedText(rem, text)
            }
        }
    }

    private companion object {
        const val MAX_DELETE_REPEAT = 64

        val CONTROL_KEY_CODES = setOf(
            KeyEvent.KEYCODE_ESCAPE,
            KeyEvent.KEYCODE_TAB,
            KeyEvent.KEYCODE_FORWARD_DEL,
            KeyEvent.KEYCODE_INSERT,
            KeyEvent.KEYCODE_MOVE_HOME,
            KeyEvent.KEYCODE_MOVE_END,
            KeyEvent.KEYCODE_PAGE_UP,
            KeyEvent.KEYCODE_PAGE_DOWN,
            KeyEvent.KEYCODE_DPAD_UP,
            KeyEvent.KEYCODE_DPAD_DOWN,
            KeyEvent.KEYCODE_DPAD_LEFT,
            KeyEvent.KEYCODE_DPAD_RIGHT,
        )
    }
}
