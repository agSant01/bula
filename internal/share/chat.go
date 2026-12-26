package share

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	ItemChat   = "chat"
	ItemChatIn = "chat-in"

	maxChatText = 2000
	maxChatKeep = 200
)

// ChatMessage is one line in a private thread with one recipient.
// Recipients never see other recipients: Kind "peer" and From appear only
// on the sender's view of that thread.
type ChatMessage struct {
	ID   uint64 `json:"id"`
	From string `json:"from,omitempty"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// ChatLog is one thread as one person should see it. Recipients get only
// their thread with the sender. The sender's inbox lists one log per peer.
type ChatLog struct {
	Rev  uint64        `json:"rev"`
	Peer string        `json:"peer,omitempty"`
	Msgs []ChatMessage `json:"msgs"`
}

// ChatInbox is the sender's view: one private thread per recipient.
// Recipients never receive this type.
type ChatInbox struct {
	Rev     uint64    `json:"rev"`
	Threads []ChatLog `json:"threads"`
}

type chatLine struct {
	id   uint64
	host bool
	text string
	at   int64
}

type chatThread struct {
	peer    string
	rev     uint64
	lines   []chatLine
	changed chan struct{}
}

// Chat holds one private thread per recipient for a live share.
type Chat struct {
	mu      sync.Mutex
	rev     uint64
	threads map[string]*chatThread
	order   []string
	changed chan struct{}
}

// NewChat returns an empty inbox. Rev starts at 1 so a first fetch with
// after=0 returns at once, the same way the file catalog does.
func NewChat() *Chat {
	return &Chat{rev: 1, threads: map[string]*chatThread{}, changed: make(chan struct{})}
}

// Post adds a message to the thread with peer. Host posts are from the
// sender into that recipient's thread. Recipient posts use their own device
// ID as peer.
func (c *Chat) Post(peer string, host bool, text string) error {
	peer = strings.TrimSpace(peer)
	if peer == "" {
		return ErrChatNoPeer
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return ErrChatEmpty
	}
	if utf8.RuneCountInString(text) > maxChatText {
		text = string([]rune(text)[:maxChatText])
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rev++
	t := c.thread(peer)
	t.rev = c.rev
	t.lines = append(t.lines, chatLine{
		id:   c.rev,
		host: host,
		text: text,
		at:   time.Now().Unix(),
	})
	if len(t.lines) > maxChatKeep {
		t.lines = append([]chatLine(nil), t.lines[len(t.lines)-maxChatKeep:]...)
	}
	close(t.changed)
	t.changed = make(chan struct{})
	close(c.changed)
	c.changed = make(chan struct{})
	return nil
}

// ErrChatEmpty means the person sent no text.
var ErrChatEmpty = errors.New("type a message first")

// ErrChatNoPeer means the sender has not picked a recipient.
var ErrChatNoPeer = errors.New("pick a connected device first")

// ChatIn is a sealed message from a browser. It always lands in that
// browser's own thread with the sender.
type ChatIn struct {
	Text string `json:"text"`
}

// Wait returns this viewer's thread once it differs from after, or the
// current thread when ctx ends. Host should call WaitInbox.
func (c *Chat) Wait(ctx context.Context, after uint64, viewer string, host bool) ChatLog {
	if host {
		inbox := c.WaitInbox(ctx, after)
		if peer := strings.TrimSpace(viewer); peer != "" {
			for _, t := range inbox.Threads {
				if t.Peer == peer {
					return t
				}
			}
			return ChatLog{Rev: inbox.Rev, Peer: peer, Msgs: []ChatMessage{}}
		}
		return ChatLog{Rev: inbox.Rev, Msgs: []ChatMessage{}}
	}
	for {
		c.mu.Lock()
		current, changed := c.threadRev(viewer)
		c.mu.Unlock()
		if current != after {
			return c.View(viewer, false)
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return c.View(viewer, false)
		}
	}
}

// WaitInbox returns every thread once the inbox differs from after, or the
// current inbox when ctx ends.
func (c *Chat) WaitInbox(ctx context.Context, after uint64) ChatInbox {
	c.mu.Lock()
	current, changed := c.rev, c.changed
	c.mu.Unlock()
	if current == after {
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	return c.Inbox()
}

// View is one thread as one person should see it. Recipients only ever get
// their own thread; other peers are not named and their messages are omitted.
func (c *Chat) View(viewer string, host bool) ChatLog {
	if host {
		inbox := c.Inbox()
		if peer := strings.TrimSpace(viewer); peer != "" {
			for _, t := range inbox.Threads {
				if t.Peer == peer {
					return t
				}
			}
			return ChatLog{Rev: inbox.Rev, Peer: peer, Msgs: []ChatMessage{}}
		}
		return ChatLog{Rev: inbox.Rev, Msgs: []ChatMessage{}}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.threads[viewer]
	out := ChatLog{Rev: 1, Msgs: []ChatMessage{}}
	if t == nil {
		return out
	}
	out.Rev = t.rev
	for _, line := range t.lines {
		msg := ChatMessage{ID: line.id, Text: line.text, At: line.at}
		if line.host {
			msg.Kind = "host"
		} else {
			msg.Kind = "you"
		}
		out.Msgs = append(out.Msgs, msg)
	}
	return out
}

// Inbox is every thread as the sender should see it.
func (c *Chat) Inbox() ChatInbox {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := ChatInbox{Rev: c.rev, Threads: []ChatLog{}}
	for _, peer := range c.order {
		t := c.threads[peer]
		if t == nil {
			continue
		}
		out.Threads = append(out.Threads, t.view(true))
	}
	return out
}

func (c *Chat) thread(peer string) *chatThread {
	t := c.threads[peer]
	if t == nil {
		t = &chatThread{peer: peer, rev: 1, changed: make(chan struct{})}
		c.threads[peer] = t
		c.order = append(c.order, peer)
	}
	return t
}

func (c *Chat) threadRev(viewer string) (uint64, <-chan struct{}) {
	if t := c.threads[viewer]; t != nil {
		return t.rev, t.changed
	}
	return 1, c.changed
}

func (t *chatThread) view(host bool) ChatLog {
	out := ChatLog{Rev: t.rev, Peer: t.peer, Msgs: []ChatMessage{}}
	for _, line := range t.lines {
		msg := ChatMessage{ID: line.id, Text: line.text, At: line.at}
		switch {
		case host && line.host:
			msg.Kind = "you"
		case host:
			msg.Kind, msg.From = "peer", t.peer
		case line.host:
			msg.Kind = "host"
		default:
			msg.Kind = "you"
		}
		out.Msgs = append(out.Msgs, msg)
	}
	return out
}
