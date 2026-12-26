package lan

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"time"

	"golang.org/x/net/ipv4"
)

const (
	announceInterval = 3 * time.Second
	peerLifetime     = 4 * announceInterval
	maxPeers         = 512
	maxDatagram      = 1024
)

var group = net.UDPAddr{IP: net.IPv4(239, 255, 76, 65), Port: 48620}

// A signature binds the announced metadata to a key. It cannot establish
// trust in the owner of that key. The TCP handshake verifies possession again.
type announcement struct {
	Protocol    string
	Certificate []byte
	Name        string
	Project     string
	Addr        string
	Unix        int64
}

const protocol = "lana2a/1"

func multicast(ifi *net.Interface) (*ipv4.PacketConn, error) {
	conn, err := net.ListenMulticastUDP("udp4", ifi, &group)
	if err != nil {
		return nil, err
	}
	p := ipv4.NewPacketConn(conn)
	if err = p.SetMulticastTTL(1); err == nil {
		// Other sessions on the same computer also need announcements.
		err = p.SetMulticastLoopback(true)
	}
	if err == nil && runtime.GOOS != "windows" {
		// Linux may deliver datagrams for groups joined on other devices
		// to a wildcard listener. Check the ingress interface explicitly.
		err = p.SetControlMessage(ipv4.FlagInterface|ipv4.FlagDst, true)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return p, nil
}

func (n *Node) beacon(now time.Time) []byte {
	a := announcement{protocol, n.cert.Certificate[0], n.self.Name, n.self.Project, n.self.Addr, now.Unix()}
	body, _ := json.Marshal(a)
	return append(ed25519.Sign(n.key, body), body...)
}

func (n *Node) advertise() {
	t := time.NewTicker(announceInterval)
	defer t.Stop()
	for {
		packet := n.beacon(time.Now())
		_, _ = n.discovery.WriteTo(packet, nil, &group)
		select {
		case <-n.done:
			return
		case <-t.C:
		}
	}
}

func (n *Node) receive(ctx context.Context) {
	p := n.discovery
	buf := make([]byte, maxDatagram+1)
	for {
		size, cm, from, err := p.ReadFrom(buf)
		if err != nil {
			// Windows can return a socket error on an oversized datagram.
			if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				return
			}
			continue
		}
		if runtime.GOOS != "windows" && (cm == nil || cm.IfIndex != n.ifIndex || !cm.Dst.Equal(group.IP)) {
			continue
		}
		n.observe(buf[:size], from.(*net.UDPAddr).AddrPort().Addr().Unmap(), time.Now())
	}
}

func (n *Node) observe(packet []byte, source netip.Addr, now time.Time) {
	if !n.onLAN(source) || len(packet) <= ed25519.SignatureSize || len(packet) > maxDatagram {
		return
	}
	body := packet[ed25519.SignatureSize:]
	var a announcement
	if json.Unmarshal(body, &a) != nil || a.Protocol != protocol || a.Addr == n.self.Addr ||
		!label.MatchString(a.Name) || !label.MatchString(a.Project) {
		return
	}
	addr, err := netip.ParseAddrPort(a.Addr)
	if err != nil || addr.Addr() != source || addr.Port() == 0 {
		return
	}
	cert, err := x509.ParseCertificate(a.Certificate)
	if err != nil {
		return
	}
	key, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok {
		return
	}
	// Permit modest host clock skew while limiting replay of stale routes.
	if a.Unix < now.Unix()-120 || a.Unix > now.Unix()+120 || !ed25519.Verify(key, body, packet[:ed25519.SignatureSize]) {
		return
	}
	n.remember(Peer{ID(key), a.Name, a.Project, a.Addr, string(a.Certificate)}, now)
}

func (n *Node) remember(peer Peer, now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.peers) >= maxPeers {
		n.expire(now)
		if _, known := n.peers[peer]; !known && len(n.peers) >= maxPeers {
			return
		}
	}
	n.peers[peer] = now.Add(peerLifetime)
}

func (n *Node) expire(now time.Time) {
	for p, until := range n.peers {
		if !until.After(now) {
			delete(n.peers, p)
		}
	}
}
