package share

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gsantiago/bula/internal/auth"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

type fixture struct {
	t        *testing.T
	srv      *Server
	guard    *auth.Guard
	keys     auth.Keys
	session  string
	seq      map[string]uint64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	guard, err := auth.NewGuard(auth.PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	catalog := NewCatalog("")
	add(t, catalog, write(t, filepath.Join(t.TempDir(), "hello.txt"), "hello bula"))
	web := fstest.MapFS{"receive/index.html": {Data: []byte("<html></html>")}}
	f := &fixture{t: t, guard: guard, srv: NewServer(catalog, guard, web, []byte(`{}`), "host-share-0001", NewChat()), seq: map[string]uint64{}}
	var hello Hello
	if err := json.Unmarshal(f.do(http.MethodGet, "/hello", nil).Body.Bytes(), &hello); err != nil {
		t.Fatal(err)
	}
	if hello.Mode != auth.PhoneJoin {
		t.Fatalf("mode %q", hello.Mode)
	}
	salt, err := hex.DecodeString(hello.Salt)
	if err != nil {
		t.Fatal(err)
	}
	f.keys, err = auth.DeriveKeys(guard.Words(), salt)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) do(method, path string, body []byte) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if f.session != "" {
		f.seq[f.session]++
		seq := f.seq[f.session]
		mac, err := auth.RequestMAC(f.guard.Phrase(), f.guard.Salt(), f.session, seq, method, req.URL.EscapedPath(), req.URL.RawQuery, auth.BodyHash(body))
		if err != nil {
			f.t.Fatal(err)
		}
		req.Header.Set(auth.HeaderSession, f.session)
		req.Header.Set(auth.HeaderSeq, strconv.FormatUint(seq, 10))
		req.Header.Set(auth.HeaderMac, mac)
	}
	rec := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(rec, req)
	return rec
}

func (f *fixture) hello() Hello {
	f.t.Helper()
	var hello Hello
	if err := json.Unmarshal(f.do(http.MethodGet, "/hello", nil).Body.Bytes(), &hello); err != nil {
		f.t.Fatal(err)
	}
	return hello
}

func (f *fixture) unlockBody(proof, pin string) []byte {
	f.t.Helper()
	hello := f.hello()
	nonce, err := hex.DecodeString(hello.Nonce)
	if err != nil {
		f.t.Fatal(err)
	}
	salt, err := hex.DecodeString(hello.Salt)
	if err != nil {
		f.t.Fatal(err)
	}
	pinProof, err := auth.PinProof(f.guard.Phrase(), pin, salt, nonce)
	if err != nil {
		f.t.Fatal(err)
	}
	body, err := json.Marshal(Unlock{Proof: proof, PINProof: pinProof, Nonce: hello.Nonce})
	if err != nil {
		f.t.Fatal(err)
	}
	return body
}

func (f *fixture) unlock(proof, pin string) int {
	f.t.Helper()
	rec := f.do(http.MethodPost, "/unlock", f.unlockBody(proof, pin))
	if rec.Code == http.StatusOK {
		var ok UnlockOK
		if err := json.Unmarshal(rec.Body.Bytes(), &ok); err != nil {
			f.t.Fatal(err)
		}
		f.session = ok.Session
	}
	return rec.Code
}

func TestReadOnlyAndClosedWithoutSignIn(t *testing.T) {
	f := newFixture(t)
	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodPost} {
		if code := f.do(method, "/files", nil).Code; code != http.StatusMethodNotAllowed {
			t.Errorf("%s status %d", method, code)
		}
	}
	for _, path := range []string{"/files", "/peer", "/device", "/chat", "/files/" + f.srv.catalog.List().Files[0].ID} {
		if code := f.do(http.MethodGet, path, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("%s status %d", path, code)
		}
	}
	if code := f.do(http.MethodPost, "/chat", nil).Code; code != http.StatusUnauthorized {
		t.Errorf("POST /chat status %d", code)
	}
}

func TestUnlockStatuses(t *testing.T) {
	f := newFixture(t)
	if code := f.unlock("00", f.guard.Status().PIN); code != http.StatusForbidden {
		t.Errorf("wrong words %d", code)
	}
	last := 0
	for range 11 {
		last = f.unlock(f.keys.Proof, "none")
	}
	if last != http.StatusLocked {
		t.Errorf("after many wrong PINs %d", last)
	}
}

