package com.mefoxdev.vimg.app;

import android.content.Context;
import android.view.View;
import android.view.ViewGroup;

/**
 * Container that keeps its children at full size while the on-screen keyboard
 * is up. The window is in adjustResize mode, so the system shrinks this view
 * by the height of the keyboard; the children are still measured and laid out
 * at the full height and the covered height is reported as the keyboard inset.
 * The Go side then lifts the focused text field above the keyboard instead of
 * squeezing the whole layout (which would make a landscape phone "too small").
 */
public class KeyboardAwareLayout extends ViewGroup {
    /** Receives the covered height in pixels (0 when the keyboard is hidden). */
    public interface InsetListener {
        void onKeyboardInset(int px);
    }

    private InsetListener listener;
    private boolean keyboardExpected;
    private int fullHeight;
    private int lastWidth;
    private int lastInset = -1;

    public KeyboardAwareLayout(Context context) {
        super(context);
    }

    public void setInsetListener(InsetListener l) {
        listener = l;
    }

    /**
     * Tells whether a keyboard is shown or about to be. Without it a smaller
     * height is a real resize (split screen, rotation) and becomes the new
     * full height.
     */
    public void setKeyboardExpected(boolean expected) {
        if (keyboardExpected != expected) {
            keyboardExpected = expected;
            requestLayout();
        }
    }

    @Override
    protected void onMeasure(int widthSpec, int heightSpec) {
        int w = MeasureSpec.getSize(widthSpec);
        int h = MeasureSpec.getSize(heightSpec);
        if (w != lastWidth || !keyboardExpected || h > fullHeight) {
            fullHeight = h;
            lastWidth = w;
        }
        int inset = Math.max(fullHeight - h, 0);
        for (int i = 0; i < getChildCount(); i++) {
            View c = getChildAt(i);
            c.measure(MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY),
                    MeasureSpec.makeMeasureSpec(fullHeight, MeasureSpec.EXACTLY));
        }
        setMeasuredDimension(w, h);
        if (inset != lastInset) {
            lastInset = inset;
            if (listener != null) {
                listener.onKeyboardInset(inset);
            }
        }
    }

    @Override
    protected void onLayout(boolean changed, int l, int t, int r, int b) {
        for (int i = 0; i < getChildCount(); i++) {
            View c = getChildAt(i);
            c.layout(0, 0, c.getMeasuredWidth(), c.getMeasuredHeight());
        }
    }
}
