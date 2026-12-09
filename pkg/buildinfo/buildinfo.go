package buildinfo

import (
	"fmt"
	"runtime"
)

// Injected via -ldflags at release build time.
var (
	Version   = "2.0.0"
	Commit    = "dev"
	BuildDate = "unknown"
)

// Info describes the compiled binary identity and target platform.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"buildDate"`
	GoVersion string `json:"goVersion"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Current returns structured build metadata for CLI --version and UI display.
func Current() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// String formats a compact single-line version banner.
func String(component string) string {
	return fmt.Sprintf("relaymesh-%s v%s (commit=%s built=%s %s/%s %s)",
		component, Version, Commit, BuildDate, runtime.GOOS, runtime.GOARCH, runtime.Version())
}
