package lan

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func key(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testNode(t *testing.T, name, addr string) *Node {
	t.Helper()
	k := key(t)
	cert, err := certificate(k)
	if err != nil {
		t.Fatal(err)
	}
	return &Node{
		done: t.Context().Done(), key: k, cert: cert,
		prefix: netip.MustParsePrefix("192.168.1.2/24"),
		self:   Peer{ID(k.Public().(ed25519.PublicKey)), name, "frontend", addr, string(cert.Certificate[0])},
		peers:  make(map[Peer]time.Time),
	}
}

func TestDiscovery(t *testing.T) {
	a := testNode(t, "alice", "192.168.1.2:42851")
	b := testNode(t, "bob", "192.168.1.3:57238")
	src := netip.MustParseAddr("192.168.1.3")
	now := time.Now()
	packet := b.beacon(now)
	tampered := bytes.Replace(packet, []byte("bob"), []byte("eve"), 1)
	a.observe(nil, src, now)
	a.observe(tampered, src, now)
	a.observe(packet, netip.MustParseAddr("192.168.1.99"), now)
	a.observe(b.beacon(now.Add(-time.Hour)), src, now)
	a.observe(b.beacon(now.Add(time.Hour)), src, now)
	a.observe(a.beacon(now), a.prefix.Addr(), now)
	if len(a.Peers()) != 0 {
		t.Fatal("accepted invalid or own advertisement")
	}
	a.observe(packet, src, now)
	a.observe(packet, src, now)
	if !slices.Equal(a.Peers(), []Peer{b.self}) {
		t.Fatalf("unexpected peers: %+v", a.Peers())
	}
	b.self.Project = "backend"
	b.self.Addr = "192.168.1.3:57239"
	a.observe(b.beacon(now), src, now)
	if len(a.Peers()) != 2 {
		t.Fatal("lost second project for same peer")
	}
	a.expire(now.Add(peerLifetime))
	if len(a.Peers()) != 0 {
		t.Fatal("stale peers remain")
	}
}

func TestInvalidDestinations(t *testing.T) {
	n := testNode(t, "alice", "192.168.1.2:42851")
	for _, addr := range []string{
		"", "10.0.0.1:1234", "192.168.1.3:0", "192.168.2.20:7000",
		"192.168.1.10", "localhost:9000", "1.1.1.1:80", "127.0.0.1:22",
		"[::1]:80", "[::ffff:192.168.1.25]:443", "100.64.0.3:6160",
	} {
		p := n.self
		p.Addr = addr
		_, err := n.Do(t.Context(), p, nil)
		if err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("destination %q should be rejected before dial, got %v", addr, err)
		}
	}
	if _, err := n.Do(t.Context(), n.self, make([]byte, maxSize+1)); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("large message not rejected before dial: %v", err)
	}
}

func TestFrames(t *testing.T) {
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, uint32(maxSize+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(&buf); err == nil {
		t.Fatal("read overlong frame")
	}
	for _, payload := range [][]byte{nil, []byte("hi"), make([]byte, maxSize)} {
		if err := writeFrame(&buf, payload); err != nil {
			t.Fatal(err)
		}
		result, err := readFrame(&buf)
		if !bytes.Equal(payload, result) || err != nil {
			t.Errorf("round trip of %d bytes failed: %v", len(payload), err)
		}
	}
}

func TestPinnedBeacon(t *testing.T) {
	client := testNode(t, "alice", "192.168.1.2:42851")
	server := testNode(t, strings.Repeat("b", 40), "192.168.1.3:57238")
	server.self.Project = strings.Repeat("p", 40)
	if len(server.beacon(time.Now())) > maxDatagram {
		t.Fatal("certificate and labels exceed the discovery packet budget")
	}
	peer := server.self
	peer.certificate = client.self.certificate
	if _, err := client.clientConfig(peer); err == nil {
		t.Fatal("accepted a different identity's certificate")
	}
	peer.certificate = ""
	if _, err := client.clientConfig(peer); err == nil {
		t.Fatal("accepted a missing certificate")
	}
}

func acceptExchange(t *testing.T, server *Node) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := listener.AcceptTCP()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		server.handle(t.Context(), c, server.tlsConfig(server.self.Project, ""))
	}()
	return listener.Addr().String(), done
}

func exchange(addr string, cfg *tls.Config) ([]byte, error) {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp4", addr, cfg)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := writeFrame(conn, []byte("hello")); err != nil {
		return nil, err
	}
	return readFrame(conn)
}

