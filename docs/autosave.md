# Autosave and recovery

Vimg writes a recovery snapshot about every 10 seconds while a document is
open and has unsaved edits (or has not yet been saved). Snapshots live beside
the app's settings, in `vimg-recovery.json` in the user's Vimg config directory
on desktop or the app-private files directory on Android. They never replace
the source `.vimg` or SAF document. Writes are size-limited, atomic, and
performed on the editor thread; an interrupted write leaves the previous
snapshot intact. An active stroke is copied as it currently appears, without
finishing its undo operation or marking the image saved.

On the next launch, a valid snapshot blocks normal editing until **Recover**
or **Discard** is selected. Recover restores the document and its name. For
ordinary `.vimg` files, Vimg retains the original path only if its contents
still match the source observed when the image was opened/saved; otherwise it
restores a detached document that requires Save As. Saves also check that the
original has not changed. For Android SAF URIs, Vimg retains the display name
but deliberately requires Save As: the picker bridge cannot synchronously
verify that a URI has not changed while the app was stopped. Imported PNGs and
untitled documents recover without a source path.

**Discard** deletes the snapshot and opens the originally requested startup
file, if any. Successful Save and an orderly close delete the snapshot. An
abrupt termination or Android process death does not, so the next launch can
offer recovery. A broken or unreadable snapshot is reported but not deleted;
it can be removed manually from the app's settings folder. Recovery contains
only the document and source metadata, not undo history or selection.

Autosave is periodic, not a guarantee of the very last edit. Android's
`onPause` suspends the game thread, so this version does not attempt an unsafe
cross-thread snapshot in that callback; edits since the latest completed
periodic snapshot may be lost if the process is killed immediately afterward.
