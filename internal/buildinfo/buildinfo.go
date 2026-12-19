// Package buildinfo reports the version of the running binary.
//
// Release builds set the values through linker flags:
//
//	go build -ldflags "-X github.com/EvgenEng/trainlog/internal/buildinfo.version=v0.1.0"
//
// Anything left empty is filled in from the module and VCS metadata that the
// Go toolchain embeds into every binary.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

var (
	version string
	commit  string
	date    string
)

const devVersion = "dev"

// Info describes a build of trainlog.
type Info struct {
	Version   string
	Commit    string
	Date      string
	GoVersion string
	Platform  string
	Modified  bool
}

// Get returns the build information of the current binary.
var Get = sync.OnceValue(func() Info {
	bi, _ := debug.ReadBuildInfo()
	return resolve(bi)
})

func resolve(bi *debug.BuildInfo) Info {
	info := Info{
		Version:   version,
		Commit:    commit,
		Date:      date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
	if bi == nil {
		return withDefaults(info)
	}

	if info.Version == "" && bi.Main.Version != "(devel)" {
		info.Version = bi.Main.Version
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if info.Commit == "" {
				info.Commit = s.Value
			}
		case "vcs.time":
			if info.Date == "" {
				info.Date = s.Value
			}
		case "vcs.modified":
			info.Modified = s.Value == "true"
		}
	}
	return withDefaults(info)
}

func withDefaults(info Info) Info {
	if info.Version == "" {
		info.Version = devVersion
	}
	return info
}

// ShortCommit returns the abbreviated commit hash, or an empty string.
func (i Info) ShortCommit() string {
	const n = 7
	if len(i.Commit) > n {
		return i.Commit[:n]
	}
	return i.Commit
}

func (i Info) String() string {
	var b strings.Builder
	b.WriteString("trainlog ")
	b.WriteString(i.Version)

	var meta []string
	if c := i.ShortCommit(); c != "" {
		if i.Modified && !strings.HasSuffix(i.Version, "+dirty") {
			c += "-dirty"
		}
		meta = append(meta, c)
	}
	if i.Date != "" {
		meta = append(meta, i.Date)
	}
	if len(meta) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(meta, ", "))
	}

	fmt.Fprintf(&b, " %s %s", i.GoVersion, i.Platform)
	return b.String()
}
