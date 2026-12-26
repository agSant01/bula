package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/gsantiago/bulla/internal/config"
	bcrypto "github.com/gsantiago/bulla/internal/crypto"
	"github.com/gsantiago/bulla/internal/receive"
	"github.com/gsantiago/bulla/internal/share"
)

const progressEvery = 100 * time.Millisecond

// ReceiveService downloads from another Bulla.
type ReceiveService struct {
	paths config.Paths
	app   *application.App

	mu     sync.Mutex
	client *receive.Client
	ctx    context.Context
	cancel context.CancelFunc
}

// ReceiveView is what the receive screen shows.
type ReceiveView struct {
	Device          string             `json:"device"`
	Host            string             `json:"host"`
	HostFingerprint string             `json:"hostFingerprint,omitempty"`
	HostName        string             `json:"hostName,omitempty"`
	Addr            string             `json:"addr,omitempty"`
	Since           int64              `json:"since,omitempty"`
	Direct          bool               `json:"direct"`
	SignedOut       bool               `json:"signedOut"`
	List            share.List         `json:"list"`
	Chat            share.ChatLog      `json:"chat,omitempty"`
	Connection      bcrypto.Connection `json:"connection"`
}

// Progress reports how much of a file has arrived.
type Progress struct {
	ID   string `json:"id"`
	Done int64  `json:"done"`
}

var errNotConnected = errors.New("not connected to a share")

// Connect opens a share. code is the passphrase when place holds a token, and
// the PIN otherwise.
func (s *ReceiveService) Connect(place, words, code string) error {
	login, err := parseLogin(receive.ParsePlace(place), words, code)
	if err != nil {
		return err
	}
	s.Disconnect()
	ctx, cancel := context.WithCancel(context.Background())
	client, err := receive.Connect(ctx, s.paths, login)
	if err != nil {
		cancel()
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client, s.ctx, s.cancel = client, ctx, cancel
	return nil
}

func parseLogin(place receive.Place, words, code string) (receive.Login, error) {
	if place.HasToken() {
		return place.TokenLogin(code)
	}
	return place.PhoneLogin(words, code)
}

// OpenToken returns the token in a file the person picks, or an empty string
// when they cancel.
func (s *ReceiveService) OpenToken() (string, error) {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("Open a token file").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	token, ok := receive.ReadTokenFile(path)
	if !ok {
		return "", errors.New("that file does not hold a token")
	}
	return token, nil
}

// Wait returns the files once they differ from revision after.
func (s *ReceiveService) Wait(after uint64) (*ReceiveView, error) {
	client, ctx, err := s.open()
	if err != nil {
		return nil, err
	}
	list, err := client.Wait(ctx, after)
	if errors.Is(err, receive.ErrSignedOut) {
		return &ReceiveView{SignedOut: true}, nil
	}
	if err != nil {
		return nil, err
	}
	info := client.Info()
	return &ReceiveView{
		Device:          client.Device(),
		Host:            info.Host,
		HostFingerprint: info.HostFingerprint,
		HostName:        info.HostName,
		Addr:            info.Addr,
		Since:           info.Since,
		Direct:          client.Direct(),
		List:            list,
		Connection:      client.Connection(),
	}, nil
}

// WaitChat returns the chat once it differs from revision after.
func (s *ReceiveService) WaitChat(after uint64) (share.ChatLog, error) {
	client, ctx, err := s.open()
	if err != nil {
		return share.ChatLog{}, err
	}
	return client.WaitChat(ctx, after)
}

// Say posts a chat message from this device.
func (s *ReceiveService) Say(text string) error {
	client, ctx, err := s.open()
	if err != nil {
		return err
	}
	return client.Say(ctx, text)
}

// Save downloads one file into dir and returns the name it got there.
func (s *ReceiveService) Save(file share.Entry, dir string) (string, error) {
	client, ctx, err := s.open()
	if err != nil {
		return "", err
	}
	progress := Progress{ID: file.ID}
	var last time.Time
	return client.Save(ctx, file, dir, func(n int) {
		progress.Done += int64(n)
		if s.app != nil && time.Since(last) > progressEvery {
			last = time.Now()
			s.app.Event.Emit("bulla:progress", progress)
		}
	})
}

// Disconnect signs off and stops running downloads.
func (s *ReceiveService) Disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return
	}
	s.cancel()
	s.client.Close()
	s.client = nil
}

// ServiceShutdown signs off when Bulla quits.
func (s *ReceiveService) ServiceShutdown() error {
	s.Disconnect()
	return nil
}

// DefaultFolder is where downloads go unless the person picks another folder.
func (s *ReceiveService) DefaultFolder() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}

// PickFolder returns an empty path when the person cancels.
func (s *ReceiveService) PickFolder() (string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle("Save downloads in").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		PromptForSingleSelection()
}

func (s *ReceiveService) open() (*receive.Client, context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return nil, nil, errNotConnected
	}
	return s.client, s.ctx, nil
}
