//go:build unix

package asset_test

import (
	"github.com/dziblo-music/agoraform/internal/asset"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRejectFIFO(t *testing.T) {
	dir := t.TempDir()
	root, err := asset.NewRoot(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Resolve("pipe"); err == nil {
		t.Fatal("accepted named pipe")
	}
}
