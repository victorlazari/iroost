package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLayoutDefaultsWhenThereIsNoFile(t *testing.T) {
	l := LoadLayout(filepath.Join(t.TempDir(), "layout.conf"))
	if l.PRGap != 3 || l.PRMax != 10 || l.SessMax != 0 || len(l.Order) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestLayoutLoadKeepsOnlyValuesInRange(t *testing.T) {
	f := filepath.Join(t.TempDir(), "layout.conf")
	os.WriteFile(f, []byte("order=b,a\ngaps=a:2,bad,b:x,c:4\npr_gap=13\npr_max=20\nsess_max=5\n"), 0o600)
	l := LoadLayout(f)
	if !reflect.DeepEqual(l.Order, []string{"b", "a"}) || !reflect.DeepEqual(l.Gaps, map[string]int{"a": 2, "c": 4}) {
		t.Fatalf("%+v", l)
	}
	if l.PRGap != 3 || l.PRMax != 20 || l.SessMax != 5 {
		t.Fatalf("pr_gap over 12 keeps the default, the rest are read: %+v", l)
	}
}

func TestLayoutSaveRoundTrips(t *testing.T) {
	f := filepath.Join(t.TempDir(), "sub", "layout.conf")
	l := Layout{Order: []string{"x", "y"}, Gaps: map[string]int{"y": 2, "x": 0}, PRGap: 1, PRMax: 4, SessMax: 3}
	if err := l.Save(f); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != "order=x,y\ngaps=x:0,y:2\npr_gap=1\npr_max=4\nsess_max=3\n" {
		t.Fatalf("file: %q", b)
	}
	if got := LoadLayout(f); !reflect.DeepEqual(got, l) {
		t.Fatalf("got %+v", got)
	}
}

func TestGapDefaultsToNoneForTheFirstProfileAndOneAfter(t *testing.T) {
	l := Layout{Gaps: map[string]int{"wide": 12, "set": 3}}
	for _, c := range []struct {
		name string
		idx  int
		want int
	}{{"first", 1, 0}, {"later", 2, 1}, {"set", 1, 3}, {"wide", 2, 8}} {
		if got := l.Gap(c.name, c.idx); got != c.want {
			t.Errorf("Gap(%s,%d)=%d want %d", c.name, c.idx, got, c.want)
		}
	}
}

func TestMoveProfileSwapsWithItsNeighbour(t *testing.T) {
	names := []string{"a", "b", "c"}
	l := Layout{}
	if !l.MoveProfile(names, "b", -1) || !reflect.DeepEqual(l.Order, []string{"b", "a", "c"}) {
		t.Fatalf("up: %v", l.Order)
	}
	if !l.MoveProfile(l.Order, "b", +1) || !reflect.DeepEqual(l.Order, []string{"a", "b", "c"}) {
		t.Fatalf("down: %v", l.Order)
	}
	if l.MoveProfile(l.Order, "a", -1) || l.MoveProfile(l.Order, "c", +1) || l.MoveProfile(l.Order, "zz", 1) {
		t.Fatal("the first cannot go up, the last cannot go down, an unknown one does not move")
	}
}

func TestProfileGapStepsStayBetween0And8(t *testing.T) {
	l := Layout{}
	names := []string{"a", "b"}
	l.StepProfileGap(names, "b", +1)
	if l.Gaps["b"] != 2 {
		t.Fatalf("b defaults to 1, one more is 2: %v", l.Gaps)
	}
	l.StepProfileGap(names, "a", -1)
	if l.Gaps["a"] != 0 {
		t.Fatalf("a stays at 0: %v", l.Gaps)
	}
	l.Gaps["a"] = 8
	l.StepProfileGap(names, "a", +1)
	if l.Gaps["a"] != 8 {
		t.Fatalf("8 is the most: %v", l.Gaps)
	}
}

func TestMovingThePullRequestsTradesGapForRows(t *testing.T) {
	l := Layout{PRGap: 3, PRMax: 10}
	l.MovePRs(-1)
	if l.PRGap != 2 || l.PRMax != 11 {
		t.Fatalf("up: %+v", l)
	}
	l.MovePRs(+1)
	l.MovePRs(+1)
	if l.PRGap != 4 || l.PRMax != 9 {
		t.Fatalf("down: %+v", l)
	}
	l = Layout{PRGap: 0, PRMax: 20}
	l.MovePRs(-1)
	if l.PRGap != 0 || l.PRMax != 20 {
		t.Fatalf("up at the limits: %+v", l)
	}
	l = Layout{PRGap: 10, PRMax: 1}
	l.MovePRs(+1)
	if l.PRGap != 10 || l.PRMax != 1 {
		t.Fatalf("down at the limits: %+v", l)
	}
}

func TestPRRowsStepBetween0And20(t *testing.T) {
	l := Layout{PRMax: 19}
	l.StepPRMax(+1)
	l.StepPRMax(+1)
	if l.PRMax != 20 {
		t.Fatalf("%d", l.PRMax)
	}
	l.PRMax = 1
	l.StepPRMax(-1)
	l.StepPRMax(-1)
	if l.PRMax != 0 {
		t.Fatalf("%d", l.PRMax)
	}
}

func TestGapsInTheFileThatAreNotNameColonNumberAreSkipped(t *testing.T) {
	got := parseGaps("a:2,b,:3,c:x,d:,e:-1,f:0")
	if len(got) != 2 || got["a"] != 2 || got["f"] != 0 {
		t.Fatalf("gaps = %v, want only a:2 and f:0", got)
	}
	if _, set := got["f"]; !set {
		t.Fatal("f:0 is a choice (no blank line), not a missing value")
	}
}

func TestMovingThePullRequestsUpTakesTheLastBlankLineAndNoMoveChangesNothing(t *testing.T) {
	l := Layout{PRGap: 1, PRMax: 5}
	l.MovePRs(-1)
	if l.PRGap != 0 || l.PRMax != 6 {
		t.Fatalf("up from one blank line: %+v", l)
	}
	l.MovePRs(0)
	if l.PRGap != 0 || l.PRMax != 6 {
		t.Fatalf("no move: %+v", l)
	}
	l.MovePRs(+1)
	if l.PRGap != 1 || l.PRMax != 5 {
		t.Fatalf("down: %+v", l)
	}
}
