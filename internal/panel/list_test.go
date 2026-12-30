package panel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/alert"
)

// `iroost list` and `iroost prs` print what the panel would draw, asked once.
func TestListAsksEveryMachineOnceAndKeepsADownMachinesLastRows(t *testing.T) {
	w := newWorld(t)
	rich(w)
	w.names = []string{"fx", "srv"}
	w.seeds["srv"], w.fail["srv"] = session("old", "idle"), true
	w.layout.SessMax, w.layout.PRMax = 1, 1 // the panel's caps: a listing shows everything
	themed("sprite")(w)
	unread := filepath.Join(w.tracker.Store.Dir, "unread", "fx")
	if err := os.MkdirAll(unread, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unread, "web"), []byte(alert.Done+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := List(context.Background(), w, ListOptions{Width: 56, PRs: true}).Plain()
	for _, want := range []string{"5 sessions · 2▶ 0⧗ 3· · 1✱", "fx local · online · 4", "srv ssh · not answering · 1", "old", "#025 pikachu",
		"pull requests me · gh · 3 ", "#2 - words"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "more session") || strings.Contains(text, "PIKAPIKAPI") {
		t.Errorf("no scroll rows and no sprites in a listing:\n%s", text)
	}
	if strings.Join(w.scans, ",") != "fx,srv" && strings.Join(w.scans, ",") != "srv,fx" {
		t.Fatalf("scans %v", w.scans)
	}
	if strings.Join(w.kept, ",") != "fx,srv" || w.keptFailed[0] || !w.keptFailed[1] {
		t.Fatalf("srv did not answer, fx did: kept %v, failed %v", w.kept, w.keptFailed)
	}
	if len(w.kept) != 2 || len(w.petAsks) != 1 || w.petAsks[0] {
		t.Fatalf("the answers are kept for the panels; nothing is cut for a listing: kept %v, pets %v", w.kept, w.petAsks)
	}
	if len(w.prAsks) != 1 || w.prAsks[0] {
		t.Fatalf("GitHub is asked only when the list is due: %v", w.prAsks)
	}
}

func TestListWithoutPullRequestsOrProfiles(t *testing.T) {
	w := newWorld(t)
	rich(w)
	if text := List(context.Background(), w, ListOptions{Width: 56}).Plain(); strings.Contains(text, "pull requests") || len(w.prAsks) != 0 {
		t.Fatalf("IROOST_PRS=0:\n%s", text)
	}
	List(context.Background(), w, ListOptions{Width: 56, PRs: true, Fresh: true})
	if len(w.prAsks) != 1 || !w.prAsks[0] {
		t.Fatalf("`iroost prs` asks GitHub now: %v", w.prAsks)
	}
	w.names = nil
	if text := List(context.Background(), w, ListOptions{Width: 56}).Plain(); !strings.Contains(text, "run: iroost profile add") {
		t.Fatal(text)
	}
}
