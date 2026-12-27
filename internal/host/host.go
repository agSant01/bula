package host

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gsantiago/bula/internal/auth"
	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/p2p"
	"github.com/gsantiago/bula/internal/qr"
	"github.com/gsantiago/bula/internal/share"
	"github.com/gsantiago/bula/internal/tunnel"
	"github.com/gsantiago/bula/internal/tunnel/cloudflare"
	"github.com/gsantiago/bula/internal/tunnel/ngrok"
	"github.com/gsantiago/bula/internal/wormhole"
	"github.com/gsantiago/bula/web"
)

// Options starts a share session.
type Options struct {
	Paths     config.Paths
	Config    config.File
	Files     []string
	Snapshot  bool
	LocalOnly bool
	Mode      auth.Mode // PhoneJoin when empty
	Identity  *bcrypto.Identity
}

// ErrTunnel wraps failures to publish the origin through a tunnel.
var ErrTunnel = errors.New("tunnel")

// Reach is who can open the browser link.
type Reach string

const (
	ReachTunnel   Reach = "tunnel"   // anyone, through cloudflared
	ReachNgrok    Reach = "ngrok"    // anyone, through the user's ngrok
	ReachWormhole Reach = "wormhole" // one native Bula, through a transit splice
	ReachLAN      Reach = "lan"      // devices on the local network
	ReachDevice   Reach = "device"   // this computer only
)

// Label is the name people see.
func (r Reach) Label() string {
	switch r {
	case ReachTunnel:
		return "cloudflared, from any network"
	case ReachNgrok:
		return "ngrok, from any network. ngrok http terminates TLS (not passthrough, not CNSA 2.0)"
	case ReachWormhole:
		return "Magic Wormhole (Bula to Bula). The other computer must run Bula, not a phone browser. One peer. Live files"
	case ReachLAN:
		return "this Wi-Fi only"
	default:
		return "this computer only, because no local network was found"
	}
}

// lanPort is easier to type than a random port. Another share may hold it.
const lanPort = 8443

// Session is a live share.
type Session struct {
	Mode    auth.Mode
	Address string // to type on another device
	Link    string // the address with the words or the token, for a QR code
	QRSVG   string
	Reach   Reach

	Instance    string // this computer, two words and four digits
	Fingerprint string // SHA-384 of this computer's ML-DSA-87 public key
	Words       string // PhoneJoin
	Token       string // TokenHandoff
	Passphrase  string // TokenHandoff, never in Link, QRSVG, or Token

	guard       *auth.Guard
	catalog     *share.Catalog
	snapshotDir string
	httpSrv     *http.Server
	origin      *share.Server
	p2p         *p2p.Server
	chat        *share.Chat
	tun         tunnel.Tunnel
	ctx         context.Context
	cancel      context.CancelFunc
}

// Device is one connected recipient, plus the TLS hop they last used.
type Device struct {
	auth.Peer
	Connection bcrypto.Connection `json:"connection"`
}

// State is the part of a share that changes while it is live.
type State struct {
	PIN        string
	Locked     bool
	Devices    []Device // devices listening now, oldest first
	Files      []share.Entry
	Connection bcrypto.Connection
}

