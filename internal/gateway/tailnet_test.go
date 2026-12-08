package gateway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeWho is the tailnet's WhoIs: it answers what the test set, for whichever connection asks, and keeps the
// addresses it was asked about.
type fakeWho struct {
	mu    sync.Mutex
	login string
	err   error
	asked []string
}

func (f *fakeWho) set(login string, err error) {
	f.mu.Lock()
	f.login, f.err = login, err
	f.mu.Unlock()
}

func (f *fakeWho) WhoIs(_ context.Context, remote string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, remote)
	return f.login, f.err
}

// fakeTailnet is Tailnet on a loopback port: no tailscale, no network.
type fakeTailnet struct {
	who      *fakeWho
	host     string
	listenOK error
	addr     chan string // the listener's address, once Listen ran
	closed   chan struct{}
}

func newFakeTailnet() *fakeTailnet {
	return &fakeTailnet{who: &fakeWho{}, host: "m.tailnet.ts.net", addr: make(chan string, 1), closed: make(chan struct{})}
}

func (f *fakeTailnet) Listen(context.Context) (net.Listener, WhoIs, string, error) {
	if f.listenOK != nil {
		return nil, nil, "", f.listenOK
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, "", err
	}
	f.addr <- l.Addr().String()
	return l, f.who, f.host, nil
}

func (f *fakeTailnet) Close() error { close(f.closed); return nil }

// tailnetRun runs the gateway on a fake tailnet; it returns its address, the tailnet, a client that sends each
// request on a connection of its own, and what run returned.
func tailnetRun(t *testing.T, extra ...string) (*fakeTailnet, *http.Client, string, chan int, context.CancelFunc, string) {
	t.Helper()
	dir := sockDir(t)
	startUpstream(t, filepath.Join(dir, "ttyd.sock"))
	tn := newFakeTailnet()
	old := newTailnet
	newTailnet = func(config, func(string, ...any)) Tailnet { return tn }
	t.Cleanup(func() { newTailnet = old })
	audit := filepath.Join(dir, "audit.log")
	args := append([]string{"--tsnet", filepath.Join(dir, "node"), "--upstream", filepath.Join(dir, "ttyd.sock"), "--base", testBase,
		"--allow", "you@example.com,Her@Example.com", "--audit", audit}, extra...)
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan int, 1)
	go func() { done <- run(ctx, args, strings.NewReader("correct horse battery\n"), pw, io.Discard) }()
	line, err := bufio.NewReader(pr).ReadString('\n')
	if err != nil || line != "ready tsnet m.tailnet.ts.net\n" {
		t.Fatalf("stdout %q, %v", line, err)
	}
	addr := <-tn.addr
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(cancel)
	return tn, client, addr, done, cancel, audit
}

// call sends a request to the gateway as a browser on the tailnet would, claiming whatever headers it likes.
func call(t *testing.T, c *http.Client, addr, method, path string, h map[string]string, form url.Values) (*http.Response, string) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r, _ := http.NewRequest(method, "http://"+addr+path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Host = "m.tailnet.ts.net"
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return do(t, c, r)
}

func TestTailnetTakesTheLoginFromTheConnection(t *testing.T) {
	tn, c, addr, _, _, audit := tailnetRun(t)
	origin := map[string]string{"Origin": "https://m.tailnet.ts.net"}

	// An allowlisted identity (case ignored) reaches the form, signs in, and gets the terminal.
	tn.who.set("You@Example.com", nil)
	if resp, body := call(t, c, addr, "GET", testBase+"login", nil, nil); resp.StatusCode != 200 || !strings.Contains(body, "you@example.com") {
		t.Fatalf("login form: %d %q", resp.StatusCode, body)
	}
	resp, _ := call(t, c, addr, "POST", testBase+"login", origin, url.Values{"password": {testPassword}})
	ck := sessionCookie(resp)
	if resp.StatusCode != http.StatusSeeOther || ck == nil {
		t.Fatalf("login: %d %v", resp.StatusCode, resp.Header)
	}
	withCookie := map[string]string{"Cookie": cookieName + "=" + ck.Value}
	if resp, body := call(t, c, addr, "GET", testBase+"x", withCookie, nil); resp.StatusCode != 200 || !strings.HasPrefix(body, "terminal ") {
		t.Fatalf("terminal: %d %q", resp.StatusCode, body)
	}
	if len(tn.who.asked) == 0 || !strings.HasPrefix(tn.who.asked[0], "127.0.0.1:") {
		t.Errorf("WhoIs was asked about %v, not about the connections", tn.who.asked)
	}

	// The same cookie from another allowlisted identity is no session: it is bound to who the connection was.
	tn.who.set("her@example.com", nil)
	if resp, _ := call(t, c, addr, "GET", testBase+"x", withCookie, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a session of another identity: %d, want 401", resp.StatusCode)
	}

	// The audit trail names the identity WhoIs gave.
	b, _ := os.ReadFile(audit)
	if !strings.Contains(string(b), " login user=you@example.com sid=") {
		t.Errorf("audit: %q", b)
	}
}

