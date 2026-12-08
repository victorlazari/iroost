package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var nameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// CleanName is the name to use for the one asked for: a _ becomes a dash.
func CleanName(name string) string { return strings.ReplaceAll(name, "_", "-") }

// NameProblem says what is wrong with a new profile's name in the profiles folder dir; empty when it is fine.
func NameProblem(dir, name string) string {
	if !nameForm.MatchString(name) {
		return "profile name: lowercase letters, digits and dashes"
	}
	if _, err := os.Lstat(filepath.Join(dir, name+".conf")); err == nil {
		return fmt.Sprintf("profile '%s' exists (iroost profile remove %s first)", name, name)
	}
	return ""
}

// The usual folders for repositories, under home.
var usualRepos = []string{"github", "Github", "GitHub", "code", "Code", "dev", "Developer", "src", "projects", "Projects",
	"work", "repos", "Documents/GitHub"}

// GuessRepos is the first of the usual folders for repositories that exists under home; empty when none does. It
// is a suggestion to show, never an answer to take.
func GuessRepos(home string) string {
	for _, d := range usualRepos {
		if st, err := os.Stat(filepath.Join(home, d)); err == nil && st.IsDir() {
			return filepath.Join(home, d)
		}
	}
	return ""
}

// line is "key=value\n", or nothing for an empty value.
func line(key, value string) string {
	if value == "" {
		return ""
	}
	return key + "=" + value + "\n"
}

// reach is the lines that say where the machine is. A profile opens and lists only the sessions inside its
// repositories folder, so root= and only= are written equal to repos=.
func (p Profile) reach() string {
	s := "type=" + string(p.Type) + "\n"
	if p.Type == SSH {
		s += line("host", p.Host) + line("key", p.Key) + line("port", p.Port)
	}
	return s + "repos=" + p.Repos + "\nroot=" + p.Repos + "\nonly=" + p.Repos + "\n"
}

// Text is a new profile's file, written on date (2026-12-06).
func (p Profile) Text(date string) string {
	return fmt.Sprintf("# iroost profile: %s (written %s). Keep it out of git.\n", p.Name, date) + p.reach() +
		"claude=" + p.Claude + "\n" + line("agy", p.Agy) + line("opencode", p.Opencode)
}

// asked are the lines `profile edit` writes itself.
var asked = regexp.MustCompile(`^(#|(type|host|key|port|repos|root|only)=)`)

// Edited is the profile's file after an edit: old is the file as it was, whose other lines (claude=, anything a
// person added) stay; agy and opencode are those programs as found on the machine, written only when old named none.
func (p Profile) Edited(old, date, agy, opencode string) string {
	s := fmt.Sprintf("# iroost profile: %s (edited %s). Keep it out of git.\n", p.Name, date) + p.reach()
	has := map[string]bool{}
	for _, l := range strings.Split(old, "\n") {
		if l == "" || asked.MatchString(l) {
			continue
		}
		k, _, _ := strings.Cut(l, "=")
		has[k] = true
		s += l + "\n"
	}
	if !has["agy"] {
		s += line("agy", agy)
	}
	if !has["opencode"] {
		s += line("opencode", opencode)
	}
	return s
}

// Save writes profile NAME's file whole (never half a file), readable by its owner only, in a folder only its owner
// can list: profiles hold hosts and key paths.
func Save(dir, name, text string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0o700)
	path := filepath.Join(dir, name+".conf")
	if err := os.WriteFile(path+".new", []byte(text), 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".new", path); err != nil {
		_ = os.Remove(path + ".new")
		return err
	}
	return nil
}
