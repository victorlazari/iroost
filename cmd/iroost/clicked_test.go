package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/layout"
	"github.com/victorlazari/iroost/internal/notify"
	"github.com/victorlazari/iroost/internal/profile"
)

// The layout's _goto and the notifier's _clicked agree on the exit code for "no panel here". Every program that could
// show a notification is a stand-in that writes what it was given to a file.
func TestAClickWithNoPanelOpenSaysIroostIsNotOpen(t *testing.T) {
	dir := t.TempDir()
	posted := filepath.Join(dir, "posted")
	stub := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\n{ echo \"$@\"; cat; } >>'" + posted + "'\n"
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "config")
	// A Mac posts through the app when there is one; Linux through notify-send.
	stub(filepath.Join(config, "notifier", "iroost.app", "Contents", "MacOS", "applet"))
	for _, name := range []string{"osascript", "terminal-notifier", "notify-send"} {
		stub(filepath.Join(dir, "bin", name))
	}
	t.Setenv("HOME", dir)
	t.Setenv("TMUX", "")
	t.Setenv("PATH", filepath.Join(dir, "bin")+":/usr/bin:/bin")
	vars := map[string]string{"HOME": dir, "DISPLAY": ":0"}
	e := &cli.Env{Getenv: func(k string) string { return vars[k] }, Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{}, Home: dir, Self: "/opt/bin/iroost",
		Paths: profile.Paths{Config: config, Profiles: filepath.Join(config, "profiles"), State: filepath.Join(dir, "cache", "iroost")}}

	code := notify.Verbs(layout.Verbs()["_goto"])["_clicked"](e, []string{"mac", "api"})
	got, _ := os.ReadFile(posted)
	if code != 2 || !strings.Contains(string(got), "iroost is not open") || !strings.Contains(string(got), "api (mac)") {
		t.Fatalf("code %d, posted %q", code, got)
	}
}
