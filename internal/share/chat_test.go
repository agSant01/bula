package share

import (
	"context"
	"testing"
	"time"
)

func TestChatIsPerRecipient(t *testing.T) {
	c := NewChat()
	if err := c.Post("amber-falcon-1111", true, "only for one"); err != nil {
		t.Fatal(err)
	}
	if err := c.Post("amber-falcon-1111", false, "from one"); err != nil {
		t.Fatal(err)
	}
	if err := c.Post("cedar-otter-2222", true, "only for two"); err != nil {
		t.Fatal(err)
	}

	one := c.View("amber-falcon-1111", false)
	if n := len(one.Msgs); n != 2 {
		t.Fatalf("one msgs %d", n)
	}
	if one.Peer != "" {
		t.Fatalf("recipient thread named a peer: %+v", one)
	}
	if one.Msgs[0].Kind != "host" || one.Msgs[0].From != "" || one.Msgs[0].Text != "only for one" {
		t.Fatalf("sender line %+v", one.Msgs[0])
	}
	if one.Msgs[1].Kind != "you" || one.Msgs[1].From != "" || one.Msgs[1].Text != "from one" {
		t.Fatalf("own line %+v", one.Msgs[1])
	}
	for _, msg := range one.Msgs {
		if msg.Text == "only for two" || msg.From == "cedar-otter-2222" {
			t.Fatalf("one saw two's thread %+v", one.Msgs)
		}
	}

	two := c.View("cedar-otter-2222", false)
	if n := len(two.Msgs); n != 1 || two.Msgs[0].Text != "only for two" || two.Msgs[0].From != "" {
		t.Fatalf("two %+v", two.Msgs)
	}
	for _, msg := range two.Msgs {
		if msg.Text == "only for one" || msg.Text == "from one" || msg.From == "amber-falcon-1111" {
			t.Fatalf("two saw one's thread %+v", two.Msgs)
		}
	}

	inbox := c.Inbox()
	if n := len(inbox.Threads); n != 2 {
		t.Fatalf("threads %d", n)
	}
	if inbox.Threads[0].Peer != "amber-falcon-1111" || inbox.Threads[1].Peer != "cedar-otter-2222" {
		t.Fatalf("peer order %+v", inbox.Threads)
	}
	if inbox.Threads[0].Msgs[1].Kind != "peer" || inbox.Threads[0].Msgs[1].From != "amber-falcon-1111" {
		t.Fatalf("host view of one %+v", inbox.Threads[0].Msgs)
	}
	if got := c.View("amber-falcon-1111", true); got.Peer != "amber-falcon-1111" || len(got.Msgs) != 2 {
		t.Fatalf("host one %+v", got)
	}
}

func TestChatRefusesEmpty(t *testing.T) {
	if err := NewChat().Post("amber-falcon-1111", true, "  "); err == nil {
		t.Fatal("empty message accepted")
	}
	if err := NewChat().Post("", true, "hello"); err != ErrChatNoPeer {
		t.Fatalf("host with no peer: %v", err)
	}
}

func TestChatWaitIgnoresOtherThreads(t *testing.T) {
	c := NewChat()
	if err := c.Post("amber-falcon-1111", true, "only for one"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	log := c.Wait(ctx, 1, "cedar-otter-2222", false)
	if len(log.Msgs) != 0 {
		t.Fatalf("other thread leaked %+v", log.Msgs)
	}
	if log.Peer != "" {
		t.Fatalf("waiting recipient saw a peer: %+v", log)
	}
}
