package share

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Entry is one downloadable file in a share.
type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	path string
	root string
}

// List is the catalog at one revision. Host is filled by the origin for
// signed-in browsers; it is not part of the file catalog. Other connected
// devices are not included; that list is only for the sender.
type List struct {
	Rev   uint64  `json:"rev"`
	Files []Entry `json:"files"`
	Host  string  `json:"host,omitempty"`
}

// Catalog is the allowlist of a share. It can change while the share is live.
type Catalog struct {
	snapshotDir string

	addMu sync.Mutex
	names map[string]string // shared path to its name in the share

	mu      sync.Mutex
	entries []Entry
	rev     uint64
	changed chan struct{} // closed on the next change
}

// NewCatalog returns an empty catalog. With a snapshotDir, added files are
// copied there and served from the copy.
func NewCatalog(snapshotDir string) *Catalog {
	return &Catalog{
		snapshotDir: snapshotDir,
		names:       make(map[string]string),
		rev:         1,
		changed:     make(chan struct{}),
	}
}

// Add shares files and folders, or none of them if any is refused. Adding a
// folder again picks up what is new in it.
func (c *Catalog) Add(inputs []string) error {
	c.addMu.Lock()
	defer c.addMu.Unlock()
	names := maps.Clone(c.names)
	var found []Entry
	for _, input := range inputs {
		root, err := pin(input)
		if err != nil {
			return err
		}
		name, ok := names[root]
		if !ok {
			name = freeName(names, filepath.Base(root))
			names[root] = name
		}
		if c.snapshotDir != "" {
			root, err = snapshot(root, filepath.Join(c.snapshotDir, name))
			if err != nil {
				return err
			}
		}
		files, err := scan(root, name)
		if err != nil {
			return err
		}
		found = append(found, files...)
	}
	c.names = names
	c.commit(found)
	return nil
}

func (c *Catalog) commit(found []Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	known := make(map[string]int, len(c.entries))
	for i, e := range c.entries {
		known[e.path] = i
	}
	for _, e := range found {
		if i, ok := known[e.path]; ok {
			c.entries[i].Size = e.Size
			continue
		}
		known[e.path] = len(c.entries)
		c.entries = append(c.entries, e)
	}
	c.announce()
}

// Remove stops sharing one file. A download already running finishes.
func (c *Catalog) Remove(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = slices.DeleteFunc(c.entries, func(e Entry) bool { return e.ID == id })
	c.announce()
}

func (c *Catalog) announce() {
	c.rev++
	close(c.changed)
	c.changed = make(chan struct{})
}

// List returns the current files.
func (c *Catalog) List() List {
	c.mu.Lock()
	defer c.mu.Unlock()
	return List{Rev: c.rev, Files: append([]Entry{}, c.entries...)}
}

// Wait returns the list once it differs from revision after, or when ctx ends.
func (c *Catalog) Wait(ctx context.Context, after uint64) List {
	c.mu.Lock()
	current, changed := c.rev, c.changed
	c.mu.Unlock()
	if current == after {
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	return c.List()
}

// Open opens an allowlisted file by opaque ID.
func (c *Catalog) Open(id string) (*os.File, error) {
	c.mu.Lock()
	i := slices.IndexFunc(c.entries, func(e Entry) bool { return e.ID == id })
	if i < 0 {
		c.mu.Unlock()
		return nil, fmt.Errorf("unknown file")
	}
	e := c.entries[i]
	c.mu.Unlock()
	if err := stillInside(e.path, e.root); err != nil {
		return nil, err
	}
	return os.Open(e.path)
}

// freeName keeps two shared items with the same name apart.
func freeName(taken map[string]string, base string) string {
	used := make(map[string]bool, len(taken))
	for _, name := range taken {
		used[name] = true
	}
	return NumberedName(base, func(name string) bool { return used[name] })
}

// NumberedName returns name, or "name (2).ext" and so on while it is taken.
func NumberedName(name string, taken func(string) bool) string {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := name
	for n := 2; taken(candidate); n++ {
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
	return candidate
}

// scan lists the regular files at root and refuses symlinks.
func scan(root, name string) ([]Entry, error) {
	var out []Entry
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		shown := path.Join(name, filepath.ToSlash(rel))
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a link or special file, which cannot be shared", shown)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		id, err := newID()
		if err != nil {
			return err
		}
		out = append(out, Entry{ID: id, Name: shown, Size: info.Size(), path: p, root: root})
		return nil
	})
	return out, err
}

func pin(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return real, nil
}

func stillInside(path, root string) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if real == root || strings.HasPrefix(real, root+string(os.PathSeparator)) {
		return nil
	}
	return fmt.Errorf("path escape")
}

// snapshot copies src to dst and returns the resolved copy.
func snapshot(src, dst string) (string, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		err = copyDir(src, dst)
	} else {
		err = copyFile(src, dst)
	}
	if err != nil {
		return "", err
	}
	return pin(dst)
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink not allowed: %s", rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
