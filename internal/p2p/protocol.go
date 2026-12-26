package p2p

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/gsantiago/bula/internal/share"
)

const (
	// ALPN selects TLS 1.3 over TCP P2P on the origin port (CNSA path).
	ALPN = "bula-p2p/2"
	// LegacyALPN is the old spelling. Origin still accepts it.
	LegacyALPN = "bulla-p2p/2"
	// A peer that has not signed in may only send a short message.
	maxRequest = 16 << 10
	maxReply   = 32 << 20
)

// Peer tells another Bula where to connect and which identity to expect.
type Peer struct {
	Addrs               []string `json:"addrs"`
	TCP                 []string `json:"tcp,omitempty"`
	Fingerprint         string   `json:"fingerprint"`
	PreviousFingerprint string   `json:"previousFingerprint,omitempty"`
	ID                  string   `json:"id,omitempty"`
}

// Pins is the current fingerprint and, during identity overlap, the previous one.
func (p Peer) Pins() []string {
	out := []string{p.Fingerprint}
	if p.PreviousFingerprint != "" && p.PreviousFingerprint != p.Fingerprint {
		out = append(out, p.PreviousFingerprint)
	}
	return out
}

// request opens every stream. The first stream must carry "auth".
type request struct {
	Op      string `json:"op"`
	Session string `json:"session,omitempty"`
	After   uint64 `json:"after,omitempty"`
	ID      string `json:"id,omitempty"`
	Text    string `json:"text,omitempty"`
}

// reply answers a request. After a "get", the sealed file follows it.
type reply struct {
	Error string         `json:"error,omitempty"`
	List  *share.List    `json:"list,omitempty"`
	Chat  *share.ChatLog `json:"chat,omitempty"`
}

func writeMsg(w io.Writer, msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = w.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(data))), data...))
	return err
}

func readMsg(r io.Reader, limit uint32, msg any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > limit {
		return fmt.Errorf("invalid message length %d", n)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	return json.Unmarshal(data, msg)
}
