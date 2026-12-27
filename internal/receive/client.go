// Package receive opens another Bula's share with its address, words, and
// PIN, or with its token and passphrase.
package receive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"github.com/gsantiago/bula/internal/auth"
	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/p2p"
	"github.com/gsantiago/bula/internal/share"
	"github.com/gsantiago/bula/internal/wormhole"
)

type source interface {
	List(ctx context.Context, after uint64) (share.List, error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	Chat(ctx context.Context, after uint64) (share.ChatLog, error)
	Say(ctx context.Context, text string) error
	Close()
}

// Client is an open share. It uses a direct connection while there is one, and
// the web address otherwise.
type Client struct {
	web  *origin
	info share.Device

	mu         sync.Mutex
	direct     *p2p.Client
	directHTTP *origin
}

// Connect signs in at the web address, then tries to connect directly to the
// addresses that the share sealed for us.
func Connect(ctx context.Context, paths config.Paths, login Login) (*Client, error) {
	if err := paths.Ensure(); err != nil {
		return nil, err
	}
	instance, err := auth.LoadOrCreateInstance(paths.Data)
	if err != nil {
		return nil, err
	}
	identity, err := bcrypto.LoadNamedIdentity(paths.Data, instance)
	if err != nil {
		return nil, err
	}
	web, err := openOrigin(ctx, paths, login, identity)
	if err != nil {
		return nil, err
	}
	var peer p2p.Peer
	var device share.Device
	err = web.getJSON(ctx, "/peer", share.ItemPeer, &peer)
	if err == nil {
		err = web.getJSON(ctx, "/device", share.ItemDevice, &device)
	}
	if err != nil {
		web.signOff()
		web.Close()
		return nil, err
	}
	if err := web.pinSender(peer.Pins()...); err != nil {
		web.signOff()
		web.Close()
		return nil, err
	}
	c := &Client{web: web, info: device}
	if conn, err := p2p.DialTLS(ctx, peer, identity); err == nil {
		rt, err := wormhole.ClientTransport(conn)
		if err != nil {
			conn.Close()
		} else {
			c.directHTTP = &origin{
				base:    "https://bula.local",
				http:    &http.Client{Transport: rt},
				session: web.session,
				seq:     web.seq,
				phrase:  web.phrase,
				salt:    web.salt,
				fileKey: web.fileKey,
				peerTLS: conn,
			}
		}
	}
	if c.directHTTP == nil {
		if direct, err := p2p.Dial(ctx, peer, web.session, identity); err == nil {
			c.direct = direct
		}
	}
	return c, nil
}

func openOrigin(ctx context.Context, paths config.Paths, login Login, identity *bcrypto.Identity) (*origin, error) {
	if login.base != nil && !login.onLAN() {
		return signIn(ctx, login, nil)
	}
	if login.base != nil {
		web, err := signIn(ctx, login, nil)
		if err == nil || !shareUnreachable(err) {
			return web, err
		}
	}
	cfg, err := config.Load(paths)
	if err != nil {
		cfg = config.Default()
	}
	tlsConn, rt, err := wormhole.Dial(ctx, cfg.Providers.Wormhole.Helper, login.phrase, identity)
	if err != nil {
		if login.base != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		return nil, err
	}
	web, err := signIn(ctx, login, rt)
	if err != nil {
		tlsConn.Close()
		return nil, err
	}
	web.peerTLS = tlsConn
	return web, nil
}

func shareUnreachable(err error) bool {
	return errors.Is(err, ErrUnreachable) || errors.Is(err, context.DeadlineExceeded)
}

// Direct reports whether files come straight from the other computer.
func (c *Client) Direct() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.direct != nil || c.directHTTP != nil
}

