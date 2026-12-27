package receive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gsantiago/bula/internal/auth"
	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/host"
	"github.com/gsantiago/bula/internal/share"
)

func TestMain(m *testing.M) {
	bcrypto.UseFakeWrap()
	os.Exit(m.Run())
}

func paths(root string) config.Paths {
	return config.Paths{
		Config:  filepath.Join(root, "config"),
		Data:    filepath.Join(root, "data"),
		State:   filepath.Join(root, "state"),
		Cache:   filepath.Join(root, "cache"),
		Runtime: filepath.Join(root, "runtime"),
	}
}

func startShare(t *testing.T, mode auth.Mode) *host.Session {
	t.Helper()
	session, err := host.Start(context.Background(), host.Options{Paths: paths(t.TempDir()), Config: config.Default(), LocalOnly: true, Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(session.Stop)
	return session
}

func connect(t *testing.T, ctx context.Context, address, words, pin string) (*Client, error) {
	t.Helper()
	login, err := ParsePlace(address).PhoneLogin(words, pin)
	if err != nil {
		t.Fatal(err)
	}
	return open(t, ctx, login)
}

func open(t *testing.T, ctx context.Context, login Login) (*Client, error) {
	t.Helper()
	client, err := Connect(ctx, paths(t.TempDir()), login)
	if err == nil {
		t.Cleanup(client.Close)
	}
	return client, err
}

func addFile(t *testing.T, session *host.Session, name, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.Add([]string{path}); err != nil {
		t.Fatal(err)
	}
}

func TestFilesAddedAfterConnecting(t *testing.T) {
	session := startShare(t, auth.PhoneJoin)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	typed := strings.ToUpper(strings.ReplaceAll(session.Words, "-", " "))
	client, err := connect(t, ctx, strings.TrimPrefix(session.Address, "https://"), typed, session.State().PIN)
	if err != nil {
		t.Fatal(err)
	}
	if !client.Direct() {
		t.Fatal("no direct connection")
	}
	list, err := client.Wait(ctx, 0)
	if err != nil || len(list.Files) != 0 {
		t.Fatalf("first list %+v, %v", list, err)
	}

	out := t.TempDir()
	receiveNext := func(name, content string) {
		t.Helper()
		waited := make(chan error, 1)
		go func() {
			var err error
			list, err = client.Wait(ctx, list.Rev)
			waited <- err
		}()
		addFile(t, session, name, content)
		if err := <-waited; err != nil {
			t.Fatal(err)
		}
		saved, err := client.Save(ctx, list.Files[len(list.Files)-1], out, func(int) {})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(out, saved)); string(got) != content {
			t.Fatalf("%s holds %q", saved, got)
		}
	}
	receiveNext("one.txt", "first, sent directly")
	if hop := client.Connection(); hop.Profile != string(bcrypto.ProfileP2P) || hop.KEX == "" {
		t.Fatalf("direct hop %+v", hop)
	}
	client.dropDirect()
	if hop := client.Connection(); hop.Profile != string(bcrypto.ProfileBrowser) || hop.Version == "" {
		t.Fatalf("web hop %+v", hop)
	}
	receiveNext("two.txt", "second, through the web address")
	if got := session.State().Devices; len(got) != 1 || got[0].ID != client.Device() {
		t.Fatalf("connected %d", len(got))
	}
	client.Close()
	if got := session.State().Devices; len(got) != 0 {
		t.Fatalf("still connected after signing off: %d", len(got))
	}
}

func TestSaveStaysInsideAndKeepsExistingFiles(t *testing.T) {
	session := startShare(t, auth.PhoneJoin)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := connect(t, ctx, session.Link, "", session.State().PIN)
	if err != nil {
		t.Fatal(err)
	}
	addFile(t, session, "a.txt", "new")
	file := session.State().Files[0]
	out := t.TempDir()
	for _, want := range []string{"a.txt", "a (2).txt"} {
		if got, err := client.Save(ctx, file, out, func(int) {}); err != nil || got != want {
			t.Fatalf("saved %q, %v, want %q", got, err, want)
		}
	}
	for _, name := range []string{"../out.txt", "/tmp/out.txt", "x/../../out.txt"} {
		if _, err := client.Save(ctx, share.Entry{ID: file.ID, Name: name}, out, func(int) {}); err == nil {
			t.Errorf("%s escaped the folder", name)
		}
	}
}

func TestWormholeLoginHasNoAddress(t *testing.T) {
	login, err := ParsePlace("").PhoneLogin("abacus bacon circle dagger echo falcon", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if !login.wormholeOnly() || login.phrase == "" || login.pin != "123456" {
		t.Fatalf("%+v", login)
	}
	if _, err := ParsePlace("").PhoneLogin("not-words", "123456"); err == nil {
		t.Fatal("accepted words that shares do not use")
	}
}

func TestWrongSignInIsNamed(t *testing.T) {
	session, other := startShare(t, auth.PhoneJoin), startShare(t, auth.PhoneJoin)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := connect(t, ctx, session.Address, other.Words, session.State().PIN); !errors.Is(err, auth.ErrWords) {
		t.Errorf("wrong words: %v", err)
	}
	wrong := "000000"
	if session.State().PIN == wrong {
		wrong = "000001"
	}
	if _, err := connect(t, ctx, session.Address, session.Words, wrong); !errors.Is(err, auth.ErrPIN) {
		t.Errorf("wrong PIN: %v", err)
	}
}

func TestTokenHandoff(t *testing.T) {
	session := startShare(t, auth.TokenHandoff)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for name, text := range map[string]string{"link": session.Link, "token": session.Token} {
		if strings.Contains(text, session.Passphrase) {
			t.Fatalf("the %s holds the passphrase", name)
		}
	}
	addFile(t, session, "a.txt", "by token")

	file := filepath.Join(t.TempDir(), "bula.token")
	if err := os.WriteFile(file, []byte(session.Token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile, ok := ReadTokenFile(file)
	if !ok {
		t.Fatal("token file not read")
	}
	for _, text := range []string{session.Link, fromFile} {
		login, err := ParsePlace(text).TokenLogin(session.Passphrase)
		if err != nil {
			t.Fatal(err)
		}
		client, err := open(t, ctx, login)
		if err != nil {
			t.Fatal(err)
		}
		if !client.Direct() {
			t.Error("no direct connection")
		}
		list, err := client.Wait(ctx, 0)
		if err != nil || len(list.Files) != 1 {
			t.Fatalf("list %+v, %v", list, err)
		}
		if _, err := client.Save(ctx, list.Files[0], t.TempDir(), func(int) {}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChatHidesOtherRecipients(t *testing.T) {
	session := startShare(t, auth.PhoneJoin)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	one, err := connect(t, ctx, session.Address, session.Words, session.State().PIN)
	if err != nil {
		t.Fatal(err)
	}
	two, err := connect(t, ctx, session.Address, session.Words, session.State().PIN)
	if err != nil {
		t.Fatal(err)
	}
	if err := one.Say(ctx, "from one"); err != nil {
		t.Fatal(err)
	}
	log, err := two.WaitChat(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Msgs) != 0 || log.Peer != "" {
		t.Fatalf("other recipient leaked %+v", log)
	}
	host := session.Chat()
	if len(host.Threads) != 1 || host.Threads[0].Peer != one.Device() {
		t.Fatalf("host %+v", host.Threads)
	}
	mine, err := one.WaitChat(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine.Msgs) != 1 || mine.Msgs[0].Kind != "you" || mine.Msgs[0].From != "" || mine.Msgs[0].Text != "from one" {
		t.Fatalf("own thread %+v", mine.Msgs)
	}
}

func TestJoiningTheWrongWayIsNamed(t *testing.T) {
	phone, token := startShare(t, auth.PhoneJoin), startShare(t, auth.TokenHandoff)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := connect(t, ctx, token.Address, phone.Words, "123456"); !errors.Is(err, ErrNeedsToken) {
		t.Errorf("words on a token share: %v", err)
	}
	login, err := ParsePlace(token.Token).TokenLogin("00000-00000-00000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, ctx, login); !errors.Is(err, auth.ErrToken) {
		t.Errorf("wrong passphrase: %v", err)
	}
}
