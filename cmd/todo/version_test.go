package main

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"
)

func setVersion(t *testing.T, v string, bi *debug.BuildInfo) {
	t.Helper()
	oldV, oldR := version, readBuildInfo
	t.Cleanup(func() { version, readBuildInfo = oldV, oldR })
	version = v
	readBuildInfo = func() (*debug.BuildInfo, bool) { return bi, bi != nil }
}

func TestVersionSources(t *testing.T) {
	tests := []struct {
		name string
		v    string
		bi   *debug.BuildInfo
		want string
	}{
		{"ldflags wins", "v1.2.3", &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, "todo v1.2.3\n"},
		{"build info", "", &debug.BuildInfo{Main: debug.Module{Version: "v0.4.0"}}, "todo v0.4.0\n"},
		{"devel", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "todo dev\n"},
		{"empty module version", "", &debug.BuildInfo{}, "todo dev\n"},
		{"no build info", "", nil, "todo dev\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setVersion(t, tt.v, tt.bi)
			var out, errb bytes.Buffer
			if code := run([]string{"version"}, &out, &errb, "x"); code != 0 || out.String() != tt.want || errb.Len() != 0 {
				t.Errorf("code %d, out %q, err %q; want %q", code, out.String(), errb.String(), tt.want)
			}
		})
	}
}

func TestVersionExtraArg(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"version", "extra"}, &out, &errb, "x"); code != 2 || out.Len() != 0 ||
		strings.Count(errb.String(), "\n") != 1 || !strings.HasPrefix(errb.String(), "todo: ") {
		t.Errorf("code %d, out %q, err %q", code, out.String(), errb.String())
	}
}
