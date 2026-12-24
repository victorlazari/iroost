package alert

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
)

// Store is the state folder's seen/ and unread/ trees, in the zsh tool's format.
type Store struct{ Dir string }

// FileName is a session's name as one file name (a session made with plain tmux may hold a /).
func FileName(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "%", "%25"), "/", "%2F")
}

func (s Store) path(tree, profile, name string) string {
	return filepath.Join(s.Dir, tree, profile, FileName(name))
}

// seen reads seen/PROFILE/NAME: "ts<US>state<US>waitfor", or an older "state<US>waitfor".
func (s Store) seen(profile, name string, now time.Time) seen {
	p := s.path("seen", profile, name)
	b, err := os.ReadFile(p)
	if err != nil {
		return seen{}
	}
	out := seen{exists: true}
	if st, err := os.Stat(p); err == nil {
		out.fresh = now.Sub(st.ModTime()) < time.Minute
	}
	f := strings.SplitN(strings.TrimRight(string(b), "\n"), "\x1f", 3)
	if at, err := strconv.ParseFloat(f[0], 64); err == nil {
		out.at = at
		f = f[1:]
	}
	f = append(f, "", "")
	out.state, out.waitFor = collect.State(f[0]), f[1]
	return out
}

func (s Store) writeSeen(profile, name string, at float64, sess collect.Session, now time.Time) {
	p := s.path("seen", profile, name)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	if os.WriteFile(p, []byte(fmt.Sprintf("%.6f\x1f%s\x1f%s\n", at, sess.State, sess.WaitFor)), 0o644) == nil {
		_ = os.Chtimes(p, now, now)
	}
}

func (s Store) markUnread(profile, name string, k Kind) {
	p := s.path("unread", profile, name)
	if os.MkdirAll(filepath.Dir(p), 0o755) == nil {
		_ = os.WriteFile(p, []byte(string(k)+"\n"), 0o644)
	}
}

// Read marks a session as looked at.
func (s Store) Read(profile, name string) { _ = os.Remove(s.path("unread", profile, name)) }

// Unread returns the unread sessions among rows, keyed PROFILE/NAME, with why each is unread.
func (s Store) Unread(rows []collect.Rows) map[string]Kind {
	marks := map[string]Kind{}
	for _, r := range rows {
		for _, sess := range r.Sessions {
			if b, err := os.ReadFile(s.path("unread", r.Profile, sess.Name)); err == nil {
				marks[r.Profile+"/"+sess.Name] = Kind(strings.TrimSpace(string(b)))
			}
		}
	}
	return marks
}

// sweep removes what ended sessions left: a new session with an old name starts fresh. The Pokémon a session was
// given goes with it, as in zsh.
func (s Store) sweep(profile string, live map[string]bool) {
	for _, tree := range []string{"seen", "unread", "pokemon"} {
		entries, _ := os.ReadDir(filepath.Join(s.Dir, tree, profile))
		for _, e := range entries {
			if !live[e.Name()] {
				_ = os.RemoveAll(filepath.Join(s.Dir, tree, profile, e.Name()))
			}
		}
	}
}

// Forget removes everything kept about a profile's sessions (the profile was removed), under the lock a refresh
// holds while it writes there.
func (s Store) Forget(profile string) {
	if s.lock(2 * time.Second) {
		defer s.unlock()
	}
	for _, tree := range []string{"seen", "unread", "pokemon"} {
		_ = os.RemoveAll(filepath.Join(s.Dir, tree, profile))
	}
}

// lock takes seen.lock (a folder holding this process's pid), shared with zsh's refreshes. A lock whose refresh is
// gone (its process is dead, or it is older than 10 s) is broken.
func (s Store) lock(wait time.Duration) bool {
	l := filepath.Join(s.Dir, "seen.lock")
	_ = os.MkdirAll(s.Dir, 0o755)
	deadline := time.Now().Add(wait)
	for {
		if os.Mkdir(l, 0o755) == nil {
			_ = os.WriteFile(filepath.Join(l, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
			return true
		}
		if abandoned(l) {
			// Renamed before it is removed, so two panels never both break it and take it.
			gone := fmt.Sprintf("%s.%d", l, os.Getpid())
			if os.Rename(l, gone) == nil {
				_ = os.RemoveAll(gone)
			}
			continue
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func abandoned(lock string) bool {
	st, err := os.Stat(lock)
	if err != nil {
		return false
	}
	age := time.Since(st.ModTime())
	b, err := os.ReadFile(filepath.Join(lock, "pid"))
	if err != nil {
		return age > time.Second // no pid yet: its owner is between mkdir and the write
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return age > 10*time.Second || errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) // a pid that is no number is 0: never ESRCH
}

func (s Store) unlock() {
	l := filepath.Join(s.Dir, "seen.lock")
	if b, err := os.ReadFile(filepath.Join(l, "pid")); err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(os.Getpid()) {
		_ = os.RemoveAll(l)
	}
}

// Rename moves what the panel keeps about a profile to the profile's new name, so the panel follows a rename: its
// sessions' alert state, unread marks and Pokémon, its last rows, and a viewer on OLD/session, which is on
// NEW/session now. Under the lock a refresh holds while it writes there.
func (s Store) Rename(old, renamed string) {
	if _, err := os.Stat(s.Dir); err != nil {
		return
	}
	if s.lock(2 * time.Second) {
		defer s.unlock()
	}
	for _, tree := range []string{"seen", "unread", "pokemon"} {
		from := filepath.Join(s.Dir, tree, old)
		if _, err := os.Stat(from); err == nil {
			_ = os.RemoveAll(filepath.Join(s.Dir, tree, renamed))
			_ = os.Rename(from, filepath.Join(s.Dir, tree, renamed))
		}
	}
	_ = os.Rename(filepath.Join(s.Dir, "raw-"+old), filepath.Join(s.Dir, "raw-"+renamed))
	_ = os.Remove(filepath.Join(s.Dir, "down-"+old))
	for _, pattern := range []string{"*.target", "*.target.on", "*.target.detached"} {
		targets, _ := filepath.Glob(filepath.Join(s.Dir, pattern))
		for _, t := range targets {
			if b, err := os.ReadFile(t); err == nil && strings.HasPrefix(string(b), old+"/") {
				_ = os.WriteFile(t, []byte(renamed+strings.TrimPrefix(string(b), old)), 0o644)
			}
		}
	}
}
