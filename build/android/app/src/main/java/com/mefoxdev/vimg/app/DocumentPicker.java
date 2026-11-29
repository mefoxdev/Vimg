package com.mefoxdev.vimg.app;

import android.app.Activity;
import android.content.ContentResolver;
import android.content.Intent;
import android.content.UriPermission;
import android.database.Cursor;
import android.net.Uri;
import android.provider.OpenableColumns;

import java.io.ByteArrayOutputStream;
import java.io.FileNotFoundException;
import java.io.InputStream;
import java.io.OutputStream;

import com.mefoxdev.vimg.mobile.FilePicker;
import com.mefoxdev.vimg.mobile.Mobile;

/**
 * Open and Save As through the system file picker (Storage Access Framework).
 *
 * The Go side calls pickOpen/pickRead/pickCreate on its own thread and gets
 * the answer later, from onActivityResult (or a worker thread for the read),
 * through Mobile.pickerResult(requestID, uri, name, data, error). An empty uri
 * with an empty error means "cancelled". Errors that mean the access to a
 * document is gone start with "unavailable: ". write() is synchronous.
 */
final class DocumentPicker implements FilePicker {
    static final int REQUEST_OPEN = 72;
    static final int REQUEST_CREATE = 73;

    private final Activity activity;
    private long openId = -1;
    private long createId = -1;
    private long maxBytes;

    DocumentPicker(Activity activity) {
        this.activity = activity;
    }

    @Override
    public void pickOpen(final long requestID, final long maxBytes) {
        this.maxBytes = maxBytes;
        openId = requestID;
        activity.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType("*/*");
                i.putExtra(Intent.EXTRA_MIME_TYPES,
                        new String[] {"image/png", "application/octet-stream", "application/json"});
                i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                        | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
                try {
                    activity.startActivityForResult(i, REQUEST_OPEN);
                } catch (Exception e) {
                    Mobile.pickerResult(requestID, "", "", null, "no file picker: " + e);
                }
            }
        });
    }

    @Override
    public void pickRead(final long requestID, final String uri, final long maxBytes) {
        new Thread(new Runnable() {
            @Override
            public void run() {
                reply(requestID, Uri.parse(uri), maxBytes);
            }
        }).start();
    }

    @Override
    public void pickCreate(final long requestID, final String name) {
        createId = requestID;
        activity.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType("application/octet-stream");
                i.putExtra(Intent.EXTRA_TITLE, name);
                i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                        | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
                try {
                    activity.startActivityForResult(i, REQUEST_CREATE);
                } catch (Exception e) {
                    Mobile.pickerResult(requestID, "", "", null, "no file picker: " + e);
                }
            }
        });
    }

    @Override
    public String write(String uri, byte[] data) {
        try (OutputStream os = activity.getContentResolver().openOutputStream(Uri.parse(uri), "wt")) {
            if (os == null) {
                return "error:cannot open the document for writing";
            }
            os.write(data);
            return "";
        } catch (Exception e) {
            return "error:" + e.getMessage();
        }
    }

    @Override
    public boolean canRead(String uri) {
        try {
            for (UriPermission p : activity.getContentResolver().getPersistedUriPermissions()) {
                if (p.isReadPermission() && p.getUri().toString().equals(uri)) {
                    return true;
                }
            }
        } catch (Exception ignored) {
        }
        return false;
    }

    /** Called from MainActivity.onActivityResult; false if the code is not ours. */
    boolean onResult(int requestCode, int resultCode, final Intent data) {
        if (requestCode != REQUEST_OPEN && requestCode != REQUEST_CREATE) {
            return false;
        }
        final boolean create = requestCode == REQUEST_CREATE;
        final long id = create ? createId : openId;
        if (resultCode != Activity.RESULT_OK || data == null || data.getData() == null) {
            Mobile.pickerResult(id, "", "", null, ""); // cancelled
            return true;
        }
        final Uri uri = data.getData();
        persist(uri, data.getFlags());
        if (create) {
            Mobile.pickerResult(id, uri.toString(), displayName(uri), null, "");
            return true;
        }
        final long max = maxBytes;
        new Thread(new Runnable() {
            @Override
            public void run() {
                reply(id, uri, max);
            }
        }).start();
        return true;
    }

    /** Keeps the access across restarts; a provider that refuses still works for this session. */
    private void persist(Uri uri, int flags) {
        int rw = flags & (Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
        try {
            activity.getContentResolver().takePersistableUriPermission(uri, rw);
        } catch (Exception e) {
            try {
                activity.getContentResolver().takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION);
            } catch (Exception ignored) {
            }
        }
    }

    private String displayName(Uri uri) {
        try (Cursor c = activity.getContentResolver().query(uri, null, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                int i = c.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                if (i >= 0 && c.getString(i) != null) {
                    return c.getString(i);
                }
            }
        } catch (Exception ignored) {
        }
        String last = uri.getLastPathSegment();
        return last == null ? "document" : last.substring(last.lastIndexOf('/') + 1);
    }

    /** Reads a document on a worker thread and reports it to the Go side. */
    private void reply(long id, Uri uri, long max) {
        String name = displayName(uri);
        ContentResolver cr = activity.getContentResolver();
        try (InputStream in = cr.openInputStream(uri)) {
            if (in == null) {
                Mobile.pickerResult(id, "", "", null, "unavailable: cannot open the document");
                return;
            }
            // the extension is checked by the editor; do not read files it will refuse
            String lower = name.toLowerCase();
            if (!lower.endsWith(".vimg") && !lower.endsWith(".png")) {
                Mobile.pickerResult(id, uri.toString(), name, new byte[0], "");
                return;
            }
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[16384];
            long total = 0;
            int n;
            while ((n = in.read(buf)) > 0) {
                total += n;
                if (total > max) {
                    Mobile.pickerResult(id, "", "", null, name + " is too big (more than " + (max >> 20) + " MB)");
                    return;
                }
                out.write(buf, 0, n);
            }
            Mobile.pickerResult(id, uri.toString(), name, out.toByteArray(), "");
        } catch (SecurityException | FileNotFoundException e) {
            Mobile.pickerResult(id, "", "", null, "unavailable: " + e.getMessage());
        } catch (Exception e) {
            Mobile.pickerResult(id, "", "", null, "cannot read " + name + ": " + e.getMessage());
        }
    }
}
