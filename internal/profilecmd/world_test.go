package profilecmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
)

// world is a home on a computer that has tmux and Claude Code and nothing else iroost looks for. ssh is a stand-in
// that runs the command here, as if the other machine were this one; with HOME/unknown-host it answers as ssh does
// for a host key it has never seen, and with HOME/down as it does for a machine that does not answer.
type world struct {
	t         *testing.T
	e         *cli.Env
	home      string
	out, errs *bytes.Buffer
	c         cmd
}

func newWorld(t *testing.T, answers string) *world {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	bin := filepath.Join(home, "bin")
	must(t, os.MkdirAll(bin, 0o755))
	must(t, os.MkdirAll(filepath.Join(home, "repos", "web"), 0o755))
	for name, body := range map[string]string{"tmux": "exit 0\n", "claude": "exit 0\n", "ssh": `{ printf '%s ' "$@" | tr '\n' ' '; echo; } >>"` + home + `/ssh.log"
[ -e "` + home + `/unknown-host" ] && { echo "Host key verification failed." >&2; exit 255; }
[ -e "` + home + `/down" ] && { echo "ssh: connect to host h port 22: Operation timed out" >&2; exit 255; }
for last; do :; done
eval "$last"
`} {
		must(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755))
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	// This computer's Homebrew would find agents the test says are not installed.
	old := machine.ExtraDirs
	machine.ExtraDirs = nil
	t.Cleanup(func() { machine.ExtraDirs = old })
	t.Setenv("HOME", home)
	w := &world{t: t, home: home, out: &bytes.Buffer{}, errs: &bytes.Buffer{}}
	paths := profile.Paths{Config: filepath.Join(home, "cfg"), Profiles: filepath.Join(home, "cfg", "profiles"), State: filepath.Join(home, "state")}
	w.e = &cli.Env{Getenv: func(k string) string { return map[string]string{"HOME": home}[k] }, Stdin: strings.NewReader(answers),
		Stdout: w.out, Stderr: w.errs, Paths: paths, Home: home, Dir: home, Self: "/x/iroost"}
	w.c = cmd{e: w.e, today: func() string { return "2026-12-06" }, hostname: func() string { return "Anas-MacBook.local" }}
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// run is `iroost profile ARGS`: the exit code; what it said is in w.out and w.errs, emptied first.
func (w *world) run(args ...string) int {
	w.out.Reset()
	w.errs.Reset()
	return w.c.profile(args)
}

func (w *world) file(name string) string {
	b, _ := os.ReadFile(filepath.Join(w.e.Paths.Profiles, name+".conf"))
	return string(b)
}

func (w *world) put(path string) {
	w.t.Helper()
	must(w.t, os.WriteFile(filepath.Join(w.home, path), nil, 0o644))
}

func (w *world) saved() []string {
	files, _ := filepath.Glob(filepath.Join(w.e.Paths.Profiles, "*"))
	for i, f := range files {
		files[i] = filepath.Base(f)
	}
	return files
}
