package setup

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

type screenBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *screenBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *screenBuffer) has(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Contains(s.b.String(), text)
}

// The model inside a real Bubble Tea program: Enter looks at the computer, the table is drawn, q ends it.
func TestTheFullScreenSetupRunsAsAProgram(t *testing.T) {
	r := newRig(t, ana())
	var out screenBuffer
	p := tea.NewProgram(newModel(context.Background(), r.o, r.s, true), tea.WithInput(nil), tea.WithOutput(&out),
		tea.WithWindowSize(80, 40))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	wait := func(text string) {
		t.Helper()
		for i := 0; !out.has(text); i++ {
			if i > 500 {
				p.Kill()
				t.Fatalf("the program never drew %q", text)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait("Nothing is installed or changed until you say yes.")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("Everything iroost needs is here.")
	p.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		p.Kill()
		t.Fatal("q did not end the program")
	}
	if !r.s.Quit || r.s.W.Page != "look" {
		t.Fatalf("quit %v on page %q", r.s.Quit, r.s.W.Page)
	}
}
