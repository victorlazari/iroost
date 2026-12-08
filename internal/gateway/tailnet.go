package gateway

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
)

// WhoIs says which Tailscale user is at the other end of a connection. remote is the connection's own address (what
// the HTTP server saw: r.RemoteAddr), which only the tailnet node can have: a caller cannot put it in a request. The
// login is empty for a tagged device, which has no user. An error means "could not tell".
type WhoIs interface {
	WhoIs(ctx context.Context, remote string) (login string, err error)
}

// Tailnet is the gateway's own node on the tailnet (--tsnet): it joins, serves HTTPS on it, and can say who each
// connection is. The adapter for tailscale.com/tsnet is tsnet.go; tests use a fake.
type Tailnet interface {
	// Listen joins the tailnet (it may wait for a login, until ctx ends) and returns the HTTPS listener, the lookup
	// for its connections and the node's name (m.tailnet.ts.net).
	Listen(ctx context.Context) (l net.Listener, who WhoIs, host string, err error)
	Close() error
}

// newTailnet is the node of --tsnet; a test replaces it.
var newTailnet = func(c config, logf func(format string, args ...any)) Tailnet {
	return newTSNet(c.tsnetDir, c.tsnetName, logf)
}

// checkStateDir makes the node's state folder, 0700 (it holds the node's key), and refuses one others can enter.
func checkStateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is %04o; it must be 0700", dir, fi.Mode().Perm())
	}
	return nil
}

// verify makes the connection the only source of identity. Every Tailscale-* header the caller sent is dropped (a
// browser can send any header; behind `tailscale serve` only Tailscale's own survive, but here nothing sits in
// front), and Tailscale-User-Login is set to what WhoIs says about this connection. A lookup that fails, or finds no
// user, leaves no login: the request is refused (fail closed). It reports whether the request may go on.
func (s *server) verify(w http.ResponseWriter, r *http.Request) bool {
	for k := range r.Header {
		if strings.HasPrefix(http.CanonicalHeaderKey(k), "Tailscale-") {
			delete(r.Header, k)
		}
	}
	login, err := s.who.WhoIs(r.Context(), r.RemoteAddr)
	if err != nil {
		s.log.Printf("refused %s: cannot tell who it is: %v", r.RemoteAddr, err)
		http.Error(w, "could not verify your Tailscale identity", http.StatusForbidden)
		return false
	}
	if login = strings.ToLower(strings.TrimSpace(login)); login != "" {
		r.Header.Set("Tailscale-User-Login", login)
	}
	return true
}
