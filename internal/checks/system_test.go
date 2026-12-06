package checks

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
)

// here is the real computer, with its files in a folder of the test's own.
func here(t *testing.T) (Real, string, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	var out bytes.Buffer
	env := map[string]string{"HOME": dir, "PATH": os.Getenv("PATH")}
	return NewReal(&cli.Env{Getenv: func(k string) string { return env[k] }, Stdin: strings.NewReader("typed\n"), Stdout: &out, Stderr: &out}), dir, &out
}

func TestTheRealComputerAnswers(t *testing.T) {
	s, dir, _ := here(t)
	if s.OS() != runtime.GOOS || s.Arch() != runtime.GOARCH || s.Getenv("HOME") != dir {
		t.Errorf("os %s arch %s home %s", s.OS(), s.Arch(), s.Getenv("HOME"))
	}
	if s.Look("sh") == "" || s.Look("no-such-program-anywhere") != "" || s.Look(filepath.Join(dir, "nothing")) != "" {
		t.Error("sh is on every computer; a made-up program is on none")
	}
	if out, err := s.Out(context.Background(), "sh", "-c", "echo yes"); err != nil || out != "yes\n" {
		t.Errorf("out %q err %v", out, err)
	}
	// What a program says on the error stream is its answer when it says nothing else (ssh greets there).
	if out, _ := s.Out(context.Background(), "sh", "-c", "echo hi >&2; exit 1"); out != "hi\n" {
		t.Errorf("stderr answer %q", out)
	}
	if out, _ := s.Out(context.Background(), "sh", "-c", "echo real; echo noise >&2"); out != "real\n" {
		t.Errorf("stdout wins: %q", out)
	}
	if _, err := s.Out(context.Background(), "sh", "-c", "exit 3"); err == nil {
		t.Error("a failing program reported no error")
	}
}

func TestTheRealComputersFilesAndFolders(t *testing.T) {
	s, dir, _ := here(t)
	file := filepath.Join(dir, "a", "b", "settings")
	if s.Exists(file) {
		t.Fatal("exists before it was written")
	}
	if _, ok := s.Read(file); ok {
		t.Fatal("read a file that is not there")
	}
	if err := s.Write(file, "one\n"); err != nil {
		t.Fatal(err)
	}
	if text, ok := s.Read(file); !ok || text != "one\n" || !s.Exists(file) {
		t.Errorf("read %q %v", text, ok)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("a new file is the person's alone: %v", info.Mode().Perm())
	}
	// A file that was there keeps who may read it.
	_ = os.Chmod(file, 0o644)
	_ = s.Write(file, "two\n")
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o644 {
		t.Errorf("mode changed to %v", info.Mode().Perm())
	}
	folder := filepath.Join(dir, "projects")
	if _, ok := s.Dirs(folder); ok {
		t.Fatal("listed a folder that is not there")
	}
	if err := s.MakeFolder(filepath.Join(folder, "one")); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(folder, "notes.txt"), nil, 0o600)
	_ = os.Mkdir(filepath.Join(folder, ".hidden"), 0o700)
	if names, ok := s.Dirs(folder); !ok || strings.Join(names, ",") != "one" {
		t.Errorf("folders inside = %v %v (files and hidden folders are not projects)", names, ok)
	}
}

func TestACommandOnTheTerminalUsesThePersonsStreams(t *testing.T) {
	s, _, out := here(t)
	if err := s.Shell(context.Background(), "read a; echo got $a"); err != nil || out.String() != "got typed\n" {
		t.Errorf("out %q err %v", out.String(), err)
	}
	if err := s.Shell(context.Background(), "exit 2"); err == nil {
		t.Error("a failing command reported no error")
	}
}
