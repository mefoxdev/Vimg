# Vimg Android app

A thin Gradle project that hosts the Ebitengine view from `mobile/` (the Vimg
editor). The Go side is built into `app/libs/vimglib.aar` by `build/android.sh`;
this folder holds only the wrapper (`MainActivity`).

Build (from the repo root): `build/android.sh` (prerequisites: docs/BUILD.md).
Result: `build/android/app/build/outputs/apk/debug/app-debug.apk`.

Gradle wrapper: not committed. Run `gradle wrapper --gradle-version 8.9` once in
this folder (needs Gradle installed), or open the folder in Android Studio.

Install: `adb install -r app/build/outputs/apk/debug/app-debug.apk`.

Files: the file dialogs start in `getExternalFilesDir(null)`
(`/sdcard/Android/data/com.mefoxdev.vimg/files`), which needs no permission and
can be reached from a PC with `adb push image.vimg /sdcard/Android/data/com.mefoxdev.vimg/files/`.
A `.png` or `.vimg` opened from another app (VIEW intent) is copied into the
cache and opened; Save As then asks where to put the `.vimg`.

Status: written without an Android toolchain; the AAR class names
(`com.mefoxdev.vimg.mobile.EbitenView` / `Mobile`) follow ebitenmobile's naming
and must be checked on the first real build. Text fields need a hardware
keyboard until an on-screen keyboard bridge exists.