// Connection describes the hop this client is using.
func (c *Client) Connection() bcrypto.Connection {
	c.mu.Lock()
	directHTTP := c.directHTTP
	direct := c.direct
	web := c.web
	c.mu.Unlock()
	if directHTTP != nil && directHTTP.peerTLS != nil {
		return bcrypto.Describe(directHTTP.peerTLS.ConnectionState(), bcrypto.ProfileP2P)
	}
	if direct != nil {
		return bcrypto.Describe(direct.TLSState(), bcrypto.ProfileP2P).MarkQUICInitial()
	}
	if web != nil && web.peerTLS != nil {
		return bcrypto.Describe(web.peerTLS.ConnectionState(), bcrypto.ProfileP2P)
	}
	if web != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if info, err := web.connection(ctx); err == nil {
			return info
		}
	}
	return bcrypto.Connection{
		Profile: string(bcrypto.ProfileBrowser),
		Note:    "connected through the web origin (browser-hybrid TLS)",
	}
}

// Device is the ID of this computer in the share. The sender sees it too.
func (c *Client) Device() string { return c.info.ID }

// Info is this device's ID, the sender's ID, and this device's address.
func (c *Client) Info() share.Device { return c.info }

// Close signs off and leaves the share.
func (c *Client) Close() {
	c.dropDirect()
	c.web.signOff()
	c.web.Close()
}

func (c *Client) source() source {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.directHTTP != nil {
		return c.directHTTP
	}
	if c.direct != nil {
		return c.direct
	}
	return c.web
}

func (c *Client) dropDirect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.directHTTP != nil {
		c.web.seq = c.directHTTP.seq
		c.directHTTP.Close()
		c.directHTTP = nil
	}
	if c.direct != nil {
		c.direct.Close()
		c.direct = nil
	}
}

// Wait returns the file list once it differs from revision after, or unchanged
// after a while. A lost direct connection falls back to the web address.
func (c *Client) Wait(ctx context.Context, after uint64) (share.List, error) {
	list, err := c.source().List(ctx, after)
	if err == nil || ctx.Err() != nil || !c.Direct() {
		return list, err
	}
	c.dropDirect()
	return c.web.List(ctx, after)
}

// WaitChat returns the chat once it differs from revision after.
func (c *Client) WaitChat(ctx context.Context, after uint64) (share.ChatLog, error) {
	log, err := c.source().Chat(ctx, after)
	if err == nil || ctx.Err() != nil || !c.Direct() {
		return log, err
	}
	c.dropDirect()
	return c.web.Chat(ctx, after)
}

// Say posts a message from this device.
func (c *Client) Say(ctx context.Context, text string) error {
	err := c.source().Say(ctx, text)
	if err == nil || ctx.Err() != nil || !c.Direct() {
		return err
	}
	c.dropDirect()
	return c.web.Say(ctx, text)
}

// Save downloads a file into dir and returns the name it got. It never
// replaces a file, and a name from the share cannot lead outside dir.
func (c *Client) Save(ctx context.Context, file share.Entry, dir string, onBytes func(int)) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	want := filepath.FromSlash(file.Name)
	if err := root.MkdirAll(filepath.Dir(want), 0o700); err != nil {
		return "", err
	}
	part := filepath.Join(filepath.Dir(want), "."+file.ID+".part")
	if err := c.fetch(ctx, root, part, file.ID, onBytes); err != nil {
		_ = root.Remove(part)
		return "", err
	}
	name := path.Join(path.Dir(file.Name), share.NumberedName(path.Base(file.Name), func(base string) bool {
		_, err := root.Lstat(filepath.Join(filepath.Dir(want), base))
		return err == nil
	}))
	return name, root.Rename(part, filepath.FromSlash(name))
}

func (c *Client) fetch(ctx context.Context, root *os.Root, part, id string, onBytes func(int)) error {
	body, err := c.source().Open(ctx, id)
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := root.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := bcrypto.Open(countWriter{out, onBytes}, body, c.web.fileKey, id); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type countWriter struct {
	w       io.Writer
	onBytes func(int)
}

func (c countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.onBytes(n)
	return n, err
}
