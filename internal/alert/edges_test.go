package alert

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
)

// The tests here pin the edges mutation testing found unguarded.

func heldLock(t *testing.T, dir, pid string) string {
	t.Helper()
	lock := filepath.Join(dir, "seen.lock")
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	if pid != "" {
		if err := os.WriteFile(filepath.Join(lock, "pid"), []byte(pid+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return lock
}

func TestWithoutALockWaitItWaitsTwoSecondsForAnotherRefresh(t *testing.T) {
	t.Parallel()
	p := newPanel(t.TempDir())
	heldLock(t, p.tr.Store.Dir, "1") // pid 1 is always alive
	p.tr.Now = func() time.Time { return t0 }
	start := time.Now()
	_, ok := p.tr.Track(rows(collect.Online, sess("api", collect.Work, "")), "", t0, true)
	if d := time.Since(start); ok || d < 1900*time.Millisecond || d > 6*time.Second {
		t.Fatalf("ok %v after %v, want no tracking after about 2 s", ok, d)
	}
}

func TestTwoRefreshesStartedAtTheSameInstantBothCount(t *testing.T) {
	p := newPanel(t.TempDir())
	p.tr.Now = func() time.Time { return t0 }
	p.tr.Track(rows(collect.Online, sess("api", collect.Work, "")), "", t0, true)
	alerts, _ := p.tr.Track(rows(collect.Online, sess("api", collect.Idle, "")), "", t0, true)
	if len(alerts) != 1 || alerts[0].Kind != Done {
		t.Fatalf("only a later refresh's record is left alone: %+v", alerts)
	}
}

func TestARecordAMinuteOldIsNoLongerAnotherPanels(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	s.writeSeen("fx", "api", 1, sess("api", collect.Work, ""), t0)
	if !s.seen("fx", "api", t0.Add(59*time.Second)).fresh {
		t.Fatal("59 s old: another panel keeps it")
	}
	if s.seen("fx", "api", t0.Add(60*time.Second)).fresh {
		t.Fatal("60 s old: nobody keeps it")
	}
}

func TestARecordIsStampedWithTheTrackersClock(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	s.writeSeen("fx", "api", 1, sess("api", collect.Work, ""), t0)
	st, err := os.Stat(s.path("seen", "fx", "api"))
	if err != nil || !st.ModTime().Equal(t0) {
		t.Fatalf("mtime %v, err %v, want %v", st.ModTime(), err, t0)
	}
}

func TestBreakingADeadLockLeavesNothingBehind(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	heldLock(t, s.Dir, "999999999")
	if !s.lock(time.Second) {
		t.Fatal("a dead refresh's lock is broken")
	}
	left, _ := filepath.Glob(filepath.Join(s.Dir, "seen.lock.*"))
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Dir, "seen.lock", "pid")); strings.TrimSpace(string(b)) != strconv.Itoa(os.Getpid()) {
		t.Fatalf("the lock is ours now: pid file %q", b)
	}
	s.unlock()
	if _, err := os.Stat(filepath.Join(s.Dir, "seen.lock")); err == nil {
		t.Fatal("unlock removes our lock")
	}
}

func TestUnlockLeavesALockThatIsNotOurs(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, pid := range []string{"1", ""} {
		lock := heldLock(t, s.Dir, pid)
		s.unlock()
		if _, err := os.Stat(lock); err != nil {
			t.Fatalf("pid %q: someone else's lock was removed", pid)
		}
		os.RemoveAll(lock)
	}
}

func TestWhenALockCountsAsAbandoned(t *testing.T) {
	dir := t.TempDir()
	age := func(lock string, d time.Duration) {
		at := time.Now().Add(-d)
		if err := os.Chtimes(lock, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if abandoned(filepath.Join(dir, "none")) {
		t.Fatal("no lock: nothing to break")
	}
	lock := heldLock(t, dir, "")
	if abandoned(lock) {
		t.Fatal("no pid yet and new: its owner is about to write it")
	}
	age(lock, 3*time.Second)
	if !abandoned(lock) {
		t.Fatal("no pid after 3 s: its owner died between the two")
	}
	os.RemoveAll(lock)

	lock = heldLock(t, dir, strconv.Itoa(os.Getpid()))
	if abandoned(lock) {
		t.Fatal("its process runs and it is new")
	}
	age(lock, 11*time.Second)
	if !abandoned(lock) {
		t.Fatal("older than 10 s: no refresh takes that long")
	}
	os.RemoveAll(lock)

	if lock = heldLock(t, dir, "999999999"); !abandoned(lock) {
		t.Fatal("its process is gone")
	}
	os.RemoveAll(lock)
	if lock = heldLock(t, dir, "not a pid"); abandoned(lock) {
		t.Fatal("a pid file that is no number says nothing: wait for its age")
	}
}

func TestForgetRemovesWhatWasKeptAboutAProfileOnly(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"seen/fx/api", "unread/fx/api", "pokemon/fx/api", "seen/other/api"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte("1"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Store{Dir: dir}.Forget("fx")
	for p, want := range map[string]bool{"seen/fx": false, "unread/fx": false, "pokemon/fx": false, "seen/other/api": true} {
		if _, err := os.Stat(filepath.Join(dir, p)); (err == nil) != want {
			t.Fatalf("%s: there %v, want %v", p, err == nil, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "seen.lock")); err == nil {
		t.Fatal("the lock was left behind")
	}
}
