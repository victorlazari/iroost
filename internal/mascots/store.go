package mascots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorlazari/iroost/internal/alert"
)

// Choice is a session's assigned theme and 1-based character ID.
type Choice struct {
	Theme string `json:"theme"`
	ID    int    `json:"id"`
}

// Stats tracks how many times a mascot has been petted and how many tasks its session finished.
type Stats struct {
	Pets  int `json:"pets"`
	Tasks int `json:"tasks"`
}

// Store persists the active mascot theme, per-session mascot picks, and pet/task milestone stats.
type Store struct {
	ConfigDir string
	StateDir  string
}

// ActiveTheme returns the chosen global mascot theme ("pokemon" by default), overridden by env if non-empty.
func (s Store) ActiveTheme(env string) string {
	if t := strings.TrimSpace(env); t != "" {
		return t
	}
	if s.ConfigDir != "" {
		if b, err := os.ReadFile(filepath.Join(s.ConfigDir, "mascot-theme")); err == nil {
			if t := strings.TrimSpace(string(b)); t != "" {
				return t
			}
		}
	}
	return "pokemon"
}

// SetActiveTheme persists the global mascot theme.
func (s Store) SetActiveTheme(theme string) {
	if s.ConfigDir == "" || theme == "" {
		return
	}
	if os.MkdirAll(s.ConfigDir, 0o755) == nil {
		_ = os.WriteFile(filepath.Join(s.ConfigDir, "mascot-theme"), []byte(theme+"\n"), 0o644)
	}
}

func (s Store) choicePath(profile, session string) string {
	return filepath.Join(s.StateDir, "mascots", profile, alert.FileName(session)+".json")
}

// Chosen returns the session's explicitly saved mascot choice, or zero value if none.
func (s Store) Chosen(profile, session string) (Choice, bool) {
	b, err := os.ReadFile(s.choicePath(profile, session))
	if err != nil {
		return Choice{}, false
	}
	var c Choice
	if json.Unmarshal(b, &c) != nil || c.Theme == "" || c.ID < 1 {
		return Choice{}, false
	}
	return c, true
}

// Set saves a session's chosen mascot theme and character ID.
func (s Store) Set(profile, session, theme string, id int) {
	p := s.choicePath(profile, session)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(Choice{Theme: theme, ID: id})
	_ = os.WriteFile(p, append(b, '\n'), 0o644)
}

func (s Store) takenInTheme(theme string) map[int]bool {
	taken := map[int]bool{}
	files, _ := filepath.Glob(filepath.Join(s.StateDir, "mascots", "*", "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var c Choice
		if json.Unmarshal(b, &c) == nil && c.Theme == theme && c.ID > 0 {
			taken[c.ID] = true
		}
	}
	return taken
}

// Assign returns the session's character in defaultTheme (or its saved override), assigning a unique one on first sight.
func (s Store) Assign(reg *Registry, defaultTheme, profile, session string) Choice {
	if c, ok := s.Chosen(profile, session); ok {
		if c.Theme == "pokemon" || reg.Pack(c.Theme) != nil {
			return c
		}
	}
	p := reg.Pack(defaultTheme)
	if p == nil || len(p.Characters) == 0 {
		return Choice{Theme: "pokemon", ID: 1}
	}
	count := len(p.Characters)
	taken := s.takenInTheme(defaultTheme)
	idx := int(cksum([]byte(profile+"/"+session))%uint32(count)) + 1
	for range count {
		if !taken[p.Characters[idx-1].ID] {
			break
		}
		idx = idx%count + 1
	}
	ch := Choice{Theme: defaultTheme, ID: p.Characters[idx-1].ID}
	s.Set(profile, session, ch.Theme, ch.ID)
	return ch
}

func (s Store) statsPath(profile, session string) string {
	return filepath.Join(s.StateDir, "pet-stats", profile, alert.FileName(session)+".json")
}

// StatsOf returns the stored pet and finished-task counts for a session.
func (s Store) StatsOf(profile, session string) Stats {
	b, err := os.ReadFile(s.statsPath(profile, session))
	if err != nil {
		return Stats{}
	}
	var st Stats
	_ = json.Unmarshal(b, &st)
	return st
}

func (s Store) saveStats(profile, session string, st Stats) {
	p := s.statsPath(profile, session)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(st)
	_ = os.WriteFile(p, append(b, '\n'), 0o644)
}

// RecordPet increments the pet count for a session and returns the updated stats.
func (s Store) RecordPet(profile, session string) Stats {
	st := s.StatsOf(profile, session)
	st.Pets++
	s.saveStats(profile, session, st)
	return st
}

// RecordTask increments the finished-task count for a session and returns the updated stats.
func (s Store) RecordTask(profile, session string) Stats {
	st := s.StatsOf(profile, session)
	st.Tasks++
	s.saveStats(profile, session, st)
	return st
}

func cksum(b []byte) uint32 {
	var crc uint32
	feed := func(c byte) {
		crc ^= uint32(c) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	for _, c := range b {
		feed(c)
	}
	for n := len(b); n > 0; n >>= 8 {
		feed(byte(n))
	}
	return ^crc
}
