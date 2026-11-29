package com.mefoxdev.vimg.app;

import android.content.Context;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.View;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;

import com.mefoxdev.vimg.mobile.Mobile;

/**
 * Invisible view that owns the input connection of the on-screen keyboard.
 * Everything the keyboard sends is forwarded to the Go editor (Mobile.pushText
 * and Mobile.pushKey); nothing is stored here, the text lives in the Go field.
 */
public class SoftKeyboardView extends View {
    // Key codes of Mobile.pushKey (mobile.PushKey in Go).
    static final int BACKSPACE = 1, DELETE = 2, ENTER = 3, LEFT = 4, RIGHT = 5, HOME = 6, END = 7, ESCAPE = 8;

    private boolean numeric;

    public SoftKeyboardView(Context context) {
        super(context);
        setFocusable(true);
        setFocusableInTouchMode(true);
    }

    /** Number keyboard for numeric fields, plain text without suggestions otherwise. */
    public void setNumeric(boolean numeric) {
        this.numeric = numeric;
    }

    @Override
    public boolean onCheckIsTextEditor() {
        return true;
    }

    @Override
    public InputConnection onCreateInputConnection(EditorInfo outAttrs) {
        if (numeric) {
            outAttrs.inputType = InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_FLAG_SIGNED;
        } else {
            // VISIBLE_PASSWORD + NO_SUGGESTIONS: keyboards send plain commits,
            // without composing words, autocorrect or learning.
            outAttrs.inputType = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
                    | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD;
        }
        outAttrs.imeOptions = EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI
                | EditorInfo.IME_FLAG_NO_FULLSCREEN;
        outAttrs.initialSelStart = 0;
        outAttrs.initialSelEnd = 0;
        return new Connection(this);
    }

    /** Maps an Android key code to a Mobile.pushKey code, or 0. */
    static int keyFor(int keyCode) {
        switch (keyCode) {
            case KeyEvent.KEYCODE_DEL: return BACKSPACE;
            case KeyEvent.KEYCODE_FORWARD_DEL: return DELETE;
            case KeyEvent.KEYCODE_ENTER:
            case KeyEvent.KEYCODE_NUMPAD_ENTER: return ENTER;
            case KeyEvent.KEYCODE_DPAD_LEFT: return LEFT;
            case KeyEvent.KEYCODE_DPAD_RIGHT: return RIGHT;
            case KeyEvent.KEYCODE_MOVE_HOME: return HOME;
            case KeyEvent.KEYCODE_MOVE_END: return END;
            case KeyEvent.KEYCODE_ESCAPE: return ESCAPE;
            default: return 0;
        }
    }

    private static void keys(int code, int n) {
        for (int i = 0; i < n; i++) {
            Mobile.pushKey(code);
        }
    }

    private static final class Connection extends BaseInputConnection {
        /** Text of the current composing region that was already sent to Go. */
        private String composing = "";

        Connection(View target) {
            super(target, false);
        }

        /** Replaces the composing text sent so far: backspaces over the changed tail, then the new tail. */
        private void replaceComposing(String text) {
            int common = 0;
            int max = Math.min(composing.length(), text.length());
            while (common < max && composing.charAt(common) == text.charAt(common)) {
                common++;
            }
            keys(BACKSPACE, composing.codePointCount(common, composing.length()));
            if (common < text.length()) {
                Mobile.pushText(text.substring(common));
            }
            composing = text;
        }

        @Override
        public boolean commitText(CharSequence text, int newCursorPosition) {
            replaceComposing(text.toString());
            composing = "";
            return true;
        }

        @Override
        public boolean setComposingText(CharSequence text, int newCursorPosition) {
            replaceComposing(text.toString());
            return true;
        }

        @Override
        public boolean finishComposingText() {
            composing = "";
            return true;
        }

        @Override
        public boolean deleteSurroundingText(int beforeLength, int afterLength) {
            composing = "";
            keys(BACKSPACE, beforeLength);
            keys(DELETE, afterLength);
            return true;
        }

        @Override
        public boolean deleteSurroundingTextInCodePoints(int beforeLength, int afterLength) {
            return deleteSurroundingText(beforeLength, afterLength);
        }

        @Override
        public boolean sendKeyEvent(KeyEvent event) {
            if (event.getAction() != KeyEvent.ACTION_DOWN) {
                return true;
            }
            int code = keyFor(event.getKeyCode());
            if (code != 0) {
                composing = "";
                Mobile.pushKey(code);
                return true;
            }
            int ch = event.getUnicodeChar();
            if (ch != 0 && (event.getMetaState() & (KeyEvent.META_CTRL_ON | KeyEvent.META_ALT_ON)) == 0) {
                Mobile.pushText(new String(Character.toChars(ch)));
            }
            return true;
        }

        @Override
        public boolean performEditorAction(int editorAction) {
            // Done, Go, Next, Send... all end the edit like Enter.
            composing = "";
            Mobile.pushKey(ENTER);
            return true;
        }

        @Override
        public CharSequence getTextBeforeCursor(int n, int flags) {
            return "";
        }

        @Override
        public CharSequence getTextAfterCursor(int n, int flags) {
            return "";
        }

        @Override
        public CharSequence getSelectedText(int flags) {
            return "";
        }
    }
}
