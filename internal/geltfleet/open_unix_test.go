//go:build unix

package geltfleet

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRejectsReplacementLinkToSameFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if f, err := openRegular(path); err == nil {
		f.Close()
		t.Fatal("followed a replacement symlink")
	}
}
