package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	fileKeySize = 32
	nonceSize   = 12
	chunkSize   = 64 * 1024
)

// DeriveChunkKey expands the share file key for one opaque file ID.
func DeriveChunkKey(fileKey []byte, fileID string) ([]byte, error) {
	return hkdf.Key(sha512.New384, fileKey, nil, "bulla-file:"+fileID, fileKeySize)
}

// Seal encrypts src under the share key for one item: a file ID or a label.
func Seal(dst io.Writer, src io.Reader, shareKey []byte, item string) error {
	key, err := DeriveChunkKey(shareKey, item)
	if err != nil {
		return err
	}
	return EncryptStream(dst, src, key)
}

// Open reverses Seal.
func Open(dst io.Writer, src io.Reader, shareKey []byte, item string) error {
	key, err := DeriveChunkKey(shareKey, item)
	if err != nil {
		return err
	}
	return DecryptStream(dst, src, key)
}

// EncryptStream writes length-prefixed AES-256-GCM chunks.
func EncryptStream(dst io.Writer, src io.Reader, key []byte) error {
	aead, err := newGCM(key)
	if err != nil {
		return err
	}
	buf := make([]byte, chunkSize)
	var counter uint64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			nonce := make([]byte, nonceSize)
			if _, err := rand.Read(nonce); err != nil {
				return err
			}
			var aad [8]byte
			binary.BigEndian.PutUint64(aad[:], counter)
			sealed := aead.Seal(nil, nonce, buf[:n], aad[:])
			if err := writeChunk(dst, nonce, sealed); err != nil {
				return err
			}
			counter++
		}
		if readErr == io.EOF {
			var zero [4]byte
			_, err := dst.Write(zero[:])
			return err
		}
		if readErr != nil {
			return readErr
		}
	}
}

// DecryptStream reads EncryptStream output.
func DecryptStream(dst io.Writer, src io.Reader, key []byte) error {
	aead, err := newGCM(key)
	if err != nil {
		return err
	}
	var counter uint64
	for {
		nonce, sealed, err := readChunk(src)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var aad [8]byte
		binary.BigEndian.PutUint64(aad[:], counter)
		plain, err := aead.Open(nil, nonce, sealed, aad[:])
		if err != nil {
			return fmt.Errorf("decrypt chunk: %w", err)
		}
		if _, err := dst.Write(plain); err != nil {
			return err
		}
		counter++
	}
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func writeChunk(w io.Writer, nonce, sealed []byte) error {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(nonce)+len(sealed)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := w.Write(nonce); err != nil {
		return err
	}
	_, err := w.Write(sealed)
	return err
}

// readChunk returns io.EOF only for the zero-length terminator. A stream that
// ends without one was cut off, and must not pass for a complete file.
func readChunk(r io.Reader) ([]byte, []byte, error) {
	var hdr [4]byte
	if err := readFull(r, hdr[:]); err != nil {
		return nil, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 {
		return nil, nil, io.EOF
	}
	if n < nonceSize+16 || n > chunkSize+nonceSize+16 {
		return nil, nil, fmt.Errorf("invalid chunk length %d", n)
	}
	buf := make([]byte, n)
	if err := readFull(r, buf); err != nil {
		return nil, nil, err
	}
	return buf[:nonceSize], buf[nonceSize:], nil
}

func readFull(r io.Reader, buf []byte) error {
	_, err := io.ReadFull(r, buf)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
