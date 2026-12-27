package auth

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func newGuard(t *testing.T, mode Mode) *Guard {
	t.Helper()
	g, err := NewGuard(mode)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func wrongPIN(g *Guard) string {
	if g.Status().PIN == "000000" {
		return "000001"
	}
	return "000000"
}

func phoneUnlock(t *testing.T, g *Guard, proof, pin string) (string, error) {
	t.Helper()
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	pinProof, err := PinProof(g.Phrase(), pin, g.Salt(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	return g.Unlock(proof, pinProof, nonce)
}

func TestUnlockNeedsWordsAndPIN(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	if _, err := phoneUnlock(t, g, "00", g.Status().PIN); !errors.Is(err, ErrWords) {
		t.Fatalf("bad proof: %v", err)
	}
	if _, err := phoneUnlock(t, g, g.keys.Proof, wrongPIN(g)); !errors.Is(err, ErrPIN) {
		t.Fatalf("bad PIN: %v", err)
	}
	id, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Valid(id) || g.Valid("nope") {
		t.Fatal("session check is wrong")
	}
	if got := peerIDs(g.Status().Devices); !slices.Equal(got, []string{g.Device(id)}) {
		t.Fatalf("devices %d", len(got))
	}
}

func peerIDs(peers []Peer) []string {
	out := make([]string, len(peers))
	for i, p := range peers {
		out[i] = p.ID
	}
	return out
}

func TestLoadOrCreateInstanceStaysTheSame(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreateInstance(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !deviceID.MatchString(first) {
		t.Fatalf("instance %q", first)
	}
	again, err := LoadOrCreateInstance(dir)
	if err != nil || again != first {
		t.Fatalf("got %q, %v, want %q", again, err, first)
	}
	other, err := LoadOrCreateInstance(t.TempDir())
	if err != nil || other == first {
		t.Fatalf("a new computer reused %q", first)
	}
	if err := os.WriteFile(filepath.Join(dir, instanceFile), []byte("not an id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	replaced, err := LoadOrCreateInstance(dir)
	if err != nil || replaced == "not an id" || !deviceID.MatchString(replaced) {
		t.Fatalf("replaced %q, %v", replaced, err)
	}
}

func TestDevicesHaveTheirOwnIDUntilTheySignOff(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	var ids, devices []string
	for range 3 {
		id, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
		if err != nil {
			t.Fatal(err)
		}
		device := g.Device(id)
		if !regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9]{4}$`).MatchString(device) {
			t.Fatalf("device %q", device)
		}
		if slices.Contains(devices, device) || strings.Contains(id, device) {
			t.Fatalf("device %q is not its own", device)
		}
		ids, devices = append(ids, id), append(devices, device)
	}
	g.SignOff(ids[1])
	if g.Valid(ids[1]) || g.Device(ids[1]) != "" {
		t.Fatal("still signed in")
	}
	if got := peerIDs(g.Status().Devices); !slices.Equal(got, []string{devices[0], devices[2]}) {
		t.Fatalf("devices %d, want 2 remaining", len(got))
	}
}

func TestSignOffDeviceEndsOneSession(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	first, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
	if err != nil {
		t.Fatal(err)
	}
	g.NoteAddr(first, "10.0.0.2")
	second, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
	if err != nil {
		t.Fatal(err)
	}
	g.NoteAddr(second, "10.0.0.3")
	if !g.SignOffDevice(g.Device(first)) {
		t.Fatal("missed the first device")
	}
	if g.Valid(first) || g.Device(first) != "" {
		t.Fatal("first session still live")
	}
	if !g.Valid(second) {
		t.Fatal("second session was dropped")
	}
	if n := len(g.Status().Devices); n != 1 {
		t.Fatalf("connected %d", n)
	}
	if g.Status().Devices[0].Addr == "" {
		t.Fatal("missing address")
	}
}

func TestWrongPINsLockUntilNewPIN(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	id, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
	if err != nil {
		t.Fatal(err)
	}
	for range maxWrongPINs {
		_, _ = phoneUnlock(t, g, g.keys.Proof, wrongPIN(g))
	}
	if _, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN); !errors.Is(err, ErrLocked) {
		t.Fatalf("right PIN while locked: %v", err)
	}
	if !g.Valid(id) {
		t.Fatal("lock dropped a connected device")
	}
	if err := g.NewPIN(); err != nil {
		t.Fatal(err)
	}
	if g.Valid(id) || len(g.Status().Devices) != 0 {
		t.Fatal("a new PIN left a connected device")
	}
	if _, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN); err != nil {
		t.Fatalf("new PIN: %v", err)
	}
}

func TestStrangersCannotLockTheShare(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	for range maxWrongPINs * 2 {
		_, _ = phoneUnlock(t, g, "00", "000000")
	}
	if g.Status().Locked {
		t.Fatal("locked without the words")
	}
}

func TestParseWordsIsForgiving(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	for _, typed := range []string{
		g.Words(),
		strings.ToUpper(g.Words()),
		"  " + strings.ReplaceAll(g.Words(), "-", "   ") + "\n",
	} {
		if got, err := ParseWords(typed); err != nil || got != g.Words() {
			t.Errorf("%q: %q, %v", typed, got, err)
		}
	}
	if _, err := ParseWords("carbn " + g.Words()); err == nil || !strings.Contains(err.Error(), `"carbn"`) {
		t.Errorf("typo not named: %v", err)
	}
	if _, err := ParseWords("carbon"); err == nil {
		t.Error("one word accepted")
	}
}

func TestNoteIdentityShowsOnStatus(t *testing.T) {
	g := newGuard(t, PhoneJoin)
	id, err := phoneUnlock(t, g, g.keys.Proof, g.Status().PIN)
	if err != nil {
		t.Fatal(err)
	}
	g.NoteIdentity(id, "abc123", "amber-falcon-4821")
	got := g.Status().Devices
	if len(got) != 1 || got[0].Fingerprint != "abc123" || got[0].Name != "amber-falcon-4821" {
		t.Fatalf("%+v", got)
	}
}
