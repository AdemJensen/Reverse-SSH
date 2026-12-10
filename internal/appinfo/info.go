package appinfo

import (
	"runtime"
	"runtime/debug"
)

// Release builds set these values with the Go linker.
var version, build string

type Info struct {
	Version string `json:"version"`
	Arch    string `json:"arch"`
	Build   string `json:"build"`
}

var current = readInfo()

func Current() Info {
	return current
}

func readInfo() Info {
	app := Info{Version: version, Arch: runtime.GOARCH, Build: build}
	if info, ok := debug.ReadBuildInfo(); ok {
		if app.Version == "" && info.Main.Version != "(devel)" {
			app.Version = info.Main.Version
		}
		if app.Build == "" {
			for _, setting := range info.Settings {
				if setting.Key == "vcs.revision" {
					app.Build = setting.Value
					break
				}
			}
		}
	}
	if app.Version == "" {
		app.Version = "dev"
	}
	if app.Build == "" {
		app.Build = "dev"
	}
	return app
}
