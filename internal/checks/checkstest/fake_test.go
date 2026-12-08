package checkstest

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTheFakeComputerAnswersLikeAComputer(t *testing.T) {
	s := &System{Programs: map[string]string{"tmux": "/b/tmux"}, Outputs: map[string]string{"tmux -V": "tmux 3.8"},
		Files: map[string]string{"/h/claude": ""}, Folders: map[string][]string{"/h": {"b", "a"}}, Env: map[string]string{"HOME": "/h"}}
	if s.OS() != "darwin" || s.Arch() != "arm64" || s.Getenv("HOME") != "/h" {
		t.Errorf("the zero computer is a Mac with an Apple chip: %s %s", s.OS(), s.Arch())
	}
	other := &System{GOOS: "linux", GOARCH: "amd64"}
	if other.OS() != "linux" || other.Arch() != "amd64" {
		t.Errorf("a named system: %s %s", other.OS(), other.Arch())
	}
	// A program is found by its name, or by its path when a path is asked for.
	for name, want := range map[string]string{"tmux": "/b/tmux", "/b/tmux": "/b/tmux", "/h/claude": "/h/claude", "git": "", "/b/git": ""} {
		if got := s.Look(name); got != want {
			t.Errorf("Look(%q) = %q, want %q", name, got, want)
		}
	}
	if out, err := s.Out(context.Background(), "tmux", "-V"); err != nil || out != "tmux 3.8" {
		t.Errorf("out %q %v", out, err)
	}
	if _, err := s.Out(context.Background(), "git", "--version"); err == nil {
		t.Error("a command nobody listed must fail")
	}
	if strings.Join(s.Asked, "|") != "tmux -V|git --version" {
		t.Errorf("asked %v", s.Asked)
	}
	if !s.Exists("/h") || !s.Exists("/h/claude") || s.Exists("/nope") {
		t.Error("files and folders exist; what is in neither does not")
	}
	if names, ok := s.Dirs("/h"); !ok || strings.Join(names, ",") != "a,b" || strings.Join(s.Folders["/h"], ",") != "b,a" {
		t.Errorf("dirs %v %v (sorted, the computer's own list untouched)", names, ok)
	}
	if _, ok := s.Dirs("/nope"); ok {
		t.Error("listed a folder that is not there")
	}
	if _, ok := s.Read("/nope"); ok {
		t.Error("read a file that is not there")
	}
}

func TestTheFakeComputerRecordsWhatChangesIt(t *testing.T) {
	s := &System{}
	if err := s.Write("/f", "x"); err != nil || s.Files["/f"] != "x" {
		t.Errorf("write: %v %v", err, s.Files)
	}
	if err := s.MakeFolder("/d"); err != nil || !s.Exists("/d") {
		t.Errorf("make folder: %v", err)
	}
	if text, ok := s.Read("/f"); !ok || text != "x" {
		t.Errorf("read %q %v", text, ok)
	}
	if err := s.Shell(context.Background(), "one"); err != nil {
		t.Errorf("a command with nothing set to happen: %v", err)
	}
	s.OnShell = func(c string) error { return errors.New("failed " + c) }
	if err := s.Shell(context.Background(), "two"); err == nil || err.Error() != "failed two" {
		t.Errorf("err %v", err)
	}
	if strings.Join(s.Shells, "|") != "one|two" || strings.Join(s.Writes, "|") != "/f|/d" {
		t.Errorf("shells %v writes %v", s.Shells, s.Writes)
	}
}
