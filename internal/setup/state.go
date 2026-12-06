package setup

import (
	"encoding/json"

	"github.com/victorlazari/iroost/internal/checks"
)

// State is what setup.state keeps between two runs: the page to pick up at and the answers given so far. What the
// computer said is never kept: it is asked again.
type State struct {
	Page    string
	Answers Answers
}

// LoadState reads setup.state. A file that is missing or not setup's own is no state: setup starts at the welcome.
func LoadState(s checks.System, file string) State {
	var st State
	text, _ := s.Read(file)
	if json.Unmarshal([]byte(text), &st) != nil {
		return State{}
	}
	return st
}

// saver writes the state to file after every step.
func saver(s checks.System, file string) func(page string, a Answers) {
	return func(page string, a Answers) {
		text, _ := json.MarshalIndent(State{Page: page, Answers: a}, "", "  ")
		_ = s.Write(file, string(text)+"\n")
	}
}
