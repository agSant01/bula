package p2p

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/quic-go/quic-go"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
	"github.com/gsantiago/bulla/internal/share"
)

const dialTimeout = 4 * time.Second

// Client is a signed-in direct connection to another Bulla.
type Client struct {
	conn *quic.Conn
}

// Dial tries every address at once and keeps the first that answers with the
// expected identity.
func Dial(ctx context.Context, peer Peer, session string, identity *bcrypto.Identity) (*Client, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	type result struct {
		client *Client
		err    error
	}
	results := make(chan result)
	won := make(chan struct{})
	defer close(won)
	for _, addr := range peer.Addrs {
		go func() {
			client, err := dialAddr(ctx, addr, peer.Pins(), session, identity)
			select {
			case results <- result{client, err}:
			case <-won:
				if client != nil {
					client.Close()
				}
			}
		}()
	}
	last := errors.New("no direct addresses")
	for range peer.Addrs {
		r := <-results
		if r.err == nil {
			return r.client, nil
		}
		last = r.err
	}
	return nil, last
}

func dialAddr(ctx context.Context, addr string, fingerprints []string, session string, identity *bcrypto.Identity) (*Client, error) {
	conn, err := quic.DialAddr(ctx, addr, ClientTLS(identity, fingerprints...), quicConfig())
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn}
	stream, _, err := c.ask(ctx, request{Op: "auth", Session: session})
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, stream.Close()
}

// List waits for the file list to differ from revision after.
func (c *Client) List(ctx context.Context, after uint64) (share.List, error) {
	stream, r, err := c.ask(ctx, request{Op: "list", After: after})
	if err != nil {
		return share.List{}, err
	}
	defer stream.Close()
	if r.List == nil {
		return share.List{}, errors.New("peer sent no list")
	}
	return *r.List, nil
}

// Open returns the sealed contents of one file.
func (c *Client) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	stream, _, err := c.ask(ctx, request{Op: "get", ID: id})
	return stream, err
}

// Chat waits for the log to differ from revision after.
func (c *Client) Chat(ctx context.Context, after uint64) (share.ChatLog, error) {
	stream, r, err := c.ask(ctx, request{Op: "chat", After: after})
	if err != nil {
		return share.ChatLog{}, err
	}
	defer stream.Close()
	if r.Chat == nil {
		return share.ChatLog{}, errors.New("peer sent no chat")
	}
	return *r.Chat, nil
}

// Say posts a message from this device.
func (c *Client) Say(ctx context.Context, text string) error {
	stream, _, err := c.ask(ctx, request{Op: "say", Text: text})
	if err != nil {
		return err
	}
	return stream.Close()
}

// Close ends the connection.
func (c *Client) Close() { _ = c.conn.CloseWithError(0, "") }

// ask sends one request on its own stream and reads the reply.
func (c *Client) ask(ctx context.Context, req request) (io.ReadCloser, reply, error) {
	stream, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, reply{}, err
	}
	body := &replyBody{stream: stream}
	body.stop = context.AfterFunc(ctx, func() { stream.CancelRead(0) })
	var r reply
	if err := writeMsg(stream, req); err != nil {
		body.Close()
		return nil, r, err
	}
	_ = stream.Close()
	if err := readMsg(stream, maxReply, &r); err != nil {
		body.Close()
		return nil, r, err
	}
	if r.Error != "" {
		body.Close()
		return nil, r, errors.New(r.Error)
	}
	return body, r, nil
}

type replyBody struct {
	stream *quic.Stream
	stop   func() bool
}

func (b *replyBody) Read(p []byte) (int, error) { return b.stream.Read(p) }

func (b *replyBody) Close() error {
	b.stop()
	b.stream.CancelRead(0)
	return nil
}
