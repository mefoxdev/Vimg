# Vimg Android app

A thin Gradle project that hosts the Ebitengine view from `mobile/` (the Vimg
editor). The Go side is built into `app/libs/vimglib.aar` by `build/android.sh`;
this folder holds only the wrapper (`MainActivity`).

Build (from the repo root): `build/android.sh` (prerequisites: docs/BUILD.md).
Result: `dist/vimg-<version>-debug.apk`.

Gradle wrapper (Gradle 8.7) is committed: `./gradlew assembleDebug` works from this
folder once `app/libs/vimglib.aar` exists (`build/android.sh -aar-only`).

Install: `adb install -r app/build/outputs/apk/debug/app-debug.apk`.

Files: the file dialogs start in `getExternalFilesDir(null)`
(`/sdcard/Android/data/com.mefoxdev.vimg/files`), which needs no permission and
can be reached from a PC with `adb push image.vimg /sdcard/Android/data/com.mefoxdev.vimg/files/`.
A `.png` or `.vimg` opened from another app (VIEW intent) is copied into the
cache and opened; Save As then asks where to put the `.vimg`.

Export: PNG files are published to the gallery, `Pictures/Vimg/` (MediaStore; Android 7-9 asks for the
storage permission at the first export). Open and Save As use the system file picker, so `.vimg` files can live anywhere on the phone (the app folder itself is not visible to file managers on Android 11+).
See docs/BUILD.md, Where files are.

Keyboard: `MainActivity` shows the Android keyboard while a Vimg text field has the
focus (`SoftKeyboardView`, `KeyboardAwareLayout`); see docs/BUILD.md, On-screen keyboard.

Status: the APK builds (AAR classes `com.mefoxdev.vimg.mobile.EbitenView` / `Mobile`);
it has not been run on a device or emulator.