// Start opens a share over P2P and the browser origin. It may hold no files yet.
func Start(ctx context.Context, opts Options) (_ *Session, err error) {
	if err := opts.Paths.Ensure(); err != nil {
		return nil, err
	}
	instance, err := auth.LoadOrCreateInstance(opts.Paths.Data)
	if err != nil {
		return nil, err
	}
	identity := opts.Identity
	if identity == nil {
		identity, err = bcrypto.LoadNamedIdentity(opts.Paths.Data, instance)
		if err != nil {
			return nil, err
		}
	}
	if identity.Name == "" {
		identity.Name = instance
	}
	browserCert, err := bcrypto.LoadOrCreateBrowserCert(opts.Paths.Data)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithCancel(ctx)
	s := &Session{ctx: runCtx, cancel: cancel, Instance: instance, Fingerprint: identity.Fingerprint()}
	defer func() {
		if err != nil {
			s.Stop()
		}
	}()

	if opts.Snapshot {
		s.snapshotDir = filepath.Join(opts.Paths.Cache, fmt.Sprintf("snapshot-%d", time.Now().UnixNano()))
	}
	s.catalog = share.NewCatalog(s.snapshotDir)
	if err := s.catalog.Add(opts.Files); err != nil {
		return nil, err
	}
	s.Mode = cmp.Or(opts.Mode, auth.PhoneJoin)
	s.guard, err = auth.NewGuard(s.Mode)
	if err != nil {
		return nil, err
	}

	s.chat = share.NewChat()
	s.p2p, err = p2p.Listen(s.catalog, s.guard, identity, s.Instance, s.chat, p2pBind(opts.Config.Network))
	if err != nil {
		return nil, err
	}
	go func() { _ = s.p2p.Serve(runCtx) }()

	useTunnel := !opts.LocalOnly && (opts.Config.Provider == config.ProviderCloudflare || opts.Config.Provider == config.ProviderNgrok)
	useWormhole := !opts.LocalOnly && opts.Config.Provider == config.ProviderWormhole
	ln, err := listenOrigin(!useTunnel, opts.Config.Network)
	if err != nil {
		return nil, err
	}
	peer, err := json.Marshal(p2p.Peer{
		Addrs:               localAddrs(s.p2p.Addr()),
		TCP:                 localAddrs(ln.Addr()),
		Fingerprint:         identity.Fingerprint(),
		PreviousFingerprint: identity.PreviousFingerprint(),
		ID:                  identity.Name,
	})
	if err != nil {
		return nil, err
	}
	origin := share.NewServer(s.catalog, s.guard, web.FS, peer, s.Instance, s.chat)
	origin.SetHostIdentity(identity.Fingerprint(), identity.Name)
	origin.SetOriginCert(browserCert)
	if opts.Config.Provider == config.ProviderNgrok && useTunnel {
		origin.SetEdge("ngrok", true)
	}
	if opts.Config.Provider == config.ProviderCloudflare && useTunnel {
		origin.SetEdge("cloudflare", true)
	}
	s.origin = origin
	s.httpSrv = share.ServeHTTPS(ln, bcrypto.OriginTLSConfig(browserCert, []string{p2p.ALPN, p2p.LegacyALPN}, identity.TLSCertificates()...), origin.Handler())

	s.Address = "https://" + ln.Addr().String()
	s.Reach = localReach(ln)
	if useTunnel {
		s.tun, err = openTunnel(opts.Config, opts.Paths.TunnelYAML())
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrTunnel, err)
		}
		if err := s.tun.Start(runCtx, s.Address); err != nil {
			if errors.Is(err, cloudflare.ErrHostname) || errors.Is(err, ngrok.ErrNotInstalled) {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %w", ErrTunnel, err)
		}
		s.Address = strings.TrimRight(s.tun.PublicURL(), "/")
		s.Reach = ReachTunnel
		if opts.Config.Provider == config.ProviderNgrok {
			s.Reach = ReachNgrok
		}
	}

	s.Words = s.guard.Words()
	if s.Mode == auth.TokenHandoff {
		s.Token = s.guard.Token(strings.TrimPrefix(s.Address, "https://")).Encode()
		s.Passphrase = s.guard.Passphrase()
	}
	if useWormhole {
		s.Reach = ReachWormhole
		go func() {
			_ = wormhole.Host(runCtx, opts.Config.Providers.Wormhole.Helper, s.guard.Phrase(), identity, share.UnauthenticatedHop(origin.Handler()), func() bool {
				return len(s.guard.Status().Devices) > 0
			})
		}()
		return s, nil
	}
	s.Link = s.Address + "/#" + s.Words
	if s.Mode == auth.TokenHandoff {
		s.Link = s.Address + "/#" + s.Token
	}
	s.QRSVG, err = qr.SVG(s.Link)
	return s, err
}

// Add shares more files. Connected devices see them at once.
func (s *Session) Add(files []string) error { return s.catalog.Add(files) }

