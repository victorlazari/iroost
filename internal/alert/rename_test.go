package alert

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestARenamedProfileKeepsWhatThePanelKnewAboutItsSessions(t *testing.T) {
	dir := t.TempDir()
	put := func(path, text string) {
		t.Helper()
		p := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) string { b, _ := os.ReadFile(filepath.Join(dir, path)); return string(b) }
	put("seen/old/web", "1\x1fwork\x1f\n")
	put("unread/old/web", "done\n")
	put("pokemon/old/web", "25\n")
	put("seen/new/stale", "x") // what an earlier profile of the new name left
	put("raw-old", "rows")
	put("down-old", "")
	put("7.target", "old/web")
	put("7.target.on", "old/web")
	put("8.target", "older/web") // another profile whose name starts the same
	put("9.target.detached", "old/api")
	put("9.target", "")

	Store{Dir: dir}.Rename("old", "new")

	for path, want := range map[string]string{"seen/new/web": "1\x1fwork\x1f\n", "unread/new/web": "done\n", "pokemon/new/web": "25\n",
		"raw-new": "rows", "7.target": "new/web", "7.target.on": "new/web", "8.target": "older/web", "9.target.detached": "new/api", "9.target": ""} {
		if got := get(path); got != want {
			t.Errorf("%s holds %q, want %q", path, got, want)
		}
	}
	for _, gone := range []string{"seen/old", "unread/old", "pokemon/old", "seen/new/stale", "raw-old", "down-old", "down-new", "seen.lock"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	Store{Dir: filepath.Join(dir, "nowhere")}.Rename("a", "b") // a computer that never opened a panel: nothing to move
	if _, err := os.Stat(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("a rename made a state folder where there was none")
	}
}

// A refresh holds seen.lock while it writes: a rename and a removal wait for it rather than move files under it.
func TestRenameAndForgetWaitForARefreshThatHoldsTheLock(t *testing.T) {
	for name, change := range map[string]func(Store){
		"rename": func(s Store) { s.Rename("old", "new") }, "forget": func(s Store) { s.Forget("old") }} {
		dir := t.TempDir()
		s := Store{Dir: dir}
		if !s.lock(time.Second) {
			t.Fatal("the test could not take the lock")
		}
		released := make(chan time.Time, 1)
		go func() {
			time.Sleep(300 * time.Millisecond)
			released <- time.Now()
			_ = os.RemoveAll(filepath.Join(dir, "seen.lock"))
		}()
		change(s)
		if done := time.Now(); done.Before(<-released) {
			t.Errorf("%s did not wait for the lock", name)
		}
	}
}
