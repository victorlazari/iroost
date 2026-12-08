package prs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Every is how often GitHub is asked at most (the search takes about a second).
const Every = time.Minute

// longAgo is the modification time of a list that must be fetched again.
var longAgo = time.Unix(0, 0)

// Store is the cached list, a file in the state folder. Its modification time is when GitHub was last asked.
type Store struct{ Path string }

// Load reads the cached list; false when there is none yet.
func (s Store) Load() (List, bool) {
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return List{}, false
	}
	return Parse(string(b))
}

// Due reports whether GitHub should be asked now.
func (s Store) Due(now time.Time) bool {
	st, err := os.Stat(s.Path)
	return err != nil || now.Sub(st.ModTime()) >= Every
}

// Expire makes the next ask fetch. The list on disk stays until a fetch has a new one: deleting it would let one
// failed fetch (a rate limit, no network, a stale token) wipe the section from the panel.
func (s Store) Expire() {
	if _, err := os.Stat(s.Path); err == nil {
		_ = os.Chtimes(s.Path, longAgo, longAgo)
	}
}

// Keep records a fetch made at now. A failed one keeps the last list and waits a minute too. gh failing for a moment
// must not swap its full list for the SSH key's public PRs: the last gh list stays.
func (s Store) Keep(l List, fetchErr error, now time.Time) {
	old, had := s.Load()
	if fetchErr != nil || (l.Source == "ssh" && had && old.Source == "gh") {
		if _, err := os.Stat(s.Path); err != nil {
			_ = os.WriteFile(s.Path, nil, 0o644) // no list yet: an empty file, so the next ask still waits its minute
		}
	} else {
		tmp := fmt.Sprintf("%s.%d", s.Path, os.Getpid())
		if err := os.WriteFile(tmp, []byte(l.Encode()), 0o644); err != nil || os.Rename(tmp, s.Path) != nil {
			os.Remove(tmp)
			return
		}
	}
	s.sweep(now)
	_ = os.Chtimes(s.Path, now, now)
}

// sweep removes the temp files of panels that were killed before they renamed theirs: older than Every, since a
// newer one may be another panel's write in progress. It lists the folder and matches names, so a folder whose name
// holds [, * or ? is no pattern. now is the real clock, as the files' times are.
func (s Store) sweep(now time.Time) {
	entries, _ := os.ReadDir(filepath.Dir(s.Path))
	prefix := filepath.Base(s.Path) + "."
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) >= Every {
			os.Remove(filepath.Join(filepath.Dir(s.Path), e.Name()))
		}
	}
}
