package setup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"path"
	"sort"
	"strings"

	"github.com/victorlazari/iroost/internal/checks"
	"github.com/victorlazari/iroost/internal/profile"
)

// The usual folders for projects, looked for in the person's home.
var usual = []string{"github", "Github", "GitHub", "code", "Code", "dev", "Developer", "src", "projects", "Projects", "work",
	"repos", "Documents/GitHub"}

// candidates are the usual folders that are there, the fullest first, four at most. Where capitals do not matter
// (a Mac), ~/github and ~/Github are one folder: it is listed once.
func candidates(s checks.System, home string) []Folder {
	var out []Folder
	seen := map[string]bool{}
	for _, name := range usual {
		names, ok := s.Dirs(home + "/" + name)
		same := strings.ToLower(name) + "\x00" + strings.Join(names, "\x00")
		if !ok || seen[same] {
			continue
		}
		seen[same] = true
		out = append(out, Folder{Path: home + "/" + name, Count: len(names)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out[:min(len(out), 4)]
}

// local is what this computer says besides its programs. It changes nothing.
func local(ctx context.Context, o Outside, f checks.Facts) Local {
	s := o.System
	home := s.Getenv("HOME")
	l := Local{Home: home, Candidates: candidates(s, home), RC: startupFile(s.Getenv("SHELL"), home), SSH: s.Look("ssh") != ""}
	name, _ := s.Out(ctx, "hostname", "-s")
	l.Host = asName(strings.TrimSpace(name))
	rc, _ := s.Read(l.RC)
	l.HookLines = hookLines(rc)
	settings, _ := s.Read(o.Config + "/settings.conf")
	sound, _ := setting(settings, "sound")
	pictures, _ := s.Read(o.Config + "/pokemon")
	l.Extras = Extras{Sound: sound != "0", Start: l.RC != "", Pictures: strings.TrimSpace(pictures) != "off"}
	if f.GitHub.Via == "gh" || f.GitHub.Via == "gh-without-token" {
		l.PRs = checks.OpenPullRequests(ctx, s)
	}
	return l
}

// settle moves a page that the computer has already answered on to the one after it.
func settle(w Wizard) Wizard {
	switch {
	case len(w.F.MissingHelpers()) > 0:
		w.Page = "look"
	case w.Page == "claude" && w.F.Claude.Found:
		w.Page = folderPage(w)
	case w.Page == "folder":
		w.Page = folderPage(w)
	case w.Page == "github":
		return githubPage(w)
	}
	return w
}

// look reads the computer again and goes to page then.
func look(ctx context.Context, o Outside, then string) Update {
	f := checks.Detect(ctx, o.System)
	l := local(ctx, o, f)
	return func(w Wizard) Wizard {
		w.F, w.L, w.Page = f, l, then
		return settle(w)
	}
}

func detect(then string) *Effect {
	return &Effect{Name: "detect", Doing: "Checking this computer...",
		Run: func(ctx context.Context, o Outside, _ error) Update { return look(ctx, o, then) }}
}

// install runs an install command on the person's terminal, then looks at the computer again.
func install(name, doing, command string) *Effect {
	return &Effect{Name: name, Doing: doing, Shell: command, Run: func(ctx context.Context, o Outside, shellErr error) Update {
		u := look(ctx, o, "look")
		return func(w Wizard) Wizard {
			w = u(w)
			if shellErr != nil {
				w.T.Info = "That did not work. What it printed says why."
			}
			return w
		}
	}}
}

func installClaude() *Effect {
	return &Effect{Name: "install-claude", Doing: "Installing Claude Code ...", Shell: checks.ClaudeInstall,
		Run: func(ctx context.Context, o Outside, _ error) Update {
			u := look(ctx, o, "claude-problem")
			return func(w Wizard) Wizard {
				w = u(w)
				if w.F.Claude.Found {
					w.A.ClaudeNew, w.Page = true, "claude-done"
				}
				return w
			}
		}}
}

// distance is how many letters must change to turn a into b.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	row := make([]int, len(rb)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := prev
			if ra[i-1] != rb[j-1] {
				cost = 1 + min(prev, row[j], row[j-1])
			}
			prev, row[j] = row[j], cost
		}
	}
	return row[len(rb)]
}

// near is the folder among names that typed most likely meant: the same letters in other capitals, or one or two
// letters away. Empty when none is close.
func near(typed string, names []string) string {
	best, bestAt := "", 3
	for _, n := range names {
		if d := distance(strings.ToLower(typed), strings.ToLower(n)); d < bestAt {
			best, bestAt = n, d
		}
	}
	return best
}

