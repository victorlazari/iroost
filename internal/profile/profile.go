// Package profile reads what a person has configured: the profiles (one machine each) and the sidebar layout. The
// files and their formats are the zsh tool's, unchanged: ~/.config/iroost/profiles/NAME.conf and layout.conf.
package profile

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Paths are the folders iroost keeps its files in.
type Paths struct {
	Config   string // profiles, layout.conf
	Profiles string
	State    string // the cache: last rows, pull requests, the viewer's files
}

// PathsFromEnv resolves the folders as bin/iroost does: IROOST_CONFIG, then XDG_CONFIG_HOME, then ~/.config; the
// state under XDG_CACHE_HOME or ~/.cache.
func PathsFromEnv(getenv func(string) string) Paths {
	home := getenv("HOME")
	config := getenv("IROOST_CONFIG")
	if config == "" {
		config = filepath.Join(orDefault(getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "iroost")
	}
	cache := orDefault(getenv("XDG_CACHE_HOME"), filepath.Join(home, ".cache"))
	return Paths{Config: config, Profiles: filepath.Join(config, "profiles"), State: filepath.Join(cache, "iroost")}
}

// Layout is the path of the sidebar layout file.
func (p Paths) Layout() string { return filepath.Join(p.Config, "layout.conf") }

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// Kind says how a profile's machine is reached.
type Kind string

const (
	Local Kind = "local"
	SSH   Kind = "ssh"
)

// Profile is one machine whose sessions the panel lists.
type Profile struct {
	Name  string
	Type  Kind
	Host  string // ssh: user@host
	Key   string // ssh, optional: the private key file's path (never its contents)
	Port  string // ssh, optional
	Root  string
	Repos string
	Only  string // list only the sessions inside this folder
	// The agents' programs on that machine: a path, or a name found on its PATH. Only Claude is required there.
	Claude   string
	Agy      string
	Opencode string
}

// Parse reads a profile's KEY=value lines as data. A leading ~ in key= is home; other paths keep theirs, because
// the profile's own machine expands them.
func Parse(name string, r io.Reader, home string) (Profile, error) {
	p := Profile{Name: name, Claude: "claude", Agy: "agy", Opencode: "opencode"}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), "=")
		p.set(k, v, home)
	}
	if err := sc.Err(); err != nil {
		return Profile{}, fmt.Errorf("profile '%s': %w", name, err)
	}
	if p.Type != Local && p.Type != SSH {
		return Profile{}, fmt.Errorf("profile '%s' needs type=local or type=ssh", name)
	}
	if p.Type == SSH && p.Host == "" {
		return Profile{}, fmt.Errorf("profile '%s' needs host=", name)
	}
	return p, nil
}

func (p *Profile) set(k, v, home string) {
	switch k {
	case "type":
		p.Type = Kind(v)
	case "host":
		p.Host = v
	case "key":
		if strings.HasPrefix(v, "~") {
			v = home + v[1:]
		}
		p.Key = v
	case "port":
		p.Port = v
	case "root":
		p.Root = v
	case "repos":
		p.Repos = v
	case "only":
		p.Only = v
	case "claude":
		p.Claude = v
	case "agy":
		p.Agy = v
	case "opencode":
		p.Opencode = v
	}
}

// Load reads profile NAME from the profiles folder.
func Load(dir, name, home string) (Profile, error) {
	f, err := os.Open(filepath.Join(dir, name+".conf"))
	if err != nil {
		return Profile{}, fmt.Errorf("no profile '%s' (see: iroost profile list)", name)
	}
	defer f.Close()
	return Parse(name, f, home)
}

// Names lists the profiles: those the layout orders first, in its order, then the rest by name.
func Names(dir string, l Layout) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.conf"))
	sort.Strings(files)
	have := map[string]bool{}
	for _, f := range files {
		have[strings.TrimSuffix(filepath.Base(f), ".conf")] = true
	}
	var out []string
	add := func(n string) {
		if have[n] {
			out = append(out, n)
			delete(have, n)
		}
	}
	for _, n := range l.Order {
		add(n)
	}
	for _, f := range files {
		add(strings.TrimSuffix(filepath.Base(f), ".conf"))
	}
	return out
}
