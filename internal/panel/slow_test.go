package panel

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// slow is a panel over fx (this computer) and srv, after a first refresh that every machine answered.
func slow(t *testing.T) (*harness, *fakeWorld) {
	w := newWorld(t)
	w.names = []string{"fx", "srv"}
	w.raw["fx"] = session("api", "idle") + session("web", "work")
	w.raw["srv"] = session("far", "work")
	h := start(t, w, nil)
	h.settle()
	h.timers = nil // the 15 s clock and the first refresh's timers
	return h, w
}

func asked(w *fakeWorld, from int) []string {
	got := slices.Clone(w.scans[from:])
	slices.Sort(got)
	return got
}

func alerted(w *fakeWorld) (names []string) {
	for _, a := range w.notified {
		names = append(names, a.Session)
	}
	return names
}

func TestASlowMachineHoldsUpOnlyItsOwnRows(t *testing.T) {
	h, w := slow(t)
	h.hold = map[string]bool{"srv": true}
	w.raw["fx"] = session("api", "idle") + session("web", "idle") + session("new", "work")
	w.raw["srv"] = session("far", "idle")
	w.now = w.now.Add(15 * time.Second)
	before := len(w.scans)
	h.key("r")
	if !strings.Contains(h.screen(), "new") {
		t.Fatalf("the others' rows are on screen at once:\n%s", h.screen())
	}
	if len(w.notified) != 0 || !reflect.DeepEqual(h.delays(lateMsg{}), []time.Duration{2 * time.Second}) {
		t.Fatalf("the round waits 2 s: %v, %v", alerted(w), h.delays(lateMsg{}))
	}
	h.key("r") // a person asks again while the round runs: queued
	if got := asked(w, before); !reflect.DeepEqual(got, []string{"fx", "srv"}) {
		t.Fatalf("asked %v", got)
	}
	before = len(w.scans)
	h.fire(lateMsg{})
	if !reflect.DeepEqual(alerted(w), []string{"web"}) {
		t.Fatalf("alerts %v", alerted(w))
	}
	if got := asked(w, before); !reflect.DeepEqual(got, []string{"fx"}) {
		t.Fatalf("the queued refresh starts, and the held machine is not asked a second time: %v", got)
	}
	h.settle()
	if h.m.(Model).refresh.running || strings.Contains(h.screen(), "refreshing") {
		t.Fatalf("the rounds are over:\n%s", h.screen())
	}
}

func TestALateAnswerShowsItsRowsAndAlertsForItsChanges(t *testing.T) {
	h, w := slow(t)
	h.hold = map[string]bool{"srv": true}
	w.raw["srv"] = session("far", "idle")
	w.now = w.now.Add(15 * time.Second)
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	if len(w.notified) != 0 {
		t.Fatalf("its rows are older than the round: %v", alerted(w))
	}
	before := len(w.scans)
	h.release("srv")
	if !reflect.DeepEqual(alerted(w), []string{"far"}) || len(asked(w, before)) != 0 {
		t.Fatalf("alerts %v, asked again %v", alerted(w), asked(w, before))
	}
}

func TestAPersonsRefreshWhileAMachineIsHeldAsksItOnceMore(t *testing.T) {
	h, w := slow(t)
	h.hold = map[string]bool{"srv": true}
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	before := len(w.scans)
	h.key("r")
	h.fire(lateMsg{})
	h.key("r")
	h.fire(lateMsg{})
	if got := asked(w, before); slices.Contains(got, "srv") {
		t.Fatalf("asked while unanswered: %v", got)
	}
	before = len(w.scans)
	h.hold = nil
	h.release("srv")
	if got := asked(w, before); !reflect.DeepEqual(got, []string{"srv"}) {
		t.Fatalf("once more: %v", got)
	}
}

