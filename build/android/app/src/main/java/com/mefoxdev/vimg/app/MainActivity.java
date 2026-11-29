package com.mefoxdev.vimg.app;

import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.view.ViewGroup;
import android.view.inputmethod.InputMethodManager;
import android.provider.OpenableColumns;
import android.database.Cursor;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;

import com.mefoxdev.vimg.mobile.EbitenView;
import com.mefoxdev.vimg.mobile.Mobile;

/** Hosts the Ebitengine view; the Go side is the Vimg editor. */
public class MainActivity extends Activity {
    private static final long POLL_MS = 50;

    private EbitenView view;
    private KeyboardAwareLayout root;
    private SoftKeyboardView keys;
    private InputMethodManager imm;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private boolean keyboardWanted;
    private boolean lastNumeric;
    private long lastSeq = -1;
    private DocumentPicker picker;

    /** Follows the Go side: shows the keyboard while a text field has the focus, hides it otherwise. */
    private final Runnable poll = new Runnable() {
        @Override
        public void run() {
            syncKeyboard();
            handler.postDelayed(this, POLL_MS);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        // Images live in the app's folder that file managers can reach
        // (Android/data/<app>/files), without any storage permission.
        File dir = getExternalFilesDir(null);
        if (dir == null) {
            dir = getFilesDir();
        }
        dir.mkdirs();
        Mobile.setFilesDir(dir.getAbsolutePath());
        // Exported PNG files go to the gallery (Pictures/Vimg), not to the app folder.
        Mobile.setExporter(new PngExporter(this));
        // Open and Save As use the system file picker (any place on the phone).
        picker = new DocumentPicker(this);
        Mobile.setFilePicker(picker);
        imm = (InputMethodManager) getSystemService(INPUT_METHOD_SERVICE);
        view = new EbitenView(this);
        keys = new SoftKeyboardView(this);
        root = new KeyboardAwareLayout(this);
        root.addView(view, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        root.addView(keys, new ViewGroup.LayoutParams(1, 1));
        root.setInsetListener(new KeyboardAwareLayout.InsetListener() {
            @Override
            public void onKeyboardInset(int px) {
                Mobile.setKeyboardInset(px);
            }
        });
        setContentView(root);
        open(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        open(intent);
    }

    /** Copies the file of a VIEW intent into the cache and hands its path to the editor. */
    private void open(Intent intent) {
        if (intent == null || !Intent.ACTION_VIEW.equals(intent.getAction()) || intent.getData() == null) {
            return;
        }
        Uri uri = intent.getData();
        String name = "opened";
        try (Cursor c = getContentResolver().query(uri, null, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                int i = c.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                if (i >= 0 && c.getString(i) != null) {
                    name = new File(c.getString(i)).getName();
                }
            }
        } catch (Exception ignored) {
        }
        File out = new File(new File(getCacheDir(), "open"), name);
        out.getParentFile().mkdirs();
        try (InputStream in = getContentResolver().openInputStream(uri);
             OutputStream os = new FileOutputStream(out)) {
            byte[] buf = new byte[16384];
            long total = 0;
            int n;
            while (in != null && (n = in.read(buf)) > 0) {
                total += n;
                if (total > 32L * 1024 * 1024) { // the editor refuses bigger files anyway
                    return;
                }
                os.write(buf, 0, n);
            }
        } catch (Exception e) {
            return;
        }
        Mobile.openFile(out.getAbsolutePath());
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        picker.onResult(requestCode, resultCode, data);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == PngExporter.REQUEST_STORAGE) {
            // on a grant the editor repeats the export that waited
            Mobile.exportPermission(grantResults.length > 0 && grantResults[0] == PackageManager.PERMISSION_GRANTED);
        }
    }

    private void syncKeyboard() {
        boolean wants = Mobile.wantsText();
        if (wants) {
            boolean numeric = Mobile.textNumeric();
            long seq = Mobile.showSeq();
            boolean first = !keyboardWanted;
            if (first || numeric != lastNumeric) {
                keyboardWanted = true;
                lastNumeric = numeric;
                keys.setNumeric(numeric);
                root.setKeyboardExpected(true);
                keys.requestFocus();
                imm.restartInput(keys);
                imm.showSoftInput(keys, 0);
            } else if (seq != lastSeq) {
                keys.requestFocus();
                imm.showSoftInput(keys, 0);
            }
            lastSeq = seq;
        } else if (keyboardWanted) {
            hideKeyboard();
        }
    }

    private void hideKeyboard() {
        keyboardWanted = false;
        imm.hideSoftInputFromWindow(keys.getWindowToken(), 0);
        root.setKeyboardExpected(false);
        view.requestFocus();
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(poll);
        if (keyboardWanted) {
            hideKeyboard();
        }
        view.suspendGame();
    }

    @Override
    protected void onResume() {
        super.onResume();
        view.resumeGame();
        handler.post(poll);
    }
}
