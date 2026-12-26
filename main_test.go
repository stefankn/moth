package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionString(t *testing.T) {
	stamped := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.1.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "8fff7361234567890"},
			{Key: "vcs.time", Value: "2026-12-26T10:00:00Z"},
		},
	}
	tests := []struct {
		name                string
		version, commit, at string
		info                *debug.BuildInfo
		want                string
	}{
		{"ldflags win", "0.2.0", "abc1234", "2026-12-01T00:00:00Z", stamped, "moth 0.2.0 (abc1234, 2026-12-01T00:00:00Z)"},
		{"from build info", "dev", "none", "unknown", stamped, "moth v0.1.0 (8fff736, 2026-12-26T10:00:00Z)"},
		{"devel build", "dev", "none", "unknown", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "moth dev (none, unknown)"},
		{"no build info", "dev", "none", "unknown", nil, "moth dev (none, unknown)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionString(tt.version, tt.commit, tt.at, tt.info); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
