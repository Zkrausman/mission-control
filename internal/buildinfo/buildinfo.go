// Package buildinfo reports the provenance of the running binary.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Release builds can set these with -ldflags, for example:
// -X mission-control/internal/buildinfo.Version=$(git describe --tags --always --dirty)
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = ""
)

type Details struct {
	Version, Commit, BuildTime string
}

func Info() Details {
	info, _ := debug.ReadBuildInfo()
	return resolve(Details{Version, Commit, BuildTime}, info)
}

func resolve(d Details, info *debug.BuildInfo) Details {
	if info == nil {
		return d
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if d.Commit == "unknown" && setting.Value != "" {
				d.Commit = setting.Value[:min(12, len(setting.Value))]
			}
		case "vcs.time":
			if d.BuildTime == "" {
				d.BuildTime = setting.Value
			}
		case "vcs.modified":
			if setting.Value == "true" && !strings.HasSuffix(d.Version, "-dirty") {
				d.Version += "-dirty"
			}
		}
	}
	return d
}

func String() string {
	d := Info()
	details := "commit " + d.Commit
	if d.BuildTime != "" {
		details += ", built " + d.BuildTime
	}
	return d.Version + " (" + details + ")"
}
