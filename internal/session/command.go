// Package session is the commands that start and enter sessions: `iroost start` (detached, on a profile's machine),
// `iroost run` (here, in this folder, attached) and `iroost attach`.
package session

import (
	"regexp"
	"strings"
)

var bare = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// quote makes s one word for sh: as it is when it needs nothing, else inside single quotes.
func quote(s string) string {
	if bare.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// words is args as words of one sh command line; with is the same after a space, or nothing for no args.
func words(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = quote(a)
	}
	return strings.Join(q, " ")
}

func with(args ...string) string {
	if len(args) == 0 {
		return ""
	}
	return " " + words(args)
}

// keep is a session's command. If the agent exits (Ctrl-C twice, /exit, a crash) its session stays, and Enter runs
// resume: the same conversation. Only typing "end" closes it: Ctrl-C and Ctrl-D, easy to hit by accident in a
// viewer, do not (the trap is a handler, so the agent and its commands still get Ctrl-C).
func keep(agent, first, resume string) string {
	return "trap : INT; " + first + `; while :; do printf '\n  ` + agent +
		` exited. Enter: resume this conversation · type end + Enter: close the session\n  > '; read -r a || a=; [ "$a" = end ] && break; ` +
		resume + "; done"
}

// family is the model's name as the panel shows it: opus for claude-opus-4-5.
func family(model string) string {
	for _, f := range []string{"opus", "sonnet", "haiku", "fable"} {
		if strings.Contains(model, f) {
			return f
		}
	}
	return model
}

// has reports whether any of args is one of the flags, or starts with one of the prefixes (--print=).
func has(args []string, flags []string, prefixes ...string) bool {
	for _, a := range args {
		for _, f := range flags {
			if a == f {
				return true
			}
		}
		for _, p := range prefixes {
			if strings.HasPrefix(a, p) {
				return true
			}
		}
	}
	return false
}
