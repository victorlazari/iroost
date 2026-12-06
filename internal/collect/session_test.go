package collect

import (
	"reflect"
	"strings"
	"testing"
)

func rec(f ...string) string { return strings.Join(f, "\x1f") }

func TestParseReadsOneRecordPerSession(t *testing.T) {
	out := rec("api", "wait", "1", "75", "https://claude.ai/code/session_x", "opus", "/r/api", "Fix login", "main", "3", "Do you want to?", "detail") + "\n" +
		"\n" + rec("sh", "idle", "0", "x", "", "shell", "/r", "", "", "", "", "") + "\n"
	got := ParseSessions(out)
	want := []Session{
		{Name: "api", State: Wait, Attached: 1, IdleSecs: 75, URL: "https://claude.ai/code/session_x", Model: "opus", Dir: "/r/api",
			Title: "Fix login", Branch: "main", Changed: "3", WaitFor: "Do you want to?", Detail: "detail"},
		{Name: "sh", State: Idle, Model: "shell", Dir: "/r"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseTakesAnUnknownStateAsIdleAndAShortRecordAsItIs(t *testing.T) {
	got := ParseSessions(rec("a", "odd") + "\n" + rec("b", "work", "2"))
	if len(got) != 2 || got[0].State != Idle || got[1].State != Work || got[1].Attached != 2 {
		t.Fatalf("%+v", got)
	}
	if len(ParseSessions("")) != 0 {
		t.Fatal("no output, no sessions")
	}
}

func TestExitedTellsAnAgentThatLeftFromAQuestion(t *testing.T) {
	if !(Session{State: Wait, WaitFor: "Claude exited · Enter resumes"}).Exited() {
		t.Fatal("an exit")
	}
	if (Session{State: Wait, WaitFor: "Do you want to?"}).Exited() || (Session{State: Idle, WaitFor: "x exited · Enter resumes"}).Exited() {
		t.Fatal("not an exit")
	}
}

func TestRepoIsTheFoldersName(t *testing.T) {
	if (Session{Dir: "/r/api"}).Repo() != "api" || (Session{}).Repo() != "" {
		t.Fatal("repo")
	}
}
