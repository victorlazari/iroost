package remote

import (
	"encoding/json"
	"errors"
	"strings"
)

// tailnet is what `tailscale status --json` says about this machine.
type tailnet struct {
	state string // BackendState: Running when connected
	certs int    // how many HTTPS certificate domains
	host  string // this machine's tailnet name
	login string // this machine's Tailscale login
}

func tsInfo(data []byte) tailnet {
	var st struct {
		BackendState string
		CertDomains  []string
		Self         struct {
			DNSName string
			UserID  json.Number
		}
		User map[string]struct{ LoginName string }
	}
	_ = json.Unmarshal(data, &st) // not JSON: every field stays empty
	return tailnet{state: orDefault(st.BackendState, "unknown"), certs: len(st.CertDomains),
		host: strings.TrimSuffix(st.Self.DNSName, "."), login: st.User[st.Self.UserID.String()].LoginName}
}

// tri is an answer Tailscale may be unable to give.
type tri int

const (
	no tri = iota
	yes
	unknown
)

// anyObject reports whether hit is true for any object in the serve status, at any depth; unknown when the status
// is not JSON (Tailscale is not running, or printed nothing).
func anyObject(data []byte, hit func(map[string]any) bool) tri {
	var root any
	if json.Unmarshal(data, &root) != nil {
		return unknown
	}
	if walk(root, hit) {
		return yes
	}
	return no
}

func walk(v any, hit func(map[string]any) bool) bool {
	switch x := v.(type) {
	case map[string]any:
		if hit(x) {
			return true
		}
		for _, c := range x {
			if walk(c, hit) {
				return true
			}
		}
	case []any:
		for _, c := range x {
			if walk(c, hit) {
				return true
			}
		}
	}
	return false
}

// funnelOn: Funnel is on for host:443, in any serve config.
func funnelOn(status []byte, host string) tri {
	return anyObject(status, func(o map[string]any) bool {
		allow, _ := o["AllowFunnel"].(map[string]any)
		v := allow[host+":443"]
		return v != nil && v != false
	})
}

// publishedIn: the tailnet routes /uuid, in any serve config.
func publishedIn(status []byte, uuid string) tri {
	return anyObject(status, func(o map[string]any) bool {
		handlers, _ := o["Handlers"].(map[string]any)
		_, has := handlers["/"+uuid]
		return has
	})
}

// soleRoute: /uuid is the only thing served: no background config and no other handler, so `serve reset` would
// touch nobody else's serve.
func soleRoute(status []byte, uuid string) bool {
	var root map[string]any
	if json.Unmarshal(status, &root) != nil {
		return false
	}
	_, tcp := root["TCP"]
	_, web := root["Web"]
	var paths []string
	walk(root, func(o map[string]any) bool {
		handlers, _ := o["Handlers"].(map[string]any)
		for p := range handlers {
			paths = append(paths, p)
		}
		return false
	})
	return !tcp && !web && len(paths) == 1 && paths[0] == "/"+uuid
}

var errNotFound = errors.New("not found")

const tailscaleApp = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

// tailscaleBin is the Tailscale CLI: PATH's, then the macOS app's. The app installs /usr/local/bin/tailscale as a
// `#!/bin/sh` wrapper that does not exec the app's binary: signals to a serve started through it hit the shell,
// never the real client, which then never ends its foreground session cleanly, and tailscaled keeps the route
// published for good. So the app's binary itself is used when PATH holds a script.
func tailscaleBin(look func(string) (string, error), head func(path string) string, isExec func(path string) bool) string {
	bin, err := look("tailscale")
	if err != nil {
		return tailscaleApp
	}
	if head(bin) == "#!" && isExec(tailscaleApp) {
		return tailscaleApp
	}
	return bin
}
