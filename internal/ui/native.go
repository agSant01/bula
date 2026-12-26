package ui

import "errors"

// ErrNoUI means this binary was compiled without a native window.
var ErrNoUI = errors.New("this Bula was built without a native window")

// native is the host window: dialogs and events. Tests leave it nil.
type native interface {
	saveFile(name string) (string, error)
	openFile(title string) (string, error)
	openFiles(title string) ([]string, error)
	openFolder(title string, create bool) (string, error)
	emit(name string, data any)
}
