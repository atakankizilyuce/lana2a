package lan

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDestinationRequiresIdentityAndProject(t *testing.T) {
	n := testNode(t, "alice", "192.168.1.2:42851")
	p := testNode(t, "bob", "192.168.1.3:57238").self
	if addr, err := n.destination(p); err != nil || addr.String() != p.Addr {
		t.Fatalf("valid session unavailable: %v", err)
	}
	for _, tc := range []struct{ name, id, project string }{
		{"missing identity", "", p.Project},
		{"truncated identity", p.ID[:63], p.Project},
		{"non-hex identity", strings.Repeat("z", 64), p.Project},
		{"missing project", p.ID, ""},
		{"nested project", p.ID, "api/docs"},
		{"oversized project", p.ID, strings.Repeat("a", 41)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer := p
			peer.ID, peer.Project = tc.id, tc.project
			if addr, err := n.destination(peer); err == nil || addr.IsValid() {
				t.Fatal("invalid session resolved to a dialable address")
			}
		})
	}
}

func TestSessionBindingAfterAddressReuse(t *testing.T) {
	client := testNode(t, "alice", "192.168.1.2:42851")
	server := testNode(t, "bob", "192.168.1.3:57238")
	replacement := testNode(t, server.self.Name, server.self.Addr)
	cfg, err := client.clientConfig(server.self)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.VerifyConnection == nil {
		t.Fatal("missing session binding verification")
	}
	// Exercise the identity and project checks independently of TLS chain
	// validation. A reused name and address must grant no additional trust.
	verify := func(node *Node, project string) error {
		cert, err := x509.ParseCertificate(node.cert.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		return cfg.VerifyConnection(tls.ConnectionState{
			PeerCertificates:   []*x509.Certificate{cert},
			NegotiatedProtocol: protocol + "/" + project,
		})
	}
	if err := verify(server, server.self.Project); err != nil {
		t.Fatal(err)
	}
	if verify(server, "backend") == nil {
		t.Fatal("accepted another project sharing the same key")
	}
	if verify(replacement, server.self.Project) == nil {
		t.Fatal("accepted another identity at the same address")
	}
}

func TestDiscoveryRefreshAtCapacity(t *testing.T) {
	n := testNode(t, "alice", "192.168.1.2:42851")
	session := testNode(t, "bob", "192.168.1.3:57238").self
	now := time.Now()
	for i := range maxPeers {
		p := session
		p.Project = "session-" + strconv.Itoa(i)
		n.remember(p, now)
	}
	n.remember(session, now)
	if _, ok := n.peers[session]; ok || len(n.peers) != maxPeers {
		t.Fatal("new session displaced a live peer")
	}

	active := session
	active.Project = "session-0"
	n.remember(active, now.Add(announceInterval))
	n.remember(session, now.Add(peerLifetime))
	if len(n.peers) != 2 || n.peers[active].IsZero() || n.peers[session].IsZero() {
		t.Fatal("expected only the refreshed and newly discovered sessions")
	}
}

func TestCanceledNodeRejectsWork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Start(ctx, "", nil, "", "", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("start did not stop before interface setup: %v", err)
	}
	n := testNode(t, "alice", "192.168.1.2:42851")
	n.done = ctx.Done()
	if _, err := n.Do(t.Context(), Peer{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed node attempted to resolve a session: %v", err)
	}
}

func TestDiscoveryIgnoresOffSubnetBeacon(t *testing.T) {
	n := testNode(t, "alice", "192.168.1.2:42851")
	remote := testNode(t, "bob", "192.168.2.3:57238")
	now := time.Now()
	source := netip.MustParseAddrPort(remote.self.Addr).Addr()
	n.observe(remote.beacon(now), source, now)
	if len(n.Peers()) != 0 {
		t.Fatal("discovered a signed session outside the selected subnet")
	}
}
