package tunnel

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLookExtraFindsNamedBinary(t *testing.T) {
	dir := t.TempDir()
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name = "cloudflared.exe"
	}
	want := filepath.Join(dir, name)
	if err := os.WriteFile(want, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if got := LookExtra("cloudflared", []string{dir}); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := LookExtra("cloudflared", nil); got != "" {
		t.Fatalf("missing binary became %q", got)
	}
	if got := LookExtra(want, []string{dir}); got != "" {
		t.Fatalf("absolute path was searched: %q", got)
	}
}

func TestExeNamesAddsWindowsExtension(t *testing.T) {
	got := exeNames("ngrok")
	if runtime.GOOS == "windows" {
		if len(got) != 2 || got[0] != "ngrok.exe" {
			t.Fatalf("%q", got)
		}
		return
	}
	if len(got) != 1 || got[0] != "ngrok" {
		t.Fatalf("%q", got)
	}
}