// Remove stops sharing one file.
func (s *Session) Remove(id string) { s.catalog.Remove(id) }

// NewPIN replaces the PIN, lifts a lock, and signs off connected devices.
func (s *Session) NewPIN() error { return s.guard.NewPIN() }

// DisconnectDevice signs off one connected device.
func (s *Session) DisconnectDevice(id string) error {
	if !s.guard.SignOffDevice(id) {
		return errors.New("that device is not connected")
	}
	return nil
}

// State returns what is true right now.
func (s *Session) State() State {
	st := s.guard.Status()
	devices := make([]Device, 0, len(st.Devices))
	for _, peer := range st.Devices {
		d := Device{Peer: peer}
		if s.origin != nil {
			if hop, ok := s.origin.DeviceConnection(peer.ID); ok {
				d.Connection = hop
			}
		}
		devices = append(devices, d)
	}
	state := State{PIN: st.PIN, Locked: st.Locked, Devices: devices, Files: s.catalog.List().Files}
	if s.origin != nil {
		state.Connection = s.origin.OriginConnection()
	}
	return state
}

// Chat is every private thread as the sender sees it.
func (s *Session) Chat() share.ChatInbox { return s.chat.Inbox() }

// WaitChat holds until the inbox differs from after.
func (s *Session) WaitChat(ctx context.Context, after uint64) share.ChatInbox {
	if ctx == nil {
		ctx = s.ctx
	}
	return s.chat.WaitInbox(ctx, after)
}

// Say posts a message from the sender into one recipient's thread.
func (s *Session) Say(peer, text string) error { return s.chat.Post(peer, true, text) }

// Stop ends the share.
func (s *Session) Stop() {
	s.cancel()
	if s.tun != nil {
		_ = s.tun.Stop()
	}
	if s.p2p != nil {
		_ = s.p2p.Close()
	}
	if s.httpSrv != nil {
		_ = s.httpSrv.Close()
	}
	if s.snapshotDir != "" {
		_ = os.RemoveAll(s.snapshotDir)
	}
}

func listenOrigin(localOnly bool, netcfg config.Network) (net.Listener, error) {
	ip := originIP(localOnly, netcfg)
	port := netcfg.Port
	if localOnly && port == 0 {
		if ln, err := share.Listen(ip, lanPort); err == nil {
			return ln, nil
		}
	}
	return share.Listen(ip, port)
}

func p2pBind(netcfg config.Network) string {
	ip := "0.0.0.0"
	if got := interfaceIP(netcfg.Interface); got != "" {
		ip = got
	}
	return net.JoinHostPort(ip, strconv.Itoa(netcfg.Port))
}

func localReach(ln net.Listener) Reach {
	if ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		return ReachDevice
	}
	return ReachLAN
}

func openTunnel(cfg config.File, ingressFile string) (tunnel.Tunnel, error) {
	reg := tunnel.NewRegistry()
	cf := cfg.Providers.Cloudflare
	reg.Register(config.ProviderCloudflare, func() (tunnel.Tunnel, error) {
		return cloudflare.New(cloudflare.Config{
			Mode:        cf.Mode,
			Name:        cf.Name,
			Hostname:    cf.Hostname,
			Binary:      cf.Binary,
			IngressFile: ingressFile,
		}), nil
	})
	ng := cfg.Providers.Ngrok
	reg.Register(config.ProviderNgrok, func() (tunnel.Tunnel, error) {
		return ngrok.New(ngrok.Config{Binary: ng.Binary, Domain: ng.Domain}), nil
	})
	return reg.Open(cfg.Provider)
}

func localAddrs(addr net.Addr) []string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return []string{addr.String()}
	}
	out := []string{net.JoinHostPort("127.0.0.1", port)}
	if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
		return append(out, net.JoinHostPort(host, port))
	}
	ifaces, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		ipnet, ok := iface.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
			continue
		}
		out = append(out, net.JoinHostPort(ipnet.IP.String(), port))
	}
	return out
}
