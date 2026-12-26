// Package lan connects sessions directly on one IPv4 LAN. Discovery advertises
// public routing information only. A discovered identity is not a trusted peer.
package lan

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"sync"
	"time"

	"golang.org/x/net/ipv4"
)

var label = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)

// Peer is an untrusted routing hint. Only use a verified ID to address
// requests containing private information. Addr must be a numeric IPv4:port.
type Peer struct {
	ID, Name, Project, Addr string
	certificate             string // DER from the signed beacon, excluded from JSON.
}

// ID is the lowercase SHA-256 fingerprint of a raw Ed25519 public key.
func ID(key ed25519.PublicKey) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:])
}

type Node struct {
	done      <-chan struct{}
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	stop      sync.Once
	prefix    netip.Prefix // retains the host address as well as the subnet mask
	ifIndex   int
	listener  *net.TCPListener
	discovery *ipv4.PacketConn
	key       ed25519.PrivateKey
	cert      tls.Certificate
	self      Peer
	handler   func(string, []byte) ([]byte, error)

	mu    sync.Mutex
	peers map[Peer]time.Time
}

// Start serves one project. The handler is called concurrently, including
// for unpaired peers. It must authorize the authenticated ID before handling
// protected requests and return promptly without waiting for user input.
func Start(ctx context.Context, iface string, key ed25519.PrivateKey, name, project string, handler func(peerID string, data []byte) ([]byte, error)) (*Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !label.MatchString(name) || !label.MatchString(project) {
		return nil, errors.New("LAN name and project must each be 1-40 characters from A-Z, a-z, 0-9, '.', '_' or '-'")
	}
	if handler == nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("LAN requires an Ed25519 private key and a handler")
	}
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, fmt.Errorf("select the name of a private LAN interface: %w", err)
	}
	prefix, err := localPrefix(ifi)
	if err != nil {
		return nil, err
	}
	cert, err := certificate(key)
	if err != nil {
		return nil, err
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: prefix.Addr().AsSlice()})
	if err != nil {
		return nil, fmt.Errorf("LAN TCP listener: %w", err)
	}
	udp, err := multicast(ifi)
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("LAN multicast: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	n := &Node{
		done: ctx.Done(), cancel: cancel, ifIndex: ifi.Index, prefix: prefix, listener: listener, discovery: udp,
		key: key, cert: cert, handler: handler, peers: make(map[Peer]time.Time),
		self: Peer{ID: ID(key.Public().(ed25519.PublicKey)), Name: name, Project: project, Addr: listener.Addr().String(), certificate: string(cert.Certificate[0])},
	}
	n.wg.Go(func() { n.serve(ctx) })
	n.wg.Go(func() { n.receive(ctx) })
	n.wg.Go(n.advertise)
	context.AfterFunc(ctx, n.shutdown)
	return n, nil
}

func localPrefix(ifi *net.Interface) (netip.Prefix, error) {
	if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 ||
		ifi.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
		return netip.Prefix{}, fmt.Errorf("interface %q must be up and multicast capable, excluding loopback and point-to-point", ifi.Name)
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return netip.Prefix{}, err
	}
	return selectPrefix(ifi.Name, addrs)
}

func selectPrefix(name string, addrs []net.Addr) (netip.Prefix, error) {
	var prefix netip.Prefix
	for _, addr := range addrs {
		candidate, err := netip.ParsePrefix(addr.String())
		if err != nil || !candidate.Addr().Is4() {
			continue
		}
		if prefix.IsValid() || !privateSubnet(candidate) {
			return netip.Prefix{}, fmt.Errorf("interface %q must have one IPv4 address on an RFC1918 subnet", name)
		}
		prefix = candidate
	}
	if !prefix.IsValid() {
		return netip.Prefix{}, fmt.Errorf("interface %q has no private IPv4 address", name)
	}
	return prefix, nil
}

// Check the entire configured network. For example 10.1.2.3/7 has a
// private base address but its prefix also includes public addresses.
func privateSubnet(p netip.Prefix) bool {
	if !p.IsValid() || !p.Addr().Is4() {
		return false
	}
	first := p.Masked().Addr()
	last := first.As4()
	for i, mask := range net.CIDRMask(p.Bits(), 32) {
		last[i] |= ^mask
	}
	return first.IsPrivate() && netip.AddrFrom4(last).IsPrivate()
}

func (n *Node) onLAN(addr netip.Addr) bool {
	return addr.Is4() && addr.IsPrivate() && n.prefix.Contains(addr)
}

func (n *Node) shutdown() {
	n.stop.Do(func() {
		n.cancel()
		n.listener.Close()
		n.discovery.Close()
	})
}

// Close stops discovery and waits for all incoming handlers to return.
func (n *Node) Close() error {
	n.shutdown()
	n.wg.Wait()
	return nil
}

// Peers returns the currently visible sessions. Different projects may
// belong to the same identity. Names need not be unique.
func (n *Node) Peers() []Peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.expire(time.Now())
	out := make([]Peer, 0, len(n.peers))
	for p := range n.peers {
		out = append(out, p)
	}
	slices.SortFunc(out, comparePeers)
	return out
}

func comparePeers(a, b Peer) int {
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Project, b.Project), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Addr, b.Addr))
}