func TestNamesAndContentsAreSealed(t *testing.T) {
	f := newFixture(t)
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("unlock %d", code)
	}
	sealed := f.do(http.MethodGet, "/files", nil).Body.Bytes()
	if bytes.Contains(sealed, []byte("hello.txt")) {
		t.Fatal("file name is readable in transit")
	}
	var list List
	if err := json.Unmarshal(f.open(sealed, ItemList), &list); err != nil {
		t.Fatal(err)
	}
	id := list.Files[0].ID
	sealed = f.do(http.MethodGet, "/files/"+id, nil).Body.Bytes()
	if got := f.open(sealed, id); string(got) != "hello bula" {
		t.Fatalf("got %q", got)
	}
	if code := f.do(http.MethodGet, "/files/..%2f..%2fetc%2fpasswd", nil).Code; code != http.StatusNotFound {
		t.Fatalf("path escape %d", code)
	}
}

func (f *fixture) open(sealed []byte, item string) []byte {
	f.t.Helper()
	var plain bytes.Buffer
	if err := bcrypto.Open(&plain, bytes.NewReader(sealed), f.keys.FileKey, item); err != nil {
		f.t.Fatal(err)
	}
	return plain.Bytes()
}

func TestDeviceIDAndSignOff(t *testing.T) {
	f := newFixture(t)
	f.unlock(f.keys.Proof, f.guard.Status().PIN)
	var device Device
	if err := json.Unmarshal(f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice), &device); err != nil {
		t.Fatal(err)
	}
	if want := f.guard.Status().Devices[0].ID; device.ID != want {
		t.Fatal("device id does not match the sender's list")
	}
	if device.Host != "host-share-0001" {
		t.Fatalf("host %q", device.Host)
	}
	if device.HostFingerprint != "" || device.HostName != "" {
		t.Fatalf("host identity %+v", device)
	}
	rec := f.do(http.MethodPost, "/signoff", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign off %d", rec.Code)
	}
	if code := f.do(http.MethodGet, "/files", nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("files after signing off %d", code)
	}
}

func TestDeviceIncludesHostIdentity(t *testing.T) {
	f := newFixture(t)
	f.srv.SetHostIdentity("abc123fingerprint", "amber-falcon-4821")
	f.unlock(f.keys.Proof, f.guard.Status().PIN)
	var device Device
	if err := json.Unmarshal(f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice), &device); err != nil {
		t.Fatal(err)
	}
	if device.HostFingerprint != "abc123fingerprint" || device.HostName != "amber-falcon-4821" {
		t.Fatalf("host identity %+v", device)
	}
}

func TestRecipientDoesNotSeeOtherDevices(t *testing.T) {
	f := newFixture(t)
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("first unlock %d", code)
	}
	first := f.session
	f.session = ""
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("second unlock %d", code)
	}
	second := f.session
	f.session = first
	rawDevice := f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice)
	rawList := f.open(f.do(http.MethodGet, "/files", nil).Body.Bytes(), ItemList)
	var a Device
	if err := json.Unmarshal(rawDevice, &a); err != nil {
		t.Fatal(err)
	}
	var list List
	if err := json.Unmarshal(rawList, &list); err != nil {
		t.Fatal(err)
	}
	f.session = second
	var b Device
	if err := json.Unmarshal(f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice), &b); err != nil {
		t.Fatal(err)
	}
	if a.Host == "" || a.Host != b.Host || a.Host != list.Host {
		t.Fatal("sender id missing from device or list")
	}
	if a.ID == "" || a.ID == b.ID {
		t.Fatal("two sign-ins must be different devices")
	}
	if bytes.Contains(rawDevice, []byte(b.ID)) || bytes.Contains(rawList, []byte(b.ID)) {
		t.Fatal("recipient was sent another device")
	}
}

func TestSecondUnlockCreatesNewSession(t *testing.T) {
	f := newFixture(t)
	f.unlock(f.keys.Proof, f.guard.Status().PIN)
	first := f.session
	f.session = ""
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("unlock %d", code)
	}
	if f.session == first {
		t.Fatal("expected a new session id")
	}
	if n := len(f.guard.Status().Devices); n != 2 {
		t.Fatalf("connected %d, want 2", n)
	}
}

func TestNewPINDisconnectsDevices(t *testing.T) {
	f := newFixture(t)
	f.unlock(f.keys.Proof, f.guard.Status().PIN)
	if err := f.guard.NewPIN(); err != nil {
		t.Fatal(err)
	}
	if code := f.do(http.MethodGet, "/files", nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("files after a new PIN %d", code)
	}
	if n := len(f.guard.Status().Devices); n != 0 {
		t.Fatalf("connected %d after a new PIN", n)
	}
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("unlock %d", code)
	}
	if n := len(f.guard.Status().Devices); n != 1 {
		t.Fatalf("connected %d after signing in again", n)
	}
}

