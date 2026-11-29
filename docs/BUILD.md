# Building Vimg

Vimg lives next to the shared formats module and expects this layout:

    projects/
      Vimg/            this repository
      vide-formats/    github.com/mefoxdev/vide-formats (go.mod: replace => ../vide-formats)

Go 1.26 or newer. Run everything from the repository root.

    go build ./...
    go vet ./...
    go test ./...
    go run ./cmd/vimg [-layout auto|horizontal|vertical|combined] [-touch] [-window WxH] [file.vimg|file.png]

## Desktop

    build/linux.sh [amd64] [arm64]     # dist/linux-<arch>/vimg + .tar.gz
    build/windows.sh [amd64] [arm64]   # dist/windows-<arch>/vimg.exe + .zip (needs zip)
    build/all.sh [-desktop] [-android]

Builds use `CGO_ENABLED=0`, so cross-compiling needs only Go. Archives are
reproducible (sorted, fixed owner and times; GNU tar). The version comes from
`git describe` or `VERSION=...`.

## Android

`build/android.sh [-aar-only]` runs `ebitenmobile bind` on `./mobile` (the Go
side, bound as `com.mefoxdev.vimg.mobile`) into `build/android/app/libs/vimglib.aar`,
then builds a debug APK with Gradle from `build/android`.

Prerequisites (the script lists what is missing and exits with 2):

- JDK 17+ (`java` in PATH, or `JAVA_HOME`).
- Android SDK (`ANDROID_HOME`) with `platforms;android-34`, `build-tools;34.0.0`.
- Android NDK (`ANDROID_NDK_HOME`, or `$ANDROID_HOME/ndk/<version>`; `NDK_VERSION` picks one, default the newest).
- `go install github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@v2.10.0`, with `$(go env GOPATH)/bin` in PATH.
- Gradle 8.x (or Android Studio); run `gradle wrapper` once in `build/android`.

Result: `build/android/app/build/outputs/apk/debug/app-debug.apk` (debug-signed).
Install with `adb install -r`. Images go to
`/sdcard/Android/data/com.mefoxdev.vimg/files/`; see `build/android/README.md`.

Not verified: the whole Android path (no JDK, SDK or NDK was available when it
was written). The Go packages that do not touch Ebitengine are cross-compiled
for `GOOS=android`; the Ebitengine ones need cgo and the NDK.
Text fields need a hardware keyboard on Android until an on-screen keyboard
bridge exists.
