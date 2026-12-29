package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestResolve(t *testing.T) {
	defaults := Details{"dev", "unknown", ""}
	vcs := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "1234567890abcdef"},
		{Key: "vcs.time", Value: "2026-01-02T03:04:05Z"},
		{Key: "vcs.modified", Value: "true"},
	}}
	if got := resolve(defaults, nil); got != defaults {
		t.Fatalf("no VCS data: %+v", got)
	}
	if got := resolve(defaults, vcs); got != (Details{"dev-dirty", "1234567890ab", "2026-01-02T03:04:05Z"}) {
		t.Fatalf("fallback: %+v", got)
	}
	stamped := Details{"v0.2.0-dirty", "abcdef", "2026-01-03T00:00:00Z"}
	if got := resolve(stamped, vcs); got != stamped {
		t.Fatalf("linker metadata: %+v", got)
	}
	vcs.Settings[2].Value = "false"
	if got := resolve(Details{"v0.2.0", "unknown", ""}, vcs); got.Version != "v0.2.0" || got.Commit != "1234567890ab" {
		t.Fatalf("clean build: %+v", got)
	}
}
