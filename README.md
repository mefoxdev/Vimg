# Vimg

> **Beta.** Vimg is young: expect rough edges, and keep copies of important
> files. Bug reports and ideas are very welcome in
> [Issues](https://github.com/mefoxdev/vimg/issues).

<p align="center">
  <img src="docs/screenshots/desktop.png" alt="Vimg on the desktop" width="72%">
  <img src="docs/screenshots/phone.png" alt="Vimg in the phone layout" width="24%">
</p>

Pixel-art editor of the ViDe2D platform. Palette images, layers, frames and
animations with a visual timeline, sprite sheets, exact pixels: no smoothing, no
interpolation. Files are `.vimg` (the format of the ViDe2D runtime); PNG can be
exported. SVG is not supported and not planned.

Desktop (mouse and keyboard) and Android (touch; Open and Save As use the
system file picker, so `.vimg` and PNG files can be anywhere on the phone), with three layouts that
follow the window size: horizontal, vertical and combined. The editor keeps
recovery snapshots of unsaved work. Details are in [docs/vimg.md](docs/vimg.md)
and [docs/autosave.md](docs/autosave.md).

## Download

Builds for Linux (setup file, AppImage, `.tar.gz`), Windows (setup `.exe`) and
Android (APK) are on the [Releases](https://github.com/mefoxdev/vimg/releases)
page. No Go toolchain is needed to use them.

## Beta: what to know

- The `.vimg` format is at version 2. A later beta may change it; the release
  notes will say so if it does.
- Vimg keeps recovery snapshots of unsaved work ([docs/autosave.md](docs/autosave.md)),
  but save often anyway.
- Animations play in the editor and export to GIF, APNG and sprite sheets; the
  ViDe2D runtime shows only frame 0 for now.
- SVG is not supported and not planned.

## Reporting bugs

Open an [issue](https://github.com/mefoxdev/vimg/issues/new/choose) with the
version (`vimg -version`), your system and the steps. If Vimg showed
"Internal error", attach `vimg-crash.log`: on Linux it is in
`~/.config/vimg/`, on Windows in `%AppData%\vimg\`.

## Run from source

    go run ./cmd/vimg                      # empty window: Open / New
    go run ./cmd/vimg sprite.vimg          # open a file
    go run ./cmd/vimg hero.png             # import a PNG (Save asks for the .vimg name)
    go run ./cmd/vimg -layout vertical -touch -window 400x800 sprite.vimg   # try the phone layout

Drop a `.vimg` or `.png` on the window to open it. Keys: Ctrl+O open, Ctrl+N
new, Ctrl+S save, Ctrl+Shift+S save as, Ctrl+E export PNG, Ctrl+Z / Ctrl+Y
undo and redo, F9 cycle the layout, P E F I L R O S W M H Z tools.

## Layout of the repository

    cmd/vimg/          desktop entry point
    mobile/            ebitenmobile entry point (Android)
    internal/editor/   editing logic on top of vimg.Doc: history, strokes, selections, raster
    internal/app/      the application: state, panels, dialogs, files, gestures
    internal/layout/   window size -> layout (pure)
    internal/input/    touches -> pointer, scroll, pan and zoom (pure)
    internal/softkb/   on-screen keyboard bridge: input queue and state (pure)
    internal/ui/       small immediate-mode UI toolkit on Ebitengine
    build/             build scripts and the Android Gradle wrapper app
    docs/              vimg.md (editor and format), BUILD.md

The `.vimg` model and codec are not here: they live in
[vide-formats](https://github.com/mefoxdev/vide-formats) (`github.com/mefoxdev/vide-formats/vimg`, LGPL-3.0),
shared with the runtime and ViDE Studio. `go.mod` requires the published v0.1.0; to develop
against a local checkout use `go work` or
`go mod edit -replace github.com/mefoxdev/vide-formats=../vide-formats` (do not commit it).

## Build

See [docs/BUILD.md](docs/BUILD.md): `build/linux.sh`, `build/windows.sh`,
`build/android.sh` (the Android section lists the toolchain and
environment variables; text fields use the Android on-screen keyboard).


## Installer (Dopler)

`go run ./cmd/build -format dop -installer` packs Vimg with
[Dopler](https://github.com/mefoxdev/dopler-installer) into `out/`: a `.dop` package
and a self-extracting `vimg-<version>-<os>-<arch>-setup` (`.exe` on Windows) for
linux and windows, amd64 and arm64. Pick targets with `-t linux/amd64`, add
`-format appimage,dop` for a Linux AppImage. The version comes from `git describe`
(override with `VERSION=1.2.3`). The Android APK is built by `build/android.sh`.

## License

GPL-3.0, see [LICENSE](LICENSE).
