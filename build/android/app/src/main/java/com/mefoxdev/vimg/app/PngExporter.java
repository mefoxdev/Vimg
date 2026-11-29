package com.mefoxdev.vimg.app;

import android.Manifest;
import android.app.Activity;
import android.content.ContentResolver;
import android.content.ContentValues;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.media.MediaScannerConnection;
import android.net.Uri;
import android.os.Build;
import android.os.Environment;
import android.provider.MediaStore;

import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStream;
import java.util.HashMap;
import java.util.Map;

import com.mefoxdev.vimg.mobile.Exporter;

/**
 * Publishes exported PNG files to the shared gallery, Pictures/Vimg.
 *
 * API 29+: MediaStore.Images with RELATIVE_PATH and IS_PENDING; no permission.
 * API 24-28: a file in the public Pictures folder plus a media scan; needs
 * WRITE_EXTERNAL_STORAGE (declared with maxSdkVersion 28), requested at run time.
 *
 * The Go side calls exportPNG on its own thread. The result is the place to show
 * to the user, "permission:" (the request is on screen; the answer goes to
 * Mobile.exportPermission) or "error:message".
 */
final class PngExporter implements Exporter {
    static final int REQUEST_STORAGE = 71;
    private static final String FOLDER = "Vimg";
    private static final String RELATIVE = "Pictures/" + FOLDER;

    private final Activity activity;
    // What this session exported, by requested name: a repeated export of the same
    // image replaces its own file instead of piling up copies.
    private final Map<String, Uri> uris = new HashMap<>();
    private final Map<String, File> files = new HashMap<>();

    PngExporter(Activity activity) {
        this.activity = activity;
    }

    @Override
    public String exportPNG(String name, byte[] data) {
        try {
            name = safeName(name);
            if (Build.VERSION.SDK_INT >= 29) {
                return viaMediaStore(name, data);
            }
            if (activity.checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE)
                    != PackageManager.PERMISSION_GRANTED) {
                activity.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        activity.requestPermissions(
                                new String[] {Manifest.permission.WRITE_EXTERNAL_STORAGE}, REQUEST_STORAGE);
                    }
                });
                return "permission:";
            }
            return viaFile(name, data);
        } catch (Exception e) {
            return "error:" + e;
        }
    }

    private static String safeName(String name) {
        name = new File(name == null ? "" : name).getName().replaceAll("[\\\\/:*?\"<>|]", "_");
        if (name.isEmpty() || name.startsWith(".")) {
            name = "image.png";
        }
        return name;
    }

    private String viaMediaStore(String name, byte[] data) throws Exception {
        ContentResolver cr = activity.getContentResolver();
        Uri old = uris.get(name);
        if (old != null) {
            try (OutputStream os = cr.openOutputStream(old, "wt")) {
                if (os != null) {
                    os.write(data);
                    return RELATIVE + "/" + displayName(cr, old, name);
                }
            } catch (Exception gone) {
                uris.remove(name); // deleted by the user meanwhile: make a new one
            }
        }
        ContentValues v = new ContentValues();
        v.put(MediaStore.Images.Media.DISPLAY_NAME, name);
        v.put(MediaStore.Images.Media.MIME_TYPE, "image/png");
        v.put(MediaStore.Images.Media.RELATIVE_PATH, RELATIVE);
        v.put(MediaStore.Images.Media.IS_PENDING, 1);
        Uri uri = cr.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, v);
        if (uri == null) {
            throw new IllegalStateException("MediaStore refused the file");
        }
        try (OutputStream os = cr.openOutputStream(uri, "w")) {
            if (os == null) {
                throw new IllegalStateException("cannot open " + uri);
            }
            os.write(data);
        } catch (Exception e) {
            cr.delete(uri, null, null);
            throw e;
        }
        ContentValues done = new ContentValues();
        done.put(MediaStore.Images.Media.IS_PENDING, 0);
        cr.update(uri, done, null, null);
        uris.put(name, uri);
        return RELATIVE + "/" + displayName(cr, uri, name);
    }

    /** The name MediaStore gave (it adds " (1)" when the name is taken). */
    private static String displayName(ContentResolver cr, Uri uri, String fallback) {
        try (Cursor c = cr.query(uri, new String[] {MediaStore.Images.Media.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst() && c.getString(0) != null) {
                return c.getString(0);
            }
        } catch (Exception ignored) {
        }
        return fallback;
    }

    @SuppressWarnings("deprecation")
    private String viaFile(String name, byte[] data) throws Exception {
        File dir = new File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES), FOLDER);
        if (!dir.isDirectory() && !dir.mkdirs()) {
            throw new IllegalStateException("cannot create " + dir);
        }
        File out = files.get(name);
        if (out == null) {
            // never overwrite a file the user already has: sprite (2).png, ...
            String stem = name.endsWith(".png") ? name.substring(0, name.length() - 4) : name;
            out = new File(dir, name);
            for (int i = 2; out.exists() && i < 1000; i++) {
                out = new File(dir, stem + " (" + i + ").png");
            }
            if (out.exists()) {
                throw new IllegalStateException("too many files named " + name);
            }
            files.put(name, out);
        }
        try (FileOutputStream os = new FileOutputStream(out)) {
            os.write(data);
        }
        MediaScannerConnection.scanFile(activity, new String[] {out.getAbsolutePath()}, new String[] {"image/png"}, null);
        return "Pictures/" + FOLDER + "/" + out.getName();
    }
}
