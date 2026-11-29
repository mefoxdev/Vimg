package com.mefoxdev.vimg.app;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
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
    private EbitenView view;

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
        view = new EbitenView(this);
        setContentView(view);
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
    protected void onPause() {
        super.onPause();
        view.suspendGame();
    }

    @Override
    protected void onResume() {
        super.onResume();
        view.resumeGame();
    }
}
