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

// Configuration for one connection. There is no DNS name or CA. The project
// goes in ALPN so that a stale port cannot deliver to another project sharing
// this device's key. The TLS 1.3 handshake proves possession of the key.
func (n *Node) tlsConfig(project, expectedID string) *tls.Config {
	alpn := protocol + "/" + project
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{n.cert},
		NextProtos:             []string{alpn},
		SessionTicketsDisabled: true,
		ClientAuth:             tls.RequireAnyClientCert,
		InsecureSkipVerify:     true, // Custom raw-key pin in VerifyConnection replaces DNS/PKI.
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

func (n *Node) serve() {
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
				stop := context.AfterFunc(n.ctx, func() { conn.Close() })
				defer stop()
				n.handle(conn, config)
			})
		default:
			conn.Close()
		}
	}
}

func (n *Node) handle(conn *net.TCPConn, config *tls.Config) {
	if ipv4.NewConn(conn).SetTTL(1) != nil || conn.SetDeadline(time.Now().Add(exchangeTimeout)) != nil {
		return
	}
	stream := tls.Server(conn, config)
	if stream.HandshakeContext(n.ctx) != nil {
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

// Do exchanges a single message with the expected peer. Only the numeric
// address is dialed. No proxy, URL, or resolver configuration is consulted.
func (n *Node) Do(ctx context.Context, peer Peer, data []byte) ([]byte, error) {
	if err := n.ctx.Err(); err != nil {
		return nil, err
	}
	endpoint, err := netip.ParseAddrPort(peer.Addr)
	if err != nil || endpoint.Port() == 0 || !n.onLAN(endpoint.Addr()) {
		return nil, errors.New("peer outside selected private IPv4 LAN")
	}
	if len(peer.ID) != 64 || !label.MatchString(peer.Project) {
		return nil, errors.New("expected peer ID and project are required")
	}
	if _, err := hex.DecodeString(peer.ID); err != nil {
		return nil, errors.New("invalid peer ID")
	}
	if len(data) > maxSize {
		return nil, errors.New("LAN request exceeds 2 MiB")
	}

	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	stop := context.AfterFunc(n.ctx, cancel)
	defer stop()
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
	stream := tls.Client(conn, n.tlsConfig(peer.Project, peer.ID))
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
