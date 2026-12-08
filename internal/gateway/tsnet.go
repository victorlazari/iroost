package gateway

import (
	"context"
	"errors"
	"net"
	"strings"

	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

// tsnetNode is Tailnet on tailscale.com/tsnet: the gateway is a node of its own, and its connections come from the
// tailnet, so WhoIs knows each caller. A first start needs the node signed in: TS_AUTHKEY in the environment (tsnet
// reads it), else the login link goes to the log; the node's key is kept in dir afterwards. The node is not
// ephemeral: it shows in the admin console (offline) between remotes, and keeps its name and key.
type tsnetNode struct{ srv *tsnet.Server }

func newTSNet(dir, name string, logf func(string, ...any)) Tailnet {
	return &tsnetNode{srv: &tsnet.Server{Dir: dir, Hostname: name, Logf: func(string, ...any) {}, UserLogf: logf}}
}

func (n *tsnetNode) Listen(ctx context.Context) (net.Listener, WhoIs, string, error) {
	st, err := n.srv.Up(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	host := ""
	if st.Self != nil {
		host = strings.TrimSuffix(st.Self.DNSName, ".")
	}
	if host == "" {
		return nil, nil, "", errors.New("the node has no name on the tailnet (is HTTPS enabled? DNS → HTTPS Certificates)")
	}
	lc, err := n.srv.LocalClient()
	if err != nil {
		return nil, nil, "", err
	}
	l, err := n.srv.ListenTLS("tcp", ":443")
	if err != nil {
		return nil, nil, "", err
	}
	return l, whoIsClient{lc}, host, nil
}

func (n *tsnetNode) Close() error { return n.srv.Close() }

type whoIsClient struct{ lc *local.Client }

func (c whoIsClient) WhoIs(ctx context.Context, remote string) (string, error) {
	who, err := c.lc.WhoIs(ctx, remote)
	if err != nil {
		return "", err
	}
	if who.Node == nil || who.Node.IsTagged() || who.UserProfile == nil {
		return "", nil // a tagged device has no user
	}
	return who.UserProfile.LoginName, nil
}