func checkFolder(folder string) *Effect {
	return &Effect{Name: "check-folder", Run: func(_ context.Context, o Outside, _ error) Update {
		_, ok := o.System.Dirs(folder)
		exists := o.System.Exists(folder)
		siblings, _ := o.System.Dirs(path.Dir(folder))
		return func(w Wizard) Wizard {
			w.T = Shown{Typed: folder}
			switch {
			case ok:
				w.A.Folder, w.Page = folder, "name"
				return w
			case exists:
				w.T.Err = "iroost cannot open the folder " + folder
			default:
				if n := near(path.Base(folder), siblings); n != "" {
					w.T.Near = path.Join(path.Dir(folder), n)
				}
			}
			w.Page = "folder-problem"
			return w
		}
	}}
}

func makeFolder(folder string) *Effect {
	return &Effect{Name: "make-folder", Run: func(_ context.Context, o Outside, _ error) Update {
		err := o.System.MakeFolder(folder)
		return func(w Wizard) Wizard {
			if err != nil {
				w.T.Err = "iroost could not create " + folder + ": " + err.Error()
				return w
			}
			w.A.Folder, w.Page = folder, "name"
			return w
		}
	}}
}

func checkName(typed string, other bool) *Effect {
	return &Effect{Name: "check-name", Run: func(_ context.Context, o Outside, _ error) Update {
		clean, why, exists := o.Profiles.Name(typed)
		return func(w Wizard) Wizard {
			switch {
			case why != "":
				w.T.Info = nameRule
			case !other && exists:
				w.A.Name, w.Page = clean, "name-taken"
			case !other:
				w.A.Name, w.Page = clean, "local-confirm"
			case clean == w.A.Name, exists && clean != w.A.Other.Name: // its own name, from an earlier try, is not taken
				w.T.Info = `There is already a computer called "` + clean + `". Choose another name.`
			default:
				w.A.Other.Name, w.Page = clean, "other-confirm"
			}
			return w
		}
	}}
}

func checkKey(file string) *Effect {
	return &Effect{Name: "check-key", Run: func(_ context.Context, o Outside, _ error) Update {
		exists := o.System.Exists(file)
		return func(w Wizard) Wizard {
			if !exists {
				w.T.Info = "There is no file called " + file
				return w
			}
			w.A.Other.Key, w.Page = file, "other-folder"
			return w
		}
	}}
}

func missing(t TestResult, except string) bool {
	for _, l := range t.Lines {
		if l.Missing && l.Name != except {
			return true
		}
	}
	return false
}

// saveLocal tests this computer's profile and saves it only when the test is good, or the person said anyway.
func saveLocal(anyway bool) *Effect {
	return &Effect{Name: "save-local", Doing: "Checking and saving ...", Run: func(ctx context.Context, o Outside, _ error) Update {
		return func(w Wizard) Wizard {
			p := profile.Profile{Name: w.A.Name, Type: profile.Local, Repos: w.A.Folder, Root: w.A.Folder, Only: w.A.Folder}
			w.T = Shown{Test: o.Profiles.Test(ctx, p)}
			w.Page = "local-problem"
			// Claude Code missing here is no news: step 3 asked about it.
			except := ""
			if !w.F.Claude.Found {
				except = "claude"
			}
			switch {
			case !w.T.Test.Reached:
				w.T.Err = strings.TrimSpace("iroost could not check this computer. " + w.T.Test.Why)
				return w
			case missing(w.T.Test, except) && !anyway:
				return w
			}
			if err := o.Profiles.Save(p); err != nil {
				w.T.Err = "iroost could not save it: " + err.Error()
				return w
			}
			w.T.Sessions, _ = o.Profiles.Sessions(ctx, p)
			w.A.LocalSaved, w.Page = true, "local-saved"
			return w
		}
	}}
}

// signIn runs the GitHub sign-in on the person's terminal, then asks GitHub who they are.
func signIn(command string) *Effect {
	return &Effect{Name: "github-sign-in", Doing: "Opening your browser to sign in to GitHub ...", Shell: command,
		Run: func(ctx context.Context, o Outside, _ error) Update {
			u := look(ctx, o, "github-problem")
			return func(w Wizard) Wizard {
				w = u(w)
				w.T = Shown{}
				if via := w.F.GitHub.Via; via == "gh" || via == "gh-without-token" {
					w.A.GitHub, w.Page = w.F.GitHub.Login, "github-done"
				}
				return w
			}
		}}
}

var keyOrder = map[string]int{"ssh-ed25519": 3, "ecdsa-sha2-nistp256": 2, "ssh-rsa": 1}