func TestAMachineKnownDownIsNotWaitedFor(t *testing.T) {
	h, w := slow(t)
	w.fail["srv"] = true
	h.key("r")
	h.settle()
	h.timers = nil
	h.hold = map[string]bool{"srv": true}
	h.key("r")
	if len(h.delays(lateMsg{})) != 1 {
		t.Fatalf("the round still has fx: %v", h.delays(lateMsg{}))
	}
	// The round ended with fx's answer, without the timer.
	if h.m.(Model).refresh.running {
		t.Fatal("the round waits for a machine known down")
	}
}

// With nothing but machines known down, a round ends at once and arms no timer.
func TestARoundOfDownMachinesEndsWithNoTimer(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"srv"}
	w.fail["srv"] = true
	h := start(t, w, nil)
	h.settle()
	h.timers, h.hold = nil, map[string]bool{"srv": true}
	h.key("r")
	if h.m.(Model).refresh.running || len(h.delays(lateMsg{})) != 0 {
		t.Fatalf("running %v, timers %v", h.m.(Model).refresh.running, h.delays(lateMsg{}))
	}
}

func TestTwoMachinesThatFailInTheSameRoundAreOneRound(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"srv", "srv2"}
	w.fail["srv"], w.fail["srv2"] = true, true
	h := start(t, w, nil)
	h.settle()
	if got := asked(w, 0); !reflect.DeepEqual(got, []string{"srv", "srv2"}) {
		t.Fatalf("asked %v", got)
	}
	if h.m.(Model).refresh.running || h.m.(Model).refresh.inflight != 0 {
		t.Fatal("the round did not end")
	}
	for _, want := range []string{"srv ssh · not answering · 0", "srv2 ssh · not answering · 0"} {
		if !strings.Contains(h.screen(), want) {
			t.Errorf("a machine that never answered is listed, %q:\n%s", want, h.screen())
		}
	}
}

// The first comparison only records: a machine too slow for it must not then alert for all that happened while the
// panel was closed.
func TestAMachinesFirstAnswerThatComesLateOnlyRecords(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "srv"}
	w.raw["fx"] = session("api", "idle")
	w.raw["srv"] = session("far", "work")
	h := start(t, w, nil) // an earlier panel records far working
	h.settle()

	w.now = w.now.Add(time.Hour)
	w.raw["srv"] = session("far", "idle")
	w.notified = nil
	h = startHeld(t, w, "srv")
	h.fire(lateMsg{})
	h.release("srv")
	h.hold = nil
	if len(w.notified) != 0 {
		t.Fatalf("alerted %v", alerted(w))
	}
	// From then on it alerts as any other.
	w.raw["srv"] = session("far", "work")
	w.now = w.now.Add(15 * time.Second)
	h.key("r")
	w.raw["srv"] = session("far", "idle")
	w.now = w.now.Add(15 * time.Second)
	h.settle()
	h.key("r")
	if !reflect.DeepEqual(alerted(w), []string{"far"}) {
		t.Fatalf("alerts %v", alerted(w))
	}
}

// comparedAt is the time each comparison since from gave the machine's rows.
func comparedAt(w *fakeWorld, from int, machine string) (at []time.Time) {
	for _, c := range w.comparisons[from:] {
		if slices.Contains(strings.Fields(c.machines), machine) {
			at = append(at, c.snap)
		}
	}
	return at
}

func TestAMachineStillBeingAskedIsLeftOutOfTheComparison(t *testing.T) {
	h, w := slow(t)
	h.hold = map[string]bool{"srv": true}
	from := len(w.comparisons)
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	if len(comparedAt(w, from, "fx")) != 1 || len(comparedAt(w, from, "srv")) != 0 {
		t.Fatalf("%+v", w.comparisons[from:])
	}
}

