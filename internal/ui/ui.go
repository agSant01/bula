package ui

import (
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/gsantiago/bulla/internal/auth"
	"github.com/gsantiago/bulla/internal/config"
	"github.com/gsantiago/bulla/internal/host"
	"github.com/gsantiago/bulla/internal/share"
	"github.com/gsantiago/bulla/internal/tunnel/cloudflare"
	"github.com/gsantiago/bulla/internal/tunnel/ngrok"
	"github.com/gsantiago/bulla/web"
)

// icon is also the icon of Bula.app. Setting it here covers `bula ui` started
// from a terminal, where there is no app bundle to take it from.
//
//go:embed bula.icns
var icon []byte

// HostService is bound to the native window.
type HostService struct {
	paths config.Paths
	cfg   config.File
	app   *application.App

	mu       sync.Mutex
	session  *host.Session
	reachAcc cloudflare.Account
	reachMap ReachMap
}

// SessionView is what the share screen shows.
type SessionView struct {
	Mode       auth.Mode       `json:"mode"`
	Address    string          `json:"address"`
	Link       string          `json:"link"`
	Words      string          `json:"words"`
	Token      string          `json:"token"`
	Passphrase string          `json:"passphrase"`
	QRSVG      string          `json:"qrSVG"`
	Reach      host.Reach      `json:"reach"`
	PIN        string          `json:"pin"`
	Locked     bool            `json:"locked"`
	Devices    []auth.Peer     `json:"devices"`
	Files      []share.Entry   `json:"files"`
	Chat       share.ChatInbox `json:"chat"`
}

var errNotSharing = errors.New("nothing is being shared")

// Instance is this computer's ID. It stays the same until the data folder is
// cleared. Connected devices still get their own ID when they sign in.
func (s *HostService) Instance() (string, error) {
	return auth.LoadOrCreateInstance(s.paths.Data)
}

// Current returns the live share, or nil when nothing is shared.
func (s *HostService) Current() *SessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return nil
	}
	state := s.session.State()
	return &SessionView{
		Mode:       s.session.Mode,
		Address:    s.session.Address,
		Link:       s.session.Link,
		Words:      s.session.Words,
		Token:      s.session.Token,
		Passphrase: s.session.Passphrase,
		QRSVG:      s.session.QRSVG,
		Reach:      s.session.Reach,
		PIN:        state.PIN,
		Locked:     state.Locked,
		Devices:    state.Devices,
		Files:      state.Files,
		Chat:       s.session.Chat(),
	}
}

// StartShare replaces any live share. It needs no files yet. If the chosen
// provider cannot start, the share does not start and this Wi-Fi is not
// used as a fallback.
func (s *HostService) StartShare(paths []string, localOnly bool, modeName string) error {
	mode, err := auth.ParseMode(modeName)
	if err != nil {
		return err
	}
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !localOnly && cfg.Provider == config.ProviderCloudflare {
		if err := namedTunnelReady(cfg); err != nil {
			return err
		}
	}
	if !localOnly && cfg.Provider == config.ProviderNgrok {
		if _, err := ngrok.Look(cfg.Providers.Ngrok.Binary); err != nil {
			return err
		}
	}
	if cfg.Provider == config.ProviderWormhole {
		mode = auth.PhoneJoin
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()

	session, err := host.Start(context.Background(), host.Options{Paths: s.paths, Config: s.cfg, Files: paths, LocalOnly: localOnly, Mode: mode})
	if err != nil {
		return err
	}
	s.session = session
	return nil
}

// AddFiles puts more files in the live share.
func (s *HostService) AddFiles(paths []string) error {
	session, err := s.live()
	if err != nil {
		return err
	}
	return session.Add(paths)
}

// RemoveFile takes one file out of the live share.
func (s *HostService) RemoveFile(id string) error {
	session, err := s.live()
	if err != nil {
		return err
	}
	session.Remove(id)
	return nil
}

// NewPIN replaces the PIN, lifts a lock, and signs off connected devices.
func (s *HostService) NewPIN() error {
	session, err := s.live()
	if err != nil {
		return err
	}
	return session.NewPIN()
}

// DisconnectDevice signs off one connected device.
func (s *HostService) DisconnectDevice(id string) error {
	session, err := s.live()
	if err != nil {
		return err
	}
	return session.DisconnectDevice(id)
}

// WaitChat returns the sender's inbox once it differs from revision after.
func (s *HostService) WaitChat(after uint64) (share.ChatInbox, error) {
	session, err := s.live()
	if err != nil {
		return share.ChatInbox{}, err
	}
	return session.WaitChat(context.TODO(), after), nil
}

// Say posts a chat message from the sender into one recipient's thread.
func (s *HostService) Say(text, peer string) error {
	session, err := s.live()
	if err != nil {
		return err
	}
	return session.Say(peer, text)
}

// SaveToken asks where to put the token file and returns its path, which is
// empty when the person cancels. The passphrase is not in the file.
func (s *HostService) SaveToken() (string, error) {
	session, err := s.live()
	if err != nil {
		return "", err
	}
	path, err := s.app.Dialog.SaveFile().SetFilename("bula.token").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, []byte(session.Token+"\n"), 0o600)
}

// StopShare ends the current share.
func (s *HostService) StopShare() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
}

// ServiceShutdown ends the share, and its tunnel, when Bulla quits.
func (s *HostService) ServiceShutdown() error {
	s.StopShare()
	return nil
}

func (s *HostService) live() (*host.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return nil, errNotSharing
	}
	return s.session, nil
}

func (s *HostService) stop() {
	if s.session != nil {
		s.session.Stop()
	}
	s.session = nil
}

// PickFiles opens a native file dialog.
func (s *HostService) PickFiles() ([]string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle("Share files").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForMultipleSelection()
}

// PickFolder opens a native folder dialog.
func (s *HostService) PickFolder() ([]string, error) {
	path, err := s.app.Dialog.OpenFile().
		SetTitle("Share folder").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	return []string{path}, nil
}

// Run opens the native host window.
func Run(paths config.Paths, cfg config.File) error {
	svc := &HostService{paths: paths, cfg: cfg}
	recv := &ReceiveService{paths: paths}
	app := application.New(application.Options{
		Name:        "Bula",
		Description: "Read-only file share",
		Icon:        icon,
		Services: []application.Service{
			application.NewService(svc),
			application.NewService(recv),
		},
		Assets: application.AssetOptions{
			Handler: assetHandler(),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	svc.app = app
	recv.app = app

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Bula",
		Width:            980,
		Height:           780,
		MinWidth:         760,
		MinHeight:        640,
		EnableFileDrop:   true,
		URL:              "/",
		BackgroundColour: application.NewRGB(17, 19, 21),
		Mac:              application.MacWindow{Appearance: application.NSAppearanceNameDarkAqua},
	})
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		app.Event.Emit("bulla:files-dropped", files)
	})
	return app.Run()
}

func assetHandler() http.Handler {
	bundled := application.BundledAssetFileServer(web.FS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/wails/") {
			bundled.ServeHTTP(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "host/index.html"
		}
		if _, err := fs.Stat(web.FS, name); err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, web.FS, name)
	})
}