func TestChatHTTPHidesOtherRecipients(t *testing.T) {
	f := newFixture(t)
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("first unlock %d", code)
	}
	first := f.session
	var a Device
	if err := json.Unmarshal(f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice), &a); err != nil {
		t.Fatal(err)
	}
	f.session = ""
	if code := f.unlock(f.keys.Proof, f.guard.Status().PIN); code != http.StatusOK {
		t.Fatalf("second unlock %d", code)
	}
	second := f.session
	var b Device
	if err := json.Unmarshal(f.open(f.do(http.MethodGet, "/device", nil).Body.Bytes(), ItemDevice), &b); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(ChatIn{Text: "from one"})
	f.session = first
	posted := f.do(http.MethodPost, "/chat", f.seal(body, ItemChatIn))
	if posted.Code != http.StatusOK {
		t.Fatalf("post %d", posted.Code)
	}
	own := f.open(posted.Body.Bytes(), ItemChat)
	if bytes.Contains(own, []byte(b.ID)) {
		t.Fatalf("sender of a message saw the other device: %s", own)
	}

	f.session = second
	raw := f.open(f.do(http.MethodGet, "/chat", nil).Body.Bytes(), ItemChat)
	if bytes.Contains(raw, []byte(a.ID)) || bytes.Contains(raw, []byte("from one")) {
		t.Fatalf("recipient saw the other thread: %s", raw)
	}
	var log ChatLog
	if err := json.Unmarshal(raw, &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Msgs) != 0 || log.Peer != "" {
		t.Fatalf("recipient view %+v", log)
	}

	host := f.srv.chat.Inbox()
	if n := len(host.Threads); n != 1 || host.Threads[0].Peer != a.ID || host.Threads[0].Msgs[0].Kind != "peer" {
		t.Fatalf("host view %+v", host.Threads)
	}
}

func TestCSPAndConnectionEndpoint(t *testing.T) {
	f := newFixture(t)
	rec := f.do(http.MethodGet, "/", nil)
	csp := rec.Header().Get("Content-Security-Policy")
	if csp != contentSecurityPolicy {
		t.Fatalf("csp %q", csp)
	}
	if strings.Contains(csp, "unsafe-inline") {
		t.Fatal("csp allows inline")
	}
	rec = f.do(http.MethodGet, "/connection", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("connection %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"cnsa":false`) {
		t.Fatalf("connection %s", rec.Body.String())
	}
	for _, field := range []string{`"kexPqc"`, `"certPqc"`, `"kexCnsa"`, `"certCnsa"`} {
		if !strings.Contains(rec.Body.String(), field) {
			t.Fatalf("connection missing %s: %s", field, rec.Body.String())
		}
	}
}

func TestClientAddrIgnoresForwardedHeaders(t *testing.T) {
	f := newFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/unlock", bytes.NewReader(f.unlockBody(f.keys.Proof, f.guard.Status().PIN)))
	req.Header.Set("CF-Connecting-IP", "9.9.9.9")
	req.Header.Set("X-Forwarded-For", "8.8.8.8, 1.1.1.1")
	req.RemoteAddr = "192.0.2.55:4444"
	rec := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock %d", rec.Code)
	}
	got := f.guard.Status().Devices[0].Addr
	if got != "192.0.2.55" {
		t.Fatalf("addr %q", got)
	}
}

func TestUnauthenticatedHopHidesAddress(t *testing.T) {
	f := newFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/unlock", bytes.NewReader(f.unlockBody(f.keys.Proof, f.guard.Status().PIN)))
	req.RemoteAddr = "203.0.113.9:4001"
	rec := httptest.NewRecorder()
	UnauthenticatedHop(f.srv.Handler()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock %d", rec.Code)
	}
	if got := f.guard.Status().Devices[0].Addr; got != "" {
		t.Fatalf("helper hop treated as address %q", got)
	}
}

func (f *fixture) seal(plain []byte, item string) []byte {
	f.t.Helper()
	var buf bytes.Buffer
	if err := bcrypto.Seal(&buf, bytes.NewReader(plain), f.keys.FileKey, item); err != nil {
		f.t.Fatal(err)
	}
	return buf.Bytes()
}
