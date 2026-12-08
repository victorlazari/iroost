package mascots

import "testing"

func TestWhatBecameOfAVanishedPullRequestDecidesWhatHappens(t *testing.T) {
	sessions := []Ref{{"fx", "api", "api", "feat"}, {"fx", "web", "web", "feat"}}
	for _, c := range []struct {
		answer string
		want   []Kind
	}{{"MERGED", []Kind{Merged}}, {"CLOSED", nil}, {"OPEN", nil}, {"", nil}} {
		s := Store{StateDir: t.TempDir()}
		s.WatchPRs([]PR{{URL: "u", Repo: "api", Branch: "feat", Checks: "SUCCESS"}}, sessions, nil)
		var got []Kind
		for _, e := range s.WatchPRs(nil, sessions, func(string) string { return c.answer }) {
			got = append(got, e.Kind)
			if e.Key() != "fx/api" {
				t.Fatalf("only the session on that folder and branch: %+v", e)
			}
		}
		if len(got) != len(c.want) {
			t.Fatalf("%q: %v, want %v", c.answer, got, c.want)
		}
		seen, _ := s.loadWatch()
		if _, still := seen["u"]; still != (c.answer == "OPEN" || c.answer == "") {
			t.Fatalf("%q: an answer that is no answer is asked again, the others are done with: %v", c.answer, seen)
		}
	}
}
