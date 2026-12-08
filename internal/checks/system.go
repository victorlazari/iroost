package checks

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/victorlazari/iroost/internal/cli"
)

// Real is the computer iroost is running on.
type Real struct {
	getenv         func(string) string
	stdin          io.Reader
	stdout, stderr io.Writer
}

// NewReal is this computer, with the terminal of e for the commands that need one.
func NewReal(e *cli.Env) Real {
	return Real{getenv: e.Getenv, stdin: e.Stdin, stdout: e.Stdout, stderr: e.Stderr}
}

func (Real) OS() string                 { return runtime.GOOS }
func (Real) Arch() string               { return runtime.GOARCH }
func (r Real) Getenv(key string) string { return r.getenv(key) }

func (Real) Look(program string) string {
	path, err := exec.LookPath(program)
	if err != nil {
		return ""
	}
	return path
}

func (Real) Out(ctx context.Context, program string, args ...string) (string, error) {
	var out, errs bytes.Buffer
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if out.Len() == 0 {
		return errs.String(), err
	}
	return out.String(), err
}

func (Real) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (Real) Read(path string) (string, bool) {
	text, err := os.ReadFile(path)
	return string(text), err == nil
}

// Dirs lists the folders inside path that a person would call projects: no files, nothing hidden.
func (Real) Dirs(path string) ([]string, bool) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, false
	}
	var names []string
	for _, e := range entries {
		if info, err := os.Stat(filepath.Join(path, e.Name())); err == nil && info.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names, true
}

// Write replaces a file's text. A new file is readable by the person only; one that was there keeps its mode.
func (Real) Write(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, []byte(text), mode)
}

func (Real) MakeFolder(path string) error { return os.MkdirAll(path, 0o755) }

func (r Real) Shell(ctx context.Context, command string) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = r.stdin, r.stdout, r.stderr
	return cmd.Run()
}
