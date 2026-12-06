package clip

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

func has(names ...string) func(string) bool {
	return func(p string) bool {
		for _, n := range names {
			if n == p {
				return true
			}
		}
		return false
	}
}

func env(kv ...string) func(string) string {
	return func(k string) string {
		for i := 0; i < len(kv); i += 2 {
			if kv[i] == k {
				return kv[i+1]
			}
		}
		return ""
	}
}

func TestTheClipboardProgramOfThisComputer(t *testing.T) {
	for name, c := range map[string]struct{ got, want []string }{
		"a Mac":              {Program(has("pbcopy", "xclip"), env("DISPLAY", ":0")), []string{"pbcopy"}},
		"Wayland":            {Program(has("wl-copy", "xclip"), env("WAYLAND_DISPLAY", "w", "DISPLAY", ":0")), []string{"wl-copy"}},
		"X":                  {Program(has("wl-copy", "xclip"), env("DISPLAY", ":0")), []string{"xclip", "-selection", "clipboard"}},
		"Wayland, no tool":   {Program(has("xclip"), env("WAYLAND_DISPLAY", "w")), nil},
		"no display":         {Program(has("wl-copy", "xclip"), env()), nil},
		"a display, no tool": {Program(has(), env("WAYLAND_DISPLAY", "w", "DISPLAY", ":0")), nil},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: %v", name, c.got)
		}
	}
}

func TestRunGivesTheTextToTheProgram(t *testing.T) {
	out := t.TempDir() + "/out"
	if !Run([]string{"sh", "-c", `cat >"$0"`, out}, "copied text") {
		t.Fatal("the program ran")
	}
	if got, _ := os.ReadFile(out); string(got) != "copied text" {
		t.Fatalf("%q", got)
	}
	if Run(nil, "x") || Run([]string{"false"}, "x") || Run([]string{out + "-none"}, "x") {
		t.Fatal("no program, one that fails, one that is not there: not copied")
	}
}

func TestTheTerminalIsAskedWithOSC52(t *testing.T) {
	var b bytes.Buffer
	Terminal(&b, "hi")
	if b.String() != "\x1b]52;c;aGk=\a" {
		t.Fatalf("%q", b.String())
	}
}
