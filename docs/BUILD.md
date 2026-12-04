# Building Vimg

Vimg lives next to the shared formats module and expects this layout:

    projects/
      Vimg/            this repository
      vide-formats/    github.com/mefoxdev/vide-formats (optional local checkout; go.mod requires v0.1.0)

Go 1.26 or newer. Run everything from the repository root.

    go build ./...
    go vet ./...
    go test ./...
    go run ./cmd/vimg [-layout auto|horizontal|vertical|combined] [-touch] [-window WxH] [file.vimg|file.png]

## Desktop

    build/linux.sh [amd64] [arm64]     # dist/linux-<arch>/vimg + .tar.gz
    build/appimage.sh [amd64] [arm64]  # dist/vimg-<version>-x86_64.AppImage / -aarch64.AppImage
    build/windows.sh [amd64] [arm64]   # dist/windows-<arch>/vimg.exe + .zip (needs zip)
    build/all.sh [-desktop] [-android]

Builds use `CGO_ENABLED=0`, so cross-compiling needs only Go. Archives are
reproducible (sorted, fixed owner and times; GNU tar). The version comes from
`git describe` or `VERSION=...`. `build/all.sh -desktop` also builds both
AppImages. AppImages use Dopler's bundled Linux runtime and need no
`appimagetool` or `mksquashfs`; run one with `chmod +x dist/*.AppImage` and
`dist/vimg-<version>-x86_64.AppImage` (on x86-64).

## Android

`build/android.sh [-aar-only]` runs `ebitenmobile bind` on `./mobile` (the Go
side, bound as `com.mefoxdev.vimg.mobile`) into `build/android/app/libs/vimglib.aar`,
then builds a debug APK with Gradle from `build/android`.

Prerequisites (the script lists what is missing and exits with 2):

- JDK 17+ (`java` in PATH, or `JAVA_HOME`).
- Android SDK (`ANDROID_HOME`) with `platforms;android-34`, `build-tools;34.0.0`.
- Android NDK (`ANDROID_NDK_HOME`, or `$ANDROID_HOME/ndk/<version>`; `NDK_VERSION` picks one, default the newest).
- `go install github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@v2.10.0`, with `$(go env GOPATH)/bin` in PATH.
- Gradle: `build/android/gradlew` (wrapper for Gradle 8.7, committed) is used when present, so a
  system Gradle is not needed (the first run downloads Gradle 8.7 and the Android Gradle plugin).

Installing the toolchain without root (what was used to verify the build):

    # JDK 17 unpacked to ~/.local/jdk17
    # Android command-line tools in ~/Android/Sdk/cmdline-tools/latest, then:
    sdkmanager --sdk_root=$HOME/Android/Sdk "platform-tools" "platforms;android-34" \
        "build-tools;34.0.0" "ndk;27.0.12077973"
    sdkmanager --sdk_root=$HOME/Android/Sdk --licenses
    go install github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@v2.10.0

Environment (explicit variables always win; `build/android.sh` falls back to these when unset):

| Variable | Meaning | Default tried |
| --- | --- | --- |
| `JAVA_HOME` | JDK 17+ | `~/.local/jdk17` |
| `ANDROID_HOME` / `ANDROID_SDK_ROOT` | Android SDK | `~/Android/Sdk` |
| `ANDROID_NDK_HOME` | NDK | newest in `$ANDROID_HOME/ndk` |
| `NDK_VERSION` | pick an NDK version under `$ANDROID_HOME/ndk` | newest |
| `GOTOOLCHAIN` | Go toolchain for the bind step | the Go that built `ebitenmobile` |
| `VERSION` | version name of the APK | `git describe` |

`~/go/bin` and `~/.local/gradle-8.7/bin` are appended to PATH if they exist.
`GOTOOLCHAIN` matters because gomobile writes a `go 1.N` line from the Go that built
`ebitenmobile`; with an older local Go the bind fails with "toolchain not available".

Result: `dist/vimg-<version>-debug.apk` (debug-signed), with
`libgojni.so` for arm64-v8a, armeabi-v7a, x86 and x86_64 (about 48 MB).
Install with `adb install -r`. Images go to
`/sdcard/Android/data/com.mefoxdev.vimg/files/`, exported PNG to `Pictures/Vimg` (below); see `build/android/README.md`.

### Where files are (Android)

- `.vimg` documents: anywhere on the phone. Open and Save As use the system file picker
  (Storage Access Framework, see below), so the app folder
  `/sdcard/Android/data/com.mefoxdev.vimg/files/` (not reachable by file managers since Android 11)
  is no longer the only place. A `.vimg` can also be opened from another app (VIEW intent; it is
  copied into the app cache and Save As asks where to put it).