func TestTailnetRefusesWhatWhoIsRefuses(t *testing.T) {
	tn, c, addr, _, _, _ := tailnetRun(t)
	forged := map[string]string{"Tailscale-User-Login": "you@example.com", "Tailscale-User-Name": "You", "Tailscale-App-Capabilities": "{}"}
	for _, tc := range []struct {
		name  string
		login string
		err   error
	}{
		{"not allowlisted", "eve@example.com", nil},
		{"a tagged device has no user", "", nil},
		{"the lookup fails", "", errors.New("tailscaled said no")},
		{"the lookup fails with an allowlisted answer", "you@example.com", errors.New("timeout")},
	} {
		tn.who.set(tc.login, tc.err)
		// Whatever the caller claims in headers (here, an allowlisted login) changes nothing: closed.
		for _, h := range []map[string]string{nil, forged} {
			resp, body := call(t, c, addr, "GET", testBase+"login", h, nil)
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("%s (headers %v): %d %q, want 403", tc.name, h != nil, resp.StatusCode, body)
			}
			if strings.Contains(body, "tailscaled said no") || strings.Contains(body, "timeout") {
				t.Errorf("%s: the lookup's error reached the caller: %q", tc.name, body)
			}
		}
	}
}

func TestTailnetIgnoresIdentityHeadersTheCallerSends(t *testing.T) {
	tn, c, addr, _, _, audit := tailnetRun(t)
	// WhoIs says you; the caller claims to be her, twice, and sends tailscale headers of every kind.
	tn.who.set("you@example.com", nil)
	h := map[string]string{"Tailscale-User-Login": "her@example.com", "Tailscale-User-Name": "Her", "Tailscale-Foo": "1", "Origin": "https://m.tailnet.ts.net"}
	resp, _ := call(t, c, addr, "POST", testBase+"login", h, url.Values{"password": {testPassword}})
	ck := sessionCookie(resp)
	if ck == nil {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	b, _ := os.ReadFile(audit)
	if !strings.Contains(string(b), " login user=you@example.com ") || strings.Contains(string(b), "her@example.com") {
		t.Errorf("the session is not the connection's: %q", b)
	}
	// And a header-only claim to be an allowed login never signs in as it: WhoIs says eve.
	tn.who.set("eve@example.com", nil)
	if resp, _ := call(t, c, addr, "POST", testBase+"login", h, url.Values{"password": {testPassword}}); resp.StatusCode != http.StatusForbidden || sessionCookie(resp) != nil {
		t.Errorf("a forged header signed in: %d", resp.StatusCode)
	}
}

func TestTailnetFlags(t *testing.T) {
	base := []string{"--upstream", "/d/ttyd.sock", "--base", testBase, "--allow", "a@x"}
	for name, args := range map[string][]string{
		"neither":           base,
		"both":              append([]string{"--listen", "/d/gw.sock", "--tsnet", "/d/node"}, base...),
		"stripped":          append([]string{"--tsnet", "/d/node", "--stripped"}, base...),
		"a host of its own": append([]string{"--tsnet", "/d/node", "--host", "m.ts.net"}, base...),
	} {
		if _, err := parseFlags(args, io.Discard); !errors.Is(err, errUsage) {
			t.Errorf("%s: %v, want usage", name, err)
		}
	}
	if c, err := parseFlags(append([]string{"--tsnet", "/d/node", "--tsnet-name", "box"}, base...), io.Discard); err != nil || c.tsnetDir != "/d/node" || c.tsnetName != "box" {
		t.Errorf("--tsnet: %+v %v", c, err)
	}
}

func TestTailnetStateFolderMustBePrivate(t *testing.T) {
	dir := sockDir(t)
	node := filepath.Join(dir, "node")
	if err := os.Mkdir(node, 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"--tsnet", node, "--upstream", filepath.Join(dir, "ttyd.sock"), "--base", testBase, "--allow", "a@x"}
	if code := run(context.Background(), args, strings.NewReader("correct horse battery\n"), io.Discard, io.Discard); code != 1 {
		t.Errorf("a state folder others can enter: exit %d, want 1", code)
	}
}

func TestTailnetThatCannotJoinFailsTheGateway(t *testing.T) {
	dir := sockDir(t)
	tn := newFakeTailnet()
	tn.listenOK = errors.New("not signed in")
	old := newTailnet
	newTailnet = func(config, func(string, ...any)) Tailnet { return tn }
	defer func() { newTailnet = old }()
	var errs strings.Builder
	args := []string{"--tsnet", filepath.Join(dir, "node"), "--upstream", filepath.Join(dir, "ttyd.sock"), "--base", testBase, "--allow", "a@x"}
	if code := run(context.Background(), args, strings.NewReader("correct horse battery\n"), io.Discard, &errs); code != 1 || !strings.Contains(errs.String(), "not signed in") {
		t.Errorf("exit %d, %q", code, errs.String())
	}
	select {
	case <-tn.closed:
	default:
		t.Error("the node was not closed")
	}
}

func TestTailnetEndsWithItsSessionsOnShutdownAndTTL(t *testing.T) {
	tn, c, addr, done, cancel, audit := tailnetRun(t)
	tn.who.set("you@example.com", nil)
	resp, _ := call(t, c, addr, "POST", testBase+"login", map[string]string{"Origin": "https://m.tailnet.ts.net"}, url.Values{"password": {testPassword}})
	if sessionCookie(resp) == nil {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit %d on shutdown", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no shutdown")
	}
	select {
	case <-tn.closed:
	default:
		t.Error("the node stayed on the tailnet after shutdown")
	}
	if _, err := http.Get("http://" + addr + testBase); err == nil {
		t.Error("still serving after shutdown")
	}
	if b, _ := os.ReadFile(audit); !strings.HasSuffix(string(b), " shutdown reason=signal\n") {
		t.Errorf("audit: %q", b)
	}

	// --ttl ends it by itself, too.
	_, _, _, done2, _, audit2 := tailnetRun(t, "--ttl", "300ms")
	select {
	case code := <-done2:
		if code != 0 {
			t.Errorf("ttl exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the ttl did not end it")
	}
	if b, _ := os.ReadFile(audit2); !strings.HasSuffix(string(b), " shutdown reason=ttl\n") {
		t.Errorf("audit: %q", b)
	}
}

func TestTailnetSessionExpiresWhenIdle(t *testing.T) {
	tn, c, addr, _, _, _ := tailnetRun(t, "--idle", "400ms")
	tn.who.set("you@example.com", nil)
	resp, _ := call(t, c, addr, "POST", testBase+"login", map[string]string{"Origin": "https://m.tailnet.ts.net"}, url.Values{"password": {testPassword}})
	ck := sessionCookie(resp)
	if ck == nil {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	h := map[string]string{"Cookie": cookieName + "=" + ck.Value}
	if resp, _ := call(t, c, addr, "GET", testBase+"x", h, nil); resp.StatusCode != 200 {
		t.Fatalf("a live session: %d", resp.StatusCode)
	}
	time.Sleep(700 * time.Millisecond)
	if resp, _ := call(t, c, addr, "GET", testBase+"x", h, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("an idle session: %d, want 401", resp.StatusCode)
	}
}
