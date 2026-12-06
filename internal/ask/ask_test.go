package ask

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestALineIsReadAfterItsPromptAndAPipeGetsTheNewlineATerminalWouldEcho(t *testing.T) {
	var out bytes.Buffer
	l := New(strings.NewReader("  one \r\n\nlast"), &out)
	for _, want := range []string{"one", "", "last"} {
		if got, ok := l.Read("Answer: "); !ok || got != want {
			t.Errorf("read %q %v, want %q", got, ok, want)
		}
	}
	if got, ok := l.Read("Answer: "); ok || got != "" {
		t.Errorf("after the end: %q %v", got, ok)
	}
	if out.String() != "Answer: \nAnswer: \nAnswer: \nAnswer: \n" {
		t.Errorf("printed %q", out.String())
	}
}

func TestOnlyATerminalIsATerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if IsTerminal(f) || IsTerminal(strings.NewReader("")) || IsTerminal(nil) {
		t.Error("a file, a reader and nothing are not terminals")
	}
}
