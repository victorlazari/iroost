// Package tmuxctl talks to the tmux server that holds iroost's own layouts (`tmux -L iroost`: the panel and the
// viewer side by side), never to a machine's sessions. It holds the server's name and the title contract with the
// browser client; the layout itself (open, _fit, _back) is package layout.
package tmuxctl

import (
	"os"
	"os/exec"
	"strings"
)

// Layout runs tmux commands on the layout server.
type Layout struct {
	Run func(args ...string) (string, error)
}

// Socket is the layout server's name: iroost, or what IROOST_TMUX_SOCKET names (a test's own server).
func Socket(getenv func(string) string) string {
	if s := getenv("IROOST_TMUX_SOCKET"); s != "" {
		return s
	}
	return "iroost"
}

// Argv is a tmux command on the layout server.
func Argv(getenv func(string) string, args ...string) []string {
	return append([]string{"tmux", "-L", Socket(getenv)}, args...)
}

// System is the Layout on this computer's layout server.
func System() Layout {
	return Layout{Run: func(args ...string) (string, error) {
		a := Argv(os.Getenv, args...)
		out, err := exec.Command(a[0], a[1:]...).Output()
		return string(out), err
	}}
}

// SetView records what panel ID's viewer shows, KEY and its state (work, wait or idle), in @iroost_view. zsh's _fit
// puts it in the layout's title as iroost|view|KEY|STATE|id=N (or iroost|wide|...), which the phone's header reads
// (gateway/client.js). The attached clients are refreshed so the title changes at once.
func (l Layout) SetView(id, key, state string) {
	if _, err := l.Run("set", "-t", "=iroost-"+id+":", "@iroost_view", key+"|"+state); err != nil {
		return
	}
	clients, _ := l.Run("list-clients", "-t", "=iroost-"+id, "-F", "#{client_name}")
	for _, c := range strings.Fields(clients) {
		_, _ = l.Run("refresh-client", "-t", c)
	}
}

// Browsers counts the browsers that have remote UUID open: each has a layout marked @iroost_remote UUID.
func (l Layout) Browsers(uuid string) int {
	out, _ := l.Run("list-sessions", "-F", "#{session_name} #{@iroost_remote}")
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if _, mark, _ := strings.Cut(line, " "); mark == uuid && uuid != "" {
			n++
		}
	}
	return n
}