func exchangeConfig(t *testing.T, tc string, client, server *Node) *tls.Config {
	t.Helper()
	peer := server.self
	switch tc {
	case "wrong-key":
		peer = client.self
	case "stale-project":
		peer.Project = "backend"
	}
	cfg, err := client.clientConfig(peer)
	if err != nil {
		t.Fatal(err)
	}
	switch tc {
	case "missing-client-cert":
		cfg.Certificates = nil
	case "wrong-name":
		cfg.ServerName = "other.invalid"
	case "untrusted-server":
		cfg.RootCAs = x509.NewCertPool()
	}
	return cfg
}

// Exercise the real TLS server on loopback without exposing a port to the LAN.
func TestAuthenticatedExchange(t *testing.T) {
	client := testNode(t, "alice", "")
	server := testNode(t, "bob", "")
	for _, tc := range []string{"valid", "wrong-key", "wrong-name", "untrusted-server", "missing-client-cert", "stale-project", "rejected", "oversized-reply"} {
		t.Run(tc, func(t *testing.T) {
			called := false
			server.handler = func(id string, data []byte) ([]byte, error) {
				called = true
				if id != client.self.ID || string(data) != "hello" {
					t.Errorf("invalid caller or body: %q %q", id, data)
				}
				switch tc {
				case "rejected":
					return nil, errors.New("private server detail")
				case "oversized-reply":
					return make([]byte, maxSize+1), nil
				default:
					return []byte("ack"), nil
				}
			}
			cfg := exchangeConfig(t, tc, client, server)
			addr, done := acceptExchange(t, server)
			reply, err := exchange(addr, cfg)
			<-done
			checkExchange(t, tc, called, reply, err)
		})
	}
}

func checkExchange(t *testing.T, tc string, called bool, reply []byte, err error) {
	t.Helper()
	switch tc {
	case "valid":
		if !called || err != nil || string(reply) != "ack" {
			t.Fatalf("exchange failed: %v %q", err, reply)
		}
	case "rejected", "oversized-reply":
		if !called || !errors.Is(err, ErrRejected) {
			t.Fatalf("unexpected rejection: %v", err)
		}
	default:
		if called || err == nil {
			t.Fatalf("unexpected exchange, called=%v err=%v", called, err)
		}
	}
}

// This test broadcasts on a private network. Always require an explicit
// interface rather than choosing one on a developer's workstation.
func TestLAN(t *testing.T) {
	iface := os.Getenv("LANA2A_TEST_INTERFACE")
	if iface == "" {
		t.Skip("set LANA2A_TEST_INTERFACE to test multicast and two live nodes")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	aliceKey := key(t)
	aliceID := ID(aliceKey.Public().(ed25519.PublicKey))
	handler := func(id string, data []byte) ([]byte, error) {
		if id != aliceID {
			return nil, ErrRejected
		}
		return data, nil
	}
	bobKey := key(t)
	start := func(k ed25519.PrivateKey, name, project string) *Node {
		t.Helper()
		n, err := Start(ctx, iface, k, name, project, handler)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { n.Close() })
		return n
	}
	a := start(aliceKey, "alice", "sample")
	b := start(bobKey, "bob", "docs")
	c := start(bobKey, "bob", "backend")
	for !slices.Contains(a.Peers(), b.self) || !slices.Contains(a.Peers(), c.self) || !slices.Contains(b.Peers(), a.self) {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for peers: %d %d", len(a.Peers()), len(b.Peers()))
		case <-time.After(50 * time.Millisecond):
		}
	}
	req := bytes.Repeat([]byte("x"), maxSize)
	result, err := a.Do(ctx, c.self, req)
	if err != nil || !bytes.Equal(result, req) {
		t.Fatalf("exchange failed: %v (%d bytes)", err, len(result))
	}
	if _, err := c.Do(ctx, b.self, nil); !errors.Is(err, ErrRejected) {
		t.Fatalf("wrong result for a rejected ID: %v", err)
	}
	a.Close()
	if _, err := a.Do(ctx, b.self, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled context: %v", err)
	}
}

func TestPrivateSubnet(t *testing.T) {
	for prefix, want := range map[string]bool{
		"10.1.2.3/7": false, "10.1.2.3/8": true,
		"172.16.0.1/12": true, "172.24.0.1/11": false,
		"192.168.1.1/15": false, "192.168.1.1/24": true,
		"127.0.0.1/8": false, "0.0.0.0/0": false, "fc00::1/64": false,
	} {
		if got := privateSubnet(netip.MustParsePrefix(prefix)); got != want {
			t.Errorf("privateSubnet(%q) = %v, want %v", prefix, got, want)
		}
	}
}
