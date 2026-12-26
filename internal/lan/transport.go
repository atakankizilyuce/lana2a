package lan

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/ipv4"
)

const (
	peerName               = "peer.lana2a.invalid"
	maxSize                = 2 << 20
	maxConnections         = 16
	exchangeTimeout        = 10 * time.Second
	rejectionCode   uint32 = 0xffffffff
)

// ErrRejected hides the handler's local failure details from remote clients.
var ErrRejected = errors.New("peer rejected request")

func certificate(key ed25519.PrivateKey) (tls.Certificate, error) {
	now := time.Now()
	template := &x509.Certificate{
		DNSNames:    []string{peerName},
		NotBefore:   now.Add(-5 * time.Minute),
		NotAfter:    now.AddDate(1, 0, 0),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

// Only the signed beacon's certificate may establish a server chain. The
// reserved name is checked by TLS and never resolved. VerifyConnection also
// checks the pinned Ed25519 identity, independently of chain validation.
func (n *Node) clientConfig(peer Peer) (*tls.Config, error) {
	cert, err := x509.ParseCertificate([]byte(peer.certificate))
	if err != nil {
		return nil, fmt.Errorf("invalid peer certificate: %w", err)
	}
	key, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || ID(key) != peer.ID {
		return nil, errors.New("unrecognized server key")
	}
	cfg := n.tlsConfig(peer.Project, peer.ID)
	cfg.RootCAs = x509.NewCertPool()
	cfg.RootCAs.AddCert(cert)
	cfg.ServerName = peerName
	return cfg, nil
}

// Bind the project to ALPN so a stale port cannot deliver to another project
// sharing this device's key. TLS 1.3 proves possession of the key.
func (n *Node) tlsConfig(project, expectedID string) *tls.Config {
	alpn := protocol + "/" + project
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{n.cert},
		NextProtos:             []string{alpn},
		SessionTicketsDisabled: true,
		ClientAuth:             tls.RequireAnyClientCert,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) != 1 || s.NegotiatedProtocol != alpn {
				return errors.New("missing peer identity or wrong project")
			}
			cert := s.PeerCertificates[0]
			key, ok := cert.PublicKey.(ed25519.PublicKey)
			now := time.Now()
			if !ok || now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
				return errors.New("invalid LAN identity certificate")
			}
			if expectedID != "" && ID(key) != expectedID {
				return errors.New("peer identity mismatch")
			}
			return cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature)
		},
	}
}

func (n *Node) serve(ctx context.Context) {
	config := n.tlsConfig(n.self.Project, "")
	slots := make(chan struct{}, maxConnections)
	for {
		conn, err := n.listener.AcceptTCP()
		if err != nil {
			n.shutdown()
			return
		}
		if !n.onLAN(conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()) {
			conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			n.wg.Go(func() {
				defer func() { <-slots }()
				defer conn.Close()
				stop := context.AfterFunc(ctx, func() { conn.Close() })
				defer stop()
				n.handle(ctx, conn, config)
			})
		default:
			conn.Close()
		}
	}
}

func (n *Node) handle(ctx context.Context, conn *net.TCPConn, config *tls.Config) {
	if ipv4.NewConn(conn).SetTTL(1) != nil || conn.SetDeadline(time.Now().Add(exchangeTimeout)) != nil {
		return
	}
	stream := tls.Server(conn, config)
	if stream.HandshakeContext(ctx) != nil {
		return
	}
	defer stream.Close()
	request, err := readFrame(stream)
	if err != nil {
		return
	}
	key := stream.ConnectionState().PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	response, err := n.handler(ID(key), request)
	if err != nil || len(response) > maxSize {
		_ = binary.Write(stream, binary.BigEndian, rejectionCode)
		return
	}
	_ = writeFrame(stream, response)
}

func (n *Node) destination(peer Peer) (netip.AddrPort, error) {
	endpoint, err := netip.ParseAddrPort(peer.Addr)
	if err != nil || endpoint.Port() == 0 || !n.onLAN(endpoint.Addr()) {
		return netip.AddrPort{}, errors.New("peer outside selected private IPv4 LAN")
	}
	if len(peer.ID) != 64 || !label.MatchString(peer.Project) {
		return netip.AddrPort{}, errors.New("expected peer ID and project are required")
	}
	if _, err := hex.DecodeString(peer.ID); err != nil {
		return netip.AddrPort{}, errors.New("invalid peer ID")
	}
	return endpoint, nil
}

// Do exchanges a single message with the expected peer. Only the numeric
// address is dialed. No proxy, URL, or resolver configuration is consulted.
func (n *Node) Do(ctx context.Context, peer Peer, data []byte) ([]byte, error) {
	select {
	case <-n.done:
		return nil, context.Canceled
	default:
	}
	endpoint, err := n.destination(peer)
	if err != nil {
		return nil, err
	}
	if len(data) > maxSize {
		return nil, errors.New("LAN request exceeds 2 MiB")
	}

	cfg, err := n.clientConfig(peer)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	go func() {
		select {
		case <-n.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: n.prefix.Addr().AsSlice()}}
	conn, err := dialer.DialContext(ctx, "tcp4", endpoint.String())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	interrupt := context.AfterFunc(ctx, func() { conn.Close() })
	defer interrupt()
	if err := ipv4.NewConn(conn).SetTTL(1); err != nil {
		return nil, err
	}
	stream := tls.Client(conn, cfg)
	if err := stream.HandshakeContext(ctx); err != nil {
		return nil, fmt.Errorf("LAN handshake: %w", err)
	}
	defer stream.Close()
	if err := writeFrame(stream, data); err != nil {
		return nil, err
	}
	return readFrame(stream)
}

func writeFrame(w io.Writer, data []byte) error {
	if err := binary.Write(w, binary.BigEndian, uint32(len(data))); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func readFrame(r io.Reader) ([]byte, error) {
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if size == rejectionCode {
		return nil, ErrRejected
	}
	if size > maxSize {
		return nil, errors.New("LAN frame exceeds 2 MiB")
	}
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	return data, err
}
