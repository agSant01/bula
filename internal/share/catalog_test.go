package share

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func add(t *testing.T, c *Catalog, paths ...string) {
	t.Helper()
	if err := c.Add(paths); err != nil {
		t.Fatal(err)
	}
}

func names(c *Catalog) []string {
	var out []string
	for _, f := range c.List().Files {
		out = append(out, f.Name)
	}
	return out
}

func TestRefusedPathAddsNothing(t *testing.T) {
	dir := t.TempDir()
	outside := write(t, filepath.Join(t.TempDir(), "secret.txt"), "nope")
	good := write(t, filepath.Join(dir, "good.txt"), "ok")
	write(t, filepath.Join(dir, "share", "ok.txt"), "ok")
	if err := os.Symlink(outside, filepath.Join(dir, "share", "escape.txt")); err != nil {
		t.Fatal(err)
	}
	c := NewCatalog("")
	if err := c.Add([]string{good, filepath.Join(dir, "share")}); err == nil {
		t.Fatal("accepted a symlink")
	}
	if got := names(c); len(got) != 0 {
		t.Fatalf("shared %v", got)
	}
}

func TestAddAndRemoveWhileLive(t *testing.T) {
	dir := t.TempDir()
	c := NewCatalog("")
	if files := c.List().Files; files == nil || len(files) != 0 {
		t.Fatalf("empty share lists %v", files)
	}
	add(t, c, write(t, filepath.Join(dir, "a.txt"), "a"), write(t, filepath.Join(dir, "sub", "a.txt"), "other"))
	if got := names(c); len(got) != 2 || got[0] != "a.txt" || got[1] != "a (2).txt" {
		t.Fatalf("names %v", got)
	}
	id := c.List().Files[0].ID
	c.Remove(id)
	if _, err := c.Open(id); err == nil {
		t.Fatal("opened a removed file")
	}
	if got := names(c); len(got) != 1 {
		t.Fatalf("after remove %v", got)
	}
}

func TestAddingAFolderAgainPicksUpNewFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "photos")
	write(t, filepath.Join(dir, "1.jpg"), "1")
	c := NewCatalog("")
	add(t, c, dir)
	first := c.List().Files[0].ID
	write(t, filepath.Join(dir, "2.jpg"), "2")
	add(t, c, dir)
	files := c.List().Files
	if len(files) != 2 || files[0].ID != first || files[1].Name != "photos/2.jpg" {
		t.Fatalf("files %+v", files)
	}
}

func TestSnapshotServesTheCopy(t *testing.T) {
	src := write(t, filepath.Join(t.TempDir(), "a.txt"), "before")
	c := NewCatalog(t.TempDir())
	add(t, c, src)
	write(t, src, "after")
	f, err := c.Open(c.List().Files[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, _ := io.ReadAll(f); string(got) != "before" {
		t.Fatalf("got %q", got)
	}
}

func TestWaitReturnsOnChange(t *testing.T) {
	c := NewCatalog("")
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "a")
	before := c.List().Rev
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got := make(chan List)
	go func() { got <- c.Wait(ctx, before) }()
	add(t, c, path)
	if list := <-got; ctx.Err() != nil || list.Rev == before || len(list.Files) != 1 {
		t.Fatalf("list %+v, %v", list, ctx.Err())
	}
}