// hostKey asks a computer for its public host key: the line known_hosts keeps, and its fingerprint as ssh shows it.
func hostKey(ctx context.Context, s checks.System, host string) (line, fingerprint string, err error) {
	out, _ := s.Out(ctx, "ssh-keyscan", "-T", "5", "-t", "ed25519,ecdsa,rsa", host)
	best := 0
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) != 3 || strings.HasPrefix(l, "#") || keyOrder[f[1]] <= best {
			continue
		}
		blob, err := base64.StdEncoding.DecodeString(f[2])
		if err != nil {
			continue
		}
		sum := sha256.Sum256(blob)
		best, line, fingerprint = keyOrder[f[1]], strings.Join(f, " "), "SHA256:"+base64.RawStdEncoding.EncodeToString(sum[:])
	}
	if line == "" {
		return "", "", errors.New("no key")
	}
	return line, fingerprint, nil
}

// remember adds a host's key to the person's known_hosts, after their yes.
func remember(s checks.System, line string) error {
	file := s.Getenv("HOME") + "/.ssh/known_hosts"
	text, _ := s.Read(file)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return s.Write(file, text+line+"\n")
}

// testOther connects to the other computer and saves it only when everything iroost needs is there, or the person
// said anyway. trust: they said its fingerprint is right, so its key is remembered first.
func testOther(w Wizard, trust, anyway bool) *Effect {
	a := w.A.Other
	key := w.T.HostKey
	return &Effect{Name: "test-other", Doing: "Trying to reach " + a.Address + " ...", Run: func(ctx context.Context, o Outside, _ error) Update {
		p := profile.Profile{Name: a.Name, Type: profile.SSH, Host: a.Address, Key: a.Key, Repos: a.Folder, Root: a.Folder, Only: a.Folder}
		t, page := Shown{}, "other-unreachable"
		if err := introduce(o.System, key, trust); err != nil {
			t.Err = "iroost could not write " + o.System.Getenv("HOME") + "/.ssh/known_hosts: " + err.Error()
		} else {
			t, page = reach(ctx, o, p, anyway)
		}
		return func(w Wizard) Wizard {
			w.T, w.Page = t, page
			w.A.Other.Saved = w.A.Other.Saved || page == "other-saved"
			return w
		}
	}}
}

// introduce remembers a host's key when the person said it is the right computer.
func introduce(s checks.System, key string, trust bool) error {
	if !trust {
		return nil
	}
	return remember(s, key)
}

// reach tests a profile's computer and saves the profile when the test allows it: what to show, and on which page.
func reach(ctx context.Context, o Outside, p profile.Profile, anyway bool) (Shown, string) {
	t := Shown{Test: o.Profiles.Test(ctx, p)}
	switch {
	case t.Test.UnknownHost:
		var err error
		if t.HostKey, t.Fingerprint, err = hostKey(ctx, o.System, host(p.Host)); err != nil {
			t.Err = "That computer did not say who it is, so setup stopped."
			return t, "other-unreachable"
		}
		return t, "other-hostkey"
	case !t.Test.Reached:
		return t, "other-unreachable"
	case missing(t.Test, "") && !anyway:
		return t, "other-missing"
	}
	if err := o.Profiles.Save(p); err != nil {
		t.Err = "iroost could not save it: " + err.Error()
		return t, "other-unreachable"
	}
	return t, "other-saved"
}

// applyExtras saves the three small things. hook: the person said yes to the change of their startup file.
func applyExtras(hook bool) *Effect {
	return &Effect{Name: "apply-extras", Run: func(ctx context.Context, o Outside, _ error) Update {
		return func(w Wizard) Wizard {
			s, e, now := o.System, *w.A.Extras, w.L.Extras
			var failed []string
			write := func(file, text string) {
				if err := s.Write(file, text); err != nil {
					failed = append(failed, file)
				}
			}
			if e.Sound != now.Sound {
				text, _ := s.Read(o.Config + "/settings.conf")
				write(o.Config+"/settings.conf", withSetting(text, "sound", map[bool]string{true: "1", false: "0"}[e.Sound]))
			}
			if e.Pictures != now.Pictures {
				write(o.Config+"/pokemon", map[bool]string{true: "sprite", false: "off"}[e.Pictures]+"\n")
			}
			if hook {
				text, _ := s.Read(w.L.RC)
				if e.Start {
					write(w.L.RC, withHook(text))
				} else {
					rest, _ := withoutHook(text)
					write(w.L.RC, rest)
				}
			}
			w.L = local(ctx, o, w.F)
			w.T = Shown{}
			if len(failed) > 0 {
				w.T.Info = "iroost could not write " + strings.Join(failed, " or ")
			}
			w.Page = "done"
			if w.F.TailscaleOn {
				w.Page = "phone"
			}
			return w
		}
	}}
}
