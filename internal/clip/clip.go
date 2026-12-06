// Package clip puts text on the clipboard of the computer in front of you.
package clip

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Program is the program that copies its input on this computer; none where only the terminal can.
func Program(has func(string) bool, getenv func(string) string) []string {
	switch {
	case has("pbcopy"):
		return []string{"pbcopy"}
	case getenv("WAYLAND_DISPLAY") != "" && has("wl-copy"):
		return []string{"wl-copy"}
	case getenv("DISPLAY") != "" && has("xclip"):
		return []string{"xclip", "-selection", "clipboard"}
	}
	return nil
}

// Run copies text with argv; false when there is no program or it fails.
func Run(argv []string, text string) bool {
	if argv == nil {
		return false
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin = strings.NewReader(text)
	return c.Run() == nil
}

// Terminal asks the terminal to copy text (OSC 52), which works from any machine, SSH included.
func Terminal(tty io.Writer, text string) {
	fmt.Fprintf(tty, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
}

// Copy copies text with this computer's program, else through the terminal this command runs in.
func Copy(text string) {
	has := func(p string) bool { _, err := exec.LookPath(p); return err == nil }
	if !Run(Program(has, os.Getenv), text) {
		viaTerminal("/dev/tty", text)
	}
}

// viaTerminal asks the terminal at path; nothing when there is none (a command with no terminal).
func viaTerminal(path, text string) {
	if tty, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		Terminal(tty, text)
		tty.Close()
	}
}