// The other machines' rows are newer than a late answer, and another panel may have recorded the session in between.
func TestALateAnswerIsRecordedWithTheTimeItWasAsked(t *testing.T) {
	h, w := slow(t)
	h.hold = map[string]bool{"srv": true}
	asked := w.now
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	w.now = w.now.Add(7 * time.Second)
	from := len(w.comparisons)
	h.release("srv")
	if got := comparedAt(w, from, "srv"); len(got) != 1 || !got[0].Equal(asked) {
		t.Fatalf("by itself: %v, asked at %v", got, asked)
	}

	// Landing while a newer round runs, it joins that round's comparison with its own time.
	h.hold = map[string]bool{"srv": true}
	asked = w.now
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	w.now = w.now.Add(15 * time.Second)
	newer := w.now
	h.hold["fx"] = true
	h.send(refreshMsg{quiet})
	from = len(w.comparisons)
	h.release("srv")
	h.release("fx")
	srv, fx := comparedAt(w, from, "srv"), comparedAt(w, from, "fx")
	if len(srv) != 1 || !srv[0].Equal(asked) || len(fx) != 1 || !fx[0].Equal(newer) {
		t.Fatalf("srv %v want %v, fx %v want %v", srv, asked, fx, newer)
	}
}

func TestAnEarlierRoundsPatienceDoesNotEndTheRunningOne(t *testing.T) {
	h, _ := slow(t)
	h.send(refreshMsg{quiet}) // every machine answers: over before its patience
	earlier := h.m.(Model).refresh.round
	h.hold = map[string]bool{"srv": true}
	h.send(refreshMsg{quiet})
	h.send(lateMsg{earlier})
	if !h.m.(Model).refresh.running || h.m.(Model).refresh.inflight != 1 {
		t.Fatal("the running round was ended by another's timer")
	}
}

func TestAnEarlierRoundsAnswerDoesNotCountForTheRunningOne(t *testing.T) {
	h, _ := slow(t)
	h.hold = map[string]bool{"srv": true}
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	h.hold["fx"] = true
	h.send(refreshMsg{quiet}) // fx is all it waits for
	h.release("srv")
	if !h.m.(Model).refresh.running || h.m.(Model).refresh.inflight != 1 {
		t.Fatal("the running round was ended by another's answer")
	}
	h.release("fx")
	if h.m.(Model).refresh.running {
		t.Fatal("its own answer ends it")
	}
}

// Only a first answer records without alerting. A machine that fails instead has had its first word: when it is
// back, what changed alerts, as for any machine that was down.
func TestAMachineDownWhenThePanelOpensAlertsForItsFirstChange(t *testing.T) {
	for name, seeded := range map[string]bool{"never listed": false, "seeded as down": true} {
		w := newWorld(t)
		w.names = []string{"fx", "srv"}
		w.raw["fx"] = session("api", "idle")
		w.raw["srv"] = session("far", "work")
		h := start(t, w, nil) // an earlier panel records far working
		h.settle()

		w.now = w.now.Add(time.Hour)
		if seeded {
			w.seeds["srv"], w.down["srv"] = session("far", "work"), true
		}
		w.fail["srv"], w.notified = true, nil
		h = startHeld(t, w, "srv")
		h.fire(lateMsg{})
		h.release("srv")
		h.hold = nil
		h.settle()

		w.fail["srv"] = false
		w.raw["srv"] = session("far", "idle")
		w.now = w.now.Add(time.Minute)
		h.key("r")
		if !reflect.DeepEqual(alerted(w), []string{"far"}) {
			t.Errorf("%s: alerts %v", name, alerted(w))
		}
	}
}

// The clock asks a down machine again from when it was last asked, not from when that ask gave up.
func TestADownMachineIsDueFromWhenItWasAsked(t *testing.T) {
	h, w := slow(t)
	w.fail["srv"] = true
	h.hold = map[string]bool{"srv": true}
	h.send(refreshMsg{quiet})
	h.fire(lateMsg{})
	w.now = w.now.Add(8 * time.Second)
	h.release("srv")
	h.hold = nil
	w.now = w.now.Add(7 * time.Second)
	before := len(w.scans)
	h.send(refreshMsg{quiet})
	if got := asked(w, before); !slices.Contains(got, "srv") {
		t.Fatalf("15 s after it was asked: %v", got)
	}
}
