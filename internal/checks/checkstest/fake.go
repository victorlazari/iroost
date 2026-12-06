// Package checkstest is a computer that exists only in a test: which programs it has, what they print, its files
// and folders. It records every command it is asked to run and every file it is asked to write.
package checkstest

import (
	"context"
	"errors"
	"sort"
	"strings"
)

// System is the stand-in. The zero value is an empty Mac with an Apple chip.
type System struct {
	GOOS, GOARCH string
	Programs     map[string]string   // name → path
	Outputs      map[string]string   // "tmux -V" → what it prints; a command not listed fails
	Files        map[string]string   // path → text
	Folders      map[string][]string // path → the names inside
	Env          map[string]string
	OnShell      func(command string) error // what a command run on the terminal does; nil: nothing, no error

	Shells []string // every command run on the terminal, in order
	Asked  []string // every command whose output was asked for
	Writes []string // every path written
}

func (s *System) OS() string {
	if s.GOOS == "" {
		return "darwin"
	}
	return s.GOOS
}

func (s *System) Arch() string {
	if s.GOARCH == "" {
		return "arm64"
	}
	return s.GOARCH
}

func (s *System) Getenv(k string) string { return s.Env[k] }

// Look finds a program by its name, or by its path when a path is given.
func (s *System) Look(name string) string {
	if !strings.Contains(name, "/") {
		return s.Programs[name]
	}
	if _, ok := s.Files[name]; ok {
		return name
	}
	for _, path := range s.Programs {
		if path == name {
			return name
		}
	}
	return ""
}

func (s *System) Out(_ context.Context, name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	s.Asked = append(s.Asked, line)
	out, ok := s.Outputs[line]
	if !ok {
		return "", errors.New("exit status 1")
	}
	return out, nil
}

func (s *System) Exists(path string) bool {
	_, file := s.Files[path]
	_, folder := s.Folders[path]
	return file || folder
}

func (s *System) Read(path string) (string, bool) {
	text, ok := s.Files[path]
	return text, ok
}

func (s *System) Dirs(path string) ([]string, bool) {
	names, ok := s.Folders[path]
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	return sorted, ok
}

func (s *System) Write(path, text string) error {
	if s.Files == nil {
		s.Files = map[string]string{}
	}
	s.Files[path] = text
	s.Writes = append(s.Writes, path)
	return nil
}

func (s *System) MakeFolder(path string) error {
	if s.Folders == nil {
		s.Folders = map[string][]string{}
	}
	s.Folders[path] = []string{}
	s.Writes = append(s.Writes, path)
	return nil
}

func (s *System) Shell(_ context.Context, command string) error {
	s.Shells = append(s.Shells, command)
	if s.OnShell == nil {
		return nil
	}
	return s.OnShell(command)
}
