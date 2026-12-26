package lan

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

func TestStartRequiresValidSession(t *testing.T) {
	k := key(t)
	reject := func(string, []byte) ([]byte, error) { return nil, ErrRejected }
	for _, tc := range []struct {
		name, project string
		key           ed25519.PrivateKey
		want          string
	}{
		{"", "docs", k, "name and project"},
		{"alice", "api/web", k, "name and project"},
		{"alice", "docs", nil, "private key"},
		{"alice", "docs", k, "LAN interface"},
	} {
		if _, err := Start(t.Context(), "", tc.key, tc.name, tc.project, reject); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q during session validation, got %v", tc.want, err)
		}
	}
}

func TestRejectUnsupportedInterfaces(t *testing.T) {
	const required = net.FlagUp | net.FlagMulticast
	for _, flags := range []net.Flags{net.FlagMulticast, net.FlagUp, required | net.FlagLoopback, required | net.FlagPointToPoint} {
		if _, err := localPrefix(&net.Interface{Flags: flags}); err == nil || !strings.Contains(err.Error(), "multicast capable") {
			t.Errorf("unexpected interface validation for %v: %v", flags, err)
		}
	}
}

func testAddresses(t *testing.T, addresses []string) []net.Addr {
	t.Helper()
	var addrs []net.Addr
	for _, address := range addresses {
		ip, network, err := net.ParseCIDR(address)
		if err != nil {
			t.Fatal(err)
		}
		network.IP = ip
		addrs = append(addrs, network)
	}
	return addrs
}

func TestSelectPrefix(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses []string
		want      string
	}{
		{"dual stack", []string{"fe80::1/64", "10.1.2.3/24"}, "10.1.2.3/24"},
		{"no address", nil, ""},
		{"IPv6 only", []string{"fd00::1/64"}, ""},
		{"multiple IPv4 addresses", []string{"10.1.2.3/24", "10.1.2.4/24"}, ""},
		{"public IPv4", []string{"192.0.2.1/24"}, ""},
		{"partially public subnet", []string{"10.1.2.3/7"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addrs := testAddresses(t, tc.addresses)
			got, err := selectPrefix("test", addrs)
			if tc.want == "" {
				if err == nil || got.IsValid() {
					t.Fatalf("unexpected prefix %v", got)
				}
			} else if err != nil || got.String() != tc.want {
				t.Fatalf("got %v, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestRejectMissingDiscoveryCertificate(t *testing.T) {
	client := testNode(t, "alice", "192.168.1.2:42851")
	server := testNode(t, "bob", "192.168.1.3:57238")
	server.cert.Certificate[0] = nil
	source := netip.MustParseAddrPort(server.self.Addr).Addr()
	now := time.Now()
	client.observe(server.beacon(now), source, now)
	if len(client.Peers()) != 0 {
		t.Fatal("advertisement without a certificate added a route")
	}
	peer := server.self
	peer.certificate = ""
	if _, err := client.Do(t.Context(), peer, nil); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("expected certificate error before dialing, got %v", err)
	}
}

func TestClientCertificateValidityWindow(t *testing.T) {
	client := testNode(t, "alice", "")
	server := testNode(t, "bob", "")
	cfg := server.tlsConfig(server.self.Project, "")
	cert, err := x509.ParseCertificate(client.cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, NegotiatedProtocol: cfg.NextProtos[0]}
	if err := cfg.VerifyConnection(state); err != nil {
		t.Fatal(err)
	}
	cert.NotAfter = time.Now().Add(-time.Minute)
	if cfg.VerifyConnection(state) == nil {
		t.Fatal("expired client certificate accepted")
	}
	cert.NotBefore = time.Now().Add(time.Minute)
	cert.NotAfter = cert.NotBefore.Add(time.Hour)
	if cfg.VerifyConnection(state) == nil {
		t.Fatal("future client certificate accepted")
	}
}

func TestInterruptedFrames(t *testing.T) {
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	if err := writeFrame(writer, []byte("payload")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("unexpected frame write error: %v", err)
	}
	for _, data := range [][]byte{{0, 0}, {0, 0, 0, 2, 'a'}} {
		if _, err := readFrame(bytes.NewReader(data)); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("unexpected short frame error: %v", err)
		}
	}
}

func TestDisconnectedClientCannotDeliverPartialFrame(t *testing.T) {
	client := testNode(t, "alice", "")
	server := testNode(t, "bob", "")
	server.handler = func(string, []byte) ([]byte, error) {
		t.Error("partial frame reached the application")
		return nil, ErrRejected
	}
	addr, done := acceptExchange(t, server)
	cfg := exchangeConfig(t, "valid", client, server)
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp4", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Write([]byte{0, 0, 0, 2, 'a'})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("server blocked after the client closed its connection")
	}
}

func TestStartRejectsLoopback(t *testing.T) {
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback == 0 {
			continue
		}
		reject := func(string, []byte) ([]byte, error) { return nil, ErrRejected }
		_, err := Start(t.Context(), iface.Name, key(t), "alice", "docs", reject)
		if err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Fatalf("unexpected loopback validation: %v", err)
		}
		return
	}
	t.Skip("no loopback interface")
}

// Use only the explicitly selected test LAN. A server awaiting an application
// response lets us close the client mid-exchange without timing assumptions.
func TestLANClientShutdown(t *testing.T) {
	iface := os.Getenv("LANA2A_TEST_INTERFACE")
	if iface == "" {
		t.Skip("set LANA2A_TEST_INTERFACE to test live session shutdown")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	clientKey := key(t)
	clientID := ID(clientKey.Public().(ed25519.PublicKey))
	received := make(chan struct{}, 1)
	server, err := Start(ctx, iface, key(t), "bob", "docs", func(id string, _ []byte) ([]byte, error) {
		if id != clientID {
			return nil, ErrRejected
		}
		received <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	client, err := Start(ctx, iface, clientKey, "alice", "web", func(string, []byte) ([]byte, error) {
		return nil, ErrRejected
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	stale := server.self
	stale.Project = "other"
	if _, err := client.Do(ctx, stale, nil); err == nil || !strings.Contains(err.Error(), "handshake") {
		t.Fatalf("wrong project should fail during the TLS handshake: %v", err)
	}
	expired, stop := context.WithCancel(ctx)
	stop()
	if _, err := client.Do(expired, server.self, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected canceled dial result: %v", err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := client.Do(ctx, server.self, []byte("request"))
		result <- err
	}()
	select {
	case <-received:
	case err := <-result:
		t.Fatalf("exchange returned before the server handled the request: %v", err)
	case <-ctx.Done():
		t.Fatal("server never received the request")
	}
	client.Close()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("exchange succeeded after the client closed")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("client shutdown did not interrupt the pending response")
	}
}

// Simulate a connection arriving from outside the configured subnet with
// loopback-only sockets. Rejection must happen before any TLS traffic.
func TestListenerRejectsOffSubnetConnection(t *testing.T) {
	server := testNode(t, "bob", "")
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server.cancel, server.done = cancel, ctx.Done()
	server.listener, server.discovery = listener, ipv4.NewPacketConn(udp)
	server.wg.Go(func() { server.serve(ctx) })
	defer server.Close()

	conn, err := net.DialTimeout("tcp4", listener.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("expected immediate rejection, got %d bytes and %v", n, err)
	}
}
