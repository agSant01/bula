//go:build !noui && (cgo || windows)

package ui

import (
	_ "embed"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/gsantiago/bulla/internal/config"
	"github.com/gsantiago/bulla/web"
)

//go:embed bula.icns
var iconICNS []byte

//go:embed bula.png
var iconPNG []byte

type wailsNative struct {
	app *application.App
}

func (n wailsNative) saveFile(name string) (string, error) {
	return n.app.Dialog.SaveFile().SetFilename(name).PromptForSingleSelection()
}

func (n wailsNative) openFile(title string) (string, error) {
	return n.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
}

func (n wailsNative) openFiles(title string) ([]string, error) {
	return n.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForMultipleSelection()
}

func (n wailsNative) openFolder(title string, create bool) (string, error) {
	d := n.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(false).
		CanChooseDirectories(true)
	if create {
		d = d.CanCreateDirectories(true)
	}
	return d.PromptForSingleSelection()
}

func (n wailsNative) emit(name string, data any) {
	n.app.Event.Emit(name, data)
}

func appIcon() []byte {
	if runtime.GOOS == "darwin" {
		return iconICNS
	}
	return iconPNG
}

// Run opens the native host window. macOS uses WKWebView, Linux WebKitGTK,
// Windows WebView2.
func Run(paths config.Paths, cfg config.File) error {
	if err := os.MkdirAll(filepath.Join(paths.Cache, "webview"), 0o700); err != nil {
		return err
	}
	svc := &HostService{paths: paths, cfg: cfg}
	recv := &ReceiveService{paths: paths}
	app := application.New(application.Options{
		Name:        "Bula",
		Description: "Read-only file share",
		Icon:        appIcon(),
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
		Linux: application.LinuxOptions{
			ProgramName:   "bula",
			ApplicationID: "app.bula.Bula",
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(paths.Cache, "webview"),
		},
	})
	native := wailsNative{app: app}
	svc.native = native
	recv.native = native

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
		Linux: application.LinuxWindow{
			Icon:             iconPNG,
			WebviewGpuPolicy: application.WebviewGpuPolicyOnDemand,
		},
		Windows: application.WindowsWindow{
			Theme: application.Dark,
		},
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