- Exported PNG (Export PNG, frame 0 or the sheet): the shared gallery, `Pictures/Vimg/<name>.png`,
  visible in the Gallery/Photos app and in file managers. Repeated exports of the same image in
  one session replace that file; a name taken by another file gets a suffix.
- Export bridge: `mobile.Exporter` (`ExportPNG(name, data) string`, implemented by `PngExporter`
  in Java) is installed with `mobile.SetExporter`; `internal/app` then publishes through it instead
  of writing next to the `.vimg` (desktop is unchanged). Android 10+ uses `MediaStore.Images`
  (`RELATIVE_PATH=Pictures/Vimg`, `IS_PENDING`), no permission. Android 7-9 writes to the public
  Pictures folder and scans it; the manifest has `WRITE_EXTERNAL_STORAGE` with
  `maxSdkVersion="28"`, requested at run time on the first export. The editor repeats the export
  after a grant (`mobile.ExportPermission(true)`) and shows "No storage permission" after a refusal.

### Open and save through the system picker (Android)

- Go: `app.FilePicker` / `mobile.FilePicker` (`PickOpen`, `PickRead`, `PickCreate` start a request
  and return at once; `Write(uri, data)` and `CanRead(uri)` are synchronous), installed with
  `mobile.SetFilePicker`. The answer comes from the host through
  `mobile.PickerResult(requestID, uri, name, data, error)` (empty uri and error = cancelled); the
  app queues it under a mutex and `Update` applies it, so the game thread never waits.
- Java: `DocumentPicker` runs `ACTION_OPEN_DOCUMENT` (`*/*` with `EXTRA_MIME_TYPES` png, octet-stream,
  json) and `ACTION_CREATE_DOCUMENT` (default name `<name>.vimg`), takes a persistable permission,
  reads the file on a worker thread (size limit given by the editor) and reports it from
  `MainActivity.onActivityResult`.
- With a picker installed, Open (start page, Menu) and Save As use it instead of the built-in
  browser (desktop keeps the browser). Names other than `.vimg`/`.png` are refused with a message.
  Data still goes through `vide-formats` (`vimg.Unmarshal/Marshal`, size limits).
- A document from the picker has no local path: the image's source is its URI. Save writes back to
  that URI (`openOutputStream(uri, "wt")`); if that fails (read-only provider) Save As starts. A
  picked PNG is imported; Save asks for a `.vimg` name. The Save / Discard / Cancel question and
  the modified mark work as before.
- Recent files keep `uri` + name (`recent_docs` in the settings). An entry is dropped when the app
  no longer holds a persisted permission for it (`CanRead`) or the read reports "unavailable".

### On-screen keyboard

Text fields (names, hex, sizes) work with the Android keyboard through a bridge:

- Go: `internal/softkb` is a thread-safe queue plus state, with no Android or Ebitengine
  code. A focused `ui.Field` publishes "wants text" (and whether it is numeric); typed text
  and keys pushed by the host go through the same editing code as hardware input
  (characters, Backspace, Delete, arrows, Home, End, Enter, Escape).
- `mobile` exports `WantsText`, `TextNumeric`, `TextHint`, `ShowSeq`, `PushText`,
  `PushKey(code)` (1 Backspace, 2 Delete, 3 Enter, 4 Left, 5 Right, 6 Home, 7 End, 8 Escape)
  and `SetKeyboardInset(px)`.
- Java (`build/android/app/src/main/java/com/mefoxdev/vimg/app`): `MainActivity` polls
  `WantsText` every 50 ms and shows or hides the keyboard on an invisible
  `SoftKeyboardView`, whose `InputConnection` turns `commitText`, composing text,
  `deleteSurroundingText`, key events and the IME action (Done) into `PushText`/`PushKey`.
  The window uses `adjustResize`; `KeyboardAwareLayout` keeps the game view at full size
  and reports the covered height, and the editor lifts the UI so the focused field stays
  above the keyboard (the pointer is mapped accordingly).

Ebitengine 2.10 also has its own `exp/textinput` virtual keyboard support; this project
uses the bridge above so that the field logic stays in one place.

Verified: Go tests (`go test ./...`, the picker with a fake `FilePicker`), the APK builds (the Java
compiles with Gradle) and contains all four ABIs and the Java classes. Not verified: running the
APK (no device or emulator was available), so the system picker, persisted permissions, writing
back to a provider, and the keyboard behaviour on real IMEs (Gboard, Samsung, hardware-less tablets) is untested.
