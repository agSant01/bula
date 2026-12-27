package receive

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gsantiago/bula/internal/auth"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/share"
	"github.com/gsantiago/bula/internal/wormhole"
)

const signOffTime = 3 * time.Second

// ErrSignedOut means the share no longer accepts this session.
var ErrSignedOut = errors.New("signed out of the share")

// ErrUnreachable means nothing useful answered at the address.
var ErrUnreachable = errors.New("cannot reach the share")

// ErrNeedsToken means the share uses the Token and passphrase join mode but got only an address.
var ErrNeedsToken = errors.New("this share uses the Token and passphrase join mode, so it needs the token instead of the address")

// origin talks to the share's web address, directly or through a tunnel.
type origin struct {
	base    string
	http    *http.Client
	session string
	seq     uint64
	phrase  string
	salt    []byte
	fileKey []byte
	peerTLS *tls.Conn
}

func (o *origin) pinSender(wants ...string) error {
	if o == nil || o.peerTLS == nil {
		return nil
	}
	return bcrypto.MatchFingerprints(o.peerTLS.ConnectionState(), wants...)
}

// signIn proves what the person entered. On a LAN the certificate is not
// checked: the words or token are never sent, and an impostor who relays the sign-in
// only gets data sealed with a key it does not have.
func signIn(ctx context.Context, login Login, rt http.RoundTripper) (*origin, error) {
	if rt == nil {
		tlsConf := bcrypto.PublicClientTLSConfig()
		if login.onLAN() {
			tlsConf = bcrypto.LANClientTLSConfig()
		}
		rt = &http.Transport{TLSClientConfig: tlsConf}
	}
	base := wormhole.ClientBase()
	if login.base != nil {
		base = login.base.String()
	}
	o := &origin{base: base, http: &http.Client{Transport: rt}}

	hello, err := o.hello(ctx)
	if err != nil {
		return nil, err
	}
	if hello.Mode != login.mode {
		if hello.Mode == auth.TokenHandoff {
			return nil, ErrNeedsToken
		}
		return nil, auth.ErrToken
	}
	salt, err := hex.DecodeString(hello.Salt)
	if err != nil {
		return nil, err
	}
	keys, err := auth.DeriveKeys(login.phrase, salt)
	if err != nil {
		return nil, err
	}
	o.fileKey = keys.FileKey
	o.phrase = login.phrase
	o.salt = salt
	var body []byte
	if hello.Mode == auth.PhoneJoin {
		nonce, err := hex.DecodeString(hello.Nonce)
		if err != nil || len(hello.Nonce) == 0 {
			return nil, fmt.Errorf("the share did not offer an unlock nonce")
		}
		pinProof, err := auth.PinProof(login.phrase, login.pin, salt, nonce)
		if err != nil {
			return nil, err
		}
		body, err = json.Marshal(share.Unlock{Proof: keys.Proof, PINProof: pinProof, Nonce: hello.Nonce})
		if err != nil {
			return nil, err
		}
	} else {
		body, err = json.Marshal(share.Unlock{Proof: keys.Proof})
		if err != nil {
			return nil, err
		}
	}
	resp, err := o.do(ctx, http.MethodPost, "/unlock", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := unlockError(resp.StatusCode, login.mode); err != nil {
		return nil, err
	}
	var ok share.UnlockOK
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&ok); err != nil || ok.Session == "" {
		return nil, errors.New("this address is not a share")
	}
	o.session = ok.Session
	return o, nil
}

func unlockError(status int, mode auth.Mode) error {
	switch status {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusForbidden:
		if mode == auth.TokenHandoff {
			return auth.ErrToken
		}
		return auth.ErrWords
	case http.StatusUnauthorized:
		return auth.ErrPIN
	case http.StatusLocked:
		return auth.ErrLocked
	default:
		return fmt.Errorf("the share answered with status %d", status)
	}
}

func (o *origin) hello(ctx context.Context) (share.Hello, error) {
	var hello share.Hello
	resp, err := o.do(ctx, http.MethodGet, "/hello", nil)
	if err != nil {
		return hello, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&hello)
	if err != nil || hello.Salt == "" || resp.StatusCode != http.StatusOK {
		return hello, fmt.Errorf("%w: no share answered at this address", ErrUnreachable)
	}
	return hello, nil
}

func (o *origin) List(ctx context.Context, after uint64) (share.List, error) {
	var list share.List
	err := o.getJSON(ctx, "/files?after="+strconv.FormatUint(after, 10), share.ItemList, &list)
	return list, err
}

func (o *origin) Chat(ctx context.Context, after uint64) (share.ChatLog, error) {
	var log share.ChatLog
	err := o.getJSON(ctx, "/chat?after="+strconv.FormatUint(after, 10), share.ItemChat, &log)
	return log, err
}

func (o *origin) Say(ctx context.Context, text string) error {
	plain, err := json.Marshal(share.ChatIn{Text: text})
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := bcrypto.Seal(&body, bytes.NewReader(plain), o.fileKey, share.ItemChatIn); err != nil {
		return err
	}
	resp, err := o.do(ctx, http.MethodPost, "/chat", &body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusUnauthorized:
		return ErrSignedOut
	default:
		return fmt.Errorf("the share answered with status %d", resp.StatusCode)
	}
}

func (o *origin) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	resp, err := o.do(ctx, http.MethodGet, "/files/"+id, nil)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusUnauthorized:
		resp.Body.Close()
		return nil, ErrSignedOut
	default:
		resp.Body.Close()
		return nil, errors.New("that file is no longer shared")
	}
}

func (o *origin) getJSON(ctx context.Context, path, item string, v any) error {
	resp, err := o.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrSignedOut
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the share answered with status %d", resp.StatusCode)
	}
	var plain bytes.Buffer
	if err := bcrypto.Open(&plain, resp.Body, o.fileKey, item); err != nil {
		return err
	}
	return json.Unmarshal(plain.Bytes(), v)
}

func (o *origin) connection(ctx context.Context) (bcrypto.Connection, error) {
	var info bcrypto.Connection
	resp, err := o.do(ctx, http.MethodGet, "/connection", nil)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("the share answered with status %d", resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&info)
	return info, err
}

func (o *origin) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	var raw []byte
	if body != nil {
		var err error
		raw, err = io.ReadAll(body)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, o.base+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if o.session != "" {
		o.seq++
		parsed, err := url.Parse(path)
		if err != nil {
			return nil, err
		}
		mac, err := auth.RequestMAC(o.phrase, o.salt, o.session, o.seq, method, parsed.EscapedPath(), parsed.RawQuery, auth.BodyHash(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set(auth.HeaderSession, o.session)
		req.Header.Set(auth.HeaderSeq, strconv.FormatUint(o.seq, 10))
		req.Header.Set(auth.HeaderMac, mac)
	}
	return o.http.Do(req)
}

// signOff ends the session. If the share cannot be reached, the session runs
// out by itself. It has its own deadline, since people sign off by stopping.
func (o *origin) signOff() {
	ctx, cancel := context.WithTimeout(context.Background(), signOffTime)
	defer cancel()
	if resp, err := o.do(ctx, http.MethodPost, "/signoff", nil); err == nil {
		resp.Body.Close()
	}
}

func (o *origin) Close() { o.http.CloseIdleConnections() }
