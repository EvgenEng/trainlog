package buildinfo

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	tests := []struct {
		name        string
		bi          *debug.BuildInfo
		wantVersion string
		wantCommit  string
		wantDirty   bool
	}{
		{
			name:        "no build info",
			bi:          nil,
			wantVersion: devVersion,
		},
		{
			name:        "local build without vcs",
			bi:          &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			wantVersion: devVersion,
		},
		{
			name:        "go install of a tagged version",
			bi:          &debug.BuildInfo{Main: debug.Module{Version: "v0.3.1"}},
			wantVersion: "v0.3.1",
		},
		{
			name: "build from a dirty checkout",
			bi: &debug.BuildInfo{
				Main: debug.Module{Version: "v0.3.2-0.20261219101500-abcdef123456+dirty"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "abcdef1234567890"},
					{Key: "vcs.time", Value: "2026-12-19T10:15:00Z"},
					{Key: "vcs.modified", Value: "true"},
				},
			},
			wantVersion: "v0.3.2-0.20261219101500-abcdef123456+dirty",
			wantCommit:  "abcdef1234567890",
			wantDirty:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolve(tt.bi)
			if got.Version != tt.wantVersion {
				t.Errorf("Version = %q, want %q", got.Version, tt.wantVersion)
			}
			if got.Commit != tt.wantCommit {
				t.Errorf("Commit = %q, want %q", got.Commit, tt.wantCommit)
			}
			if got.Modified != tt.wantDirty {
				t.Errorf("Modified = %t, want %t", got.Modified, tt.wantDirty)
			}
		})
	}
}

func TestResolvePrefersLinkerFlags(t *testing.T) {
	t.Cleanup(func() { version, commit = "", "" })
	version, commit = "v1.0.0", "1111111222222"

	got := resolve(&debug.BuildInfo{
		Main:     debug.Module{Version: "v0.9.0"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "3333333444444"}},
	})

	if got.Version != "v1.0.0" || got.Commit != "1111111222222" {
		t.Fatalf("got %s/%s, want linker values v1.0.0/1111111222222", got.Version, got.Commit)
	}
}

func TestInfoString(t *testing.T) {
	tests := []struct {
		name string
		info Info
		want string
	}{
		{
			name: "release",
			info: Info{Version: "v0.1.0", Commit: "abcdef1234", Date: "2026-12-19", GoVersion: "go1.27.5", Platform: "windows/amd64"},
			want: "trainlog v0.1.0 (abcdef1, 2026-12-19) go1.27.5 windows/amd64",
		},
		{
			name: "dirty checkout",
			info: Info{Version: devVersion, Commit: "abcdef1234", Modified: true, GoVersion: "go1.27.5", Platform: "linux/amd64"},
			want: "trainlog dev (abcdef1-dirty) go1.27.5 linux/amd64",
		},
		{
			name: "dirty marker already in version",
			info: Info{Version: "v0.1.1-0.2026+dirty", Commit: "abcdef1234", Modified: true, GoVersion: "go1.27.5", Platform: "linux/amd64"},
			want: "trainlog v0.1.1-0.2026+dirty (abcdef1) go1.27.5 linux/amd64",
		},
		{
			name: "no metadata",
			info: Info{Version: devVersion, GoVersion: "go1.27.5", Platform: "darwin/arm64"},
			want: "trainlog dev go1.27.5 darwin/arm64",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.info.String(); got != tt.want {
				t.Errorf("String() =\n  %q\nwant\n  %q", got, tt.want)
			}
		})
	}
}

func TestGetIsStable(t *testing.T) {
	a, b := Get(), Get()
	if a != b {
		t.Fatalf("Get returned different values: %+v vs %+v", a, b)
	}
	if !strings.HasPrefix(a.GoVersion, "go") {
		t.Errorf("GoVersion = %q, want go-prefixed toolchain version", a.GoVersion)
	}
}
