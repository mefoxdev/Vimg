// Command build packages Vimg with Dopler (github.com/mefoxdev/dopler-installer).
//
//	go run ./cmd/build                               # .dop for every target
//	go run ./cmd/build -format appimage,dop -installer
//	go run ./cmd/build -t linux/amd64 -format dop -installer
//
// Output goes to out/. The version comes from `git describe` (override with
// VERSION=1.2.3), like build/*.sh. Android has its own script: build/android.sh.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/dopler-installer"
)

func version() string {
	if v := os.Getenv("VERSION"); v != "" {
		return v
	}
	if out, err := exec.Command("git", "describe", "--tags", "--always", "--dirty").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return "dev"
}

func main() {
	v := version()
	p := dopler.NewProject("vimg", v)
	m := p.Manifest
	m.Title = "Vimg"
	m.Publisher = "mefoxdev"
	m.License = "GPL-3.0"
	m.Exec = "vimg"
	m.Targets = map[string]dopler.Target{
		"linux/amd64":   {},
		"linux/arm64":   {},
		"windows/amd64": {},
		"windows/arm64": {},
	}
	p.Ldflags = "-s -w -X main.version=" + v
	p.GoFlags = []string{"-buildvcs=false"}
	p.OnBuild("", func(ctx *dopler.BuildContext) error {
		ld := ""
		if ctx.GOOS == "windows" {
			ld = "-H=windowsgui" // windowed program: no console
		}
		if err := ctx.GoBuild("./cmd/vimg", "vimg", ld); err != nil {
			return err
		}
		for _, f := range []string{"LICENSE", "README.md"} {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(ctx.Dir, f), data, 0o644); err != nil {
				return err
			}
		}
		return nil
	})
	dopler.Main(p)
}
