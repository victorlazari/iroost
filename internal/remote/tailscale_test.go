package remote

import (
	"testing"
)

func TestTailscalesStatusGivesStateCertificatesNameAndLogin(t *testing.T) {
	j := `{"BackendState":"Running","CertDomains":["m.tail.ts.net"],"Self":{"DNSName":"m.tail.ts.net.","UserID":123456789012345678},
	 "User":{"123456789012345678":{"LoginName":"ana@x.com"},"9":{"LoginName":"other@x.com"}}}`
	if got := tsInfo([]byte(j)); got != (tailnet{"Running", 1, "m.tail.ts.net", "ana@x.com"}) {
		t.Fatalf("%+v", got)
	}
	if got := tsInfo([]byte(`{"BackendState":"Stopped","CertDomains":null,"Self":{}}`)); got != (tailnet{"Stopped", 0, "", ""}) {
		t.Fatalf("%+v", got)
	}
	for _, j := range []string{"", "not json", "{}"} {
		if got := tsInfo([]byte(j)); got != (tailnet{"unknown", 0, "", ""}) {
			t.Fatalf("%q: %+v", j, got)
		}
	}
}

func TestFunnelIsOnOffOrUnknown(t *testing.T) {
	on := `{"TCP":{"443":{"HTTPS":true}},"AllowFunnel":{"m.ts.net:443":true}}`
	deep := `{"Foreground":{"abc":{"AllowFunnel":{"m.ts.net:443":true}}}}`
	for j, want := range map[string]tri{
		on: yes, deep: yes,
		`{"AllowFunnel":{"m.ts.net:443":false}}`:     no,
		`{"AllowFunnel":{"other.ts.net:443":true}}`:  no,
		`{"AllowFunnel":{"m.ts.net:8443":true}}`:     no,
		`{"AllowFunnel":"m.ts.net:443"}`:             no,
		`{"x":[{"AllowFunnel":{"m.ts.net:443":1}}]}`: yes,
		`{}`: no, ``: unknown, `{"AllowFunnel"`: unknown,
	} {
		if got := funnelOn([]byte(j), "m.ts.net"); got != want {
			t.Errorf("%s: %v, want %v", j, got, want)
		}
	}
}

func TestAPathIsPublishedWhenAnyServeConfigRoutesIt(t *testing.T) {
	fg := `{"Foreground":{"s1":{"TCP":{"443":{"HTTPS":true}},"Web":{"m.ts.net:443":{"Handlers":{"/` + u1 + `":{"Proxy":"http://127.0.0.1:1"}}}}}}}`
	bg := `{"TCP":{},"Web":{"m.ts.net:443":{"Handlers":{"/` + u1 + `":{},"/other":{}}}}}`
	for j, want := range map[string]tri{
		fg: yes, bg: yes,
		`{"Web":{"h":{"Handlers":{"/other":{}}}}}`:       no,
		`{"Web":{"h":{"Handlers":{"/` + u1 + `x":{}}}}}`: no,
		`{"Handlers":"/` + u1 + `"}`:                     no,
		`{}`:                                             no, ``: unknown, `[`: unknown,
	} {
		if got := publishedIn([]byte(j), u1); got != want {
			t.Errorf("%s: %v, want %v", j, got, want)
		}
	}
	if !soleRoute([]byte(fg), u1) {
		t.Error("a lone foreground route is the sole thing served")
	}
	for _, j := range []string{bg, // a background config
		`{"Foreground":{"a":{"Web":{"h":{"Handlers":{"/` + u1 + `":{}}}}},"b":{"Web":{"h":{"Handlers":{"/x":{}}}}}}}`, // another handler
		`{"Web":{"h":{"Handlers":{"/` + u1 + `":{}}}}}`, `{"TCP":{},"Foreground":{"a":{"Web":{"h":{"Handlers":{"/` + u1 + `":{}}}}}}}`,
		`{}`, ``} {
		if soleRoute([]byte(j), u1) {
			t.Errorf("%s: serve reset would touch someone else's serve", j)
		}
	}
}

func TestTheTailscaleProgramIsTheAppsOwnWhenPathHoldsAWrapperScript(t *testing.T) {
	const app = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	look := func(found string) func(string) (string, error) {
		return func(string) (string, error) {
			if found == "" {
				return "", errNotFound
			}
			return found, nil
		}
	}
	head := func(m map[string]string) func(string) string { return func(p string) string { return m[p] } }
	isExec := func(paths ...string) func(string) bool { return func(p string) bool { return contains(paths, p) } }
	for name, c := range map[string]struct {
		got, want string
	}{
		"on PATH, a binary":          {tailscaleBin(look("/usr/bin/tailscale"), head(map[string]string{"/usr/bin/tailscale": "\x7fE"}), isExec(app)), "/usr/bin/tailscale"},
		"on PATH, the app's wrapper": {tailscaleBin(look("/usr/local/bin/tailscale"), head(map[string]string{"/usr/local/bin/tailscale": "#!"}), isExec(app)), app},
		"a wrapper and no app":       {tailscaleBin(look("/usr/local/bin/tailscale"), head(map[string]string{"/usr/local/bin/tailscale": "#!"}), isExec()), "/usr/local/bin/tailscale"},
		"not on PATH: the app's":     {tailscaleBin(look(""), head(nil), isExec(app)), app},
	} {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", name, c.got, c.want)
		}
	}
}
