# Third-party components

Vimg itself is licensed under the GNU GPL v3 (see `LICENSE`). It uses:

| component | license | use |
|-----------|---------|-----|
| [Ebitengine](https://github.com/hajimehoshi/ebiten) and its dependencies (purego, gomobile, go-text/typesetting, rasterx, hideconsole) | Apache-2.0 (rasterx: BSD-3-Clause) | window, drawing, input, Android bridge |
| `golang.org/x/image`, `x/sync`, `x/sys`, `x/text` | BSD-3-Clause | Go font data, helpers |
| Go fonts (Go Regular, Go Mono) from `golang.org/x/image/font/gofont` | BSD-style, Copyright Bigelow & Holmes Inc. and the Go authors | UI text |
| Gradle wrapper (`build/android/gradle/wrapper`) | Apache-2.0 | Android build |
| [vide-formats](https://github.com/mefoxdev/vide-formats) | LGPL-3.0, same author | `.vimg` model and codec |

Apache-2.0 and BSD-3-Clause are compatible with GPL v3.
