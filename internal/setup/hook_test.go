package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheBlockIsAddedOnceAtTheEndAndTakenOutExactly(t *testing.T) {
	mine := "export EDITOR=vi\nalias ll='ls -l'"
	with := withHook(mine)
	if with != mine+"\n"+hookBlock {
		t.Fatalf("with the block:\n%s", with)
	}
	if again := withHook(with); again != with {
		t.Errorf("adding it twice changed the file:\n%s", again)
	}
	rest, n := withoutHook(with + "after=1\n")
	if rest != mine+"\nafter=1\n" || n != strings.Count(hookBlock, "\n") || n != hookLines(with) {
		t.Errorf("removed %d lines (the block has %d), left:\n%s", n, strings.Count(hookBlock, "\n"), rest)
	}
	if rest, n := withoutHook(mine); rest != mine || n != 0 {
		t.Errorf("a file without the block changed: %d %q", n, rest)
	}
	if withHook("") != hookBlock {
		t.Error("an empty file gets the block alone")
	}
}

func TestTheBlocksOfOlderInstallsAreRemovedToo(t *testing.T) {
	text := "a=1\n# >>> lzr1-panel >>>\nold\n# <<< lzr1-panel <<<\nb=2\r\n# >>> iroost >>>\r\nmid\r\n# <<< iroost <<<\r\nc=3\n"
	rest, n := withoutHook(text)
	if rest != "a=1\nb=2\r\nc=3\n" || n != 6 {
		t.Errorf("removed %d, left %q", n, rest)
	}
	// A block that was never closed: everything after its opening line is its own.
	rest, n = withoutHook("a=1\n# >>> iroost >>>\nx\ny")
	if rest != "a=1\n" || n != 3 {
		t.Errorf("unclosed: removed %d, left %q", n, rest)
	}
	// Another tool's marker is not ours, and one block's end does not close the other's.
	rest, n = withoutHook("# >>> conda >>>\nx\n# <<< conda <<<\n# >>> iroost >>>\n# <<< lzr1-panel <<<\n# <<< iroost <<<\nz\n")
	if rest != "# >>> conda >>>\nx\n# <<< conda <<<\nz\n" || n != 3 {
		t.Errorf("mixed: removed %d, left %q", n, rest)
	}
}

func TestTheBlockHoldsWhatTheOldHookDid(t *testing.T) {
	if !strings.HasPrefix(hookBlock, hookBegin+"\n") || !strings.HasSuffix(hookBlock, "\n"+hookEnd+"\n") {
		t.Fatal("the block starts and ends with its markers")
	}
	for _, want := range []string{"iroost setup --undo", "iroost open", "IROOST_PANEL", `"$HOME/.local/bin:$PATH"`, "cl-opus", "$SSH_CONNECTION"} {
		if !strings.Contains(hookBlock, want) {
			t.Errorf("the block lacks %q", want)
		}
	}
}

func TestTheBlockIsReadByZshAndBash(t *testing.T) {
	file := filepath.Join(t.TempDir(), "rc")
	if err := os.WriteFile(file, []byte(hookBlock), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"zsh", "bash"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("no %s here", shell)
			continue
		}
		if out, err := exec.Command(path, "-n", file).CombinedOutput(); err != nil {
			t.Errorf("%s -n: %v\n%s", shell, err, out)
		}
	}
}

func TestTheStartupFileIsTheShellsOwn(t *testing.T) {
	for shell, want := range map[string]string{"/bin/zsh": "/h/.zshrc", "/usr/local/bin/bash": "/h/.bashrc", "zsh": "/h/.zshrc",
		"/usr/bin/fish": "", "": ""} {
		if got := startupFile(shell, "/h"); got != want {
			t.Errorf("%q: %q, want %q", shell, got, want)
		}
	}
}

func TestSettingsAreKeyValueLines(t *testing.T) {
	if v, ok := setting("a=1\nsound=0\nb=x=y\n", "sound"); !ok || v != "0" {
		t.Errorf("sound = %q %v", v, ok)
	}
	if v, ok := setting("a=1\nb=x=y", "b"); !ok || v != "x=y" {
		t.Errorf("b = %q %v", v, ok)
	}
	if _, ok := setting("sounds=1\n# sound\n", "sound"); ok {
		t.Error("found a setting no line sets")
	}
	if got := withSetting("", "sound", "1"); got != "sound=1\n" {
		t.Errorf("new file: %q", got)
	}
	if got := withSetting("a=1\nsound=0\n\nb=2", "sound", "1"); got != "a=1\nb=2\nsound=1\n" {
		t.Errorf("replaced: %q", got)
	}
}
