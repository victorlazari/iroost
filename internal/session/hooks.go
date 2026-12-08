package session

import (
	"bytes"
	"encoding/json"
)

// hookSettings is the --settings JSON of a Claude session iroost starts: Claude's own hooks tell the session's tmux
// what it is doing, in the session option @iroost_state (work, wait or idle), which the scan reads before it reads
// the screen. The hook runs on the machine, inside the session's pane: tmux hands it $TMUX_PANE and its own server,
// so no session name has to be quoted into it, and the machine needs nothing but sh and tmux. A hook never fails
// and never speaks: Claude shows what a hook prints.
//
//   - UserPromptSubmit: a prompt was sent, Claude works. PostToolUse: a tool ran (a permission was answered), it works on.
//   - Notification (a permission or a question only; the idle reminder is not one): it waits on the person.
//   - Stop: it finished its turn.
var hookSettings = func() string {
	type hook struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	type group struct {
		Matcher string `json:"matcher,omitempty"`
		Hooks   []hook `json:"hooks"`
	}
	on := func(state, matcher string) []group {
		cmd := `[ -z "$TMUX_PANE" ] || tmux set-option -t "$TMUX_PANE" @iroost_state ` + state + ` >/dev/null 2>&1; exit 0`
		return []group{{Matcher: matcher, Hooks: []hook{{Type: "command", Command: cmd}}}}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // the command keeps its > and &
	enc.Encode(map[string]any{"hooks": map[string][]group{
		"UserPromptSubmit": on("work", ""),
		"PostToolUse":      on("work", ""),
		"Notification":     on("wait", "permission_prompt|elicitation_dialog"),
		"Stop":             on("idle", ""),
	}})
	return string(bytes.TrimSpace(b.Bytes()))
}()

// claudeHooks is the flag that carries them, as one word for sh after it.
var claudeHooks = " --settings " + quote(hookSettings)
