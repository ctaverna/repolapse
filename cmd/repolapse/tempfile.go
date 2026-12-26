package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// tempFile is a file written under a temporary name, in the folder of the
// file it is for, and renamed when complete.
type tempFile struct {
	f     *os.File // nil once closed
	name  string   // empty once renamed or removed
	final string
}

// createTemp makes the temporary file of path. A path that is a folder, or in
// a folder that does not exist, is refused.
func createTemp(path string) (*tempFile, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fmt.Errorf("%s is a folder: -o is the file to write", path)
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the folder of %s does not exist", path)
	}
	for range 10 {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, ".repolapse-"+hex.EncodeToString(b[:])+".tmp")
		// The permissions of a file made with os.Create: 0666 less the umask.
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", path, err)
		}
		return &tempFile{f: f, name: name, final: path}, nil
	}
	return nil, fmt.Errorf("cannot make a temporary file next to %s", path)
}

// release closes the file and keeps its name, for a program that writes the
// file by name: on Windows a file held open here could not be written, or
// renamed, by anyone else.
func (t *tempFile) release() error {
	if t.f == nil {
		return nil
	}
	err := t.f.Close()
	t.f = nil
	if err != nil {
		return fmt.Errorf("%s: %w", t.final, err)
	}
	return nil
}

// commit closes the file and puts it in place of the final one, which is
// replaced.
func (t *tempFile) commit() error {
	if t.name == "" {
		return nil
	}
	err := t.release()
	if err == nil {
		err = os.Rename(t.name, t.final)
	}
	if err != nil {
		t.discard()
		return fmt.Errorf("%s: %w", t.final, err)
	}
	t.name = ""
	return nil
}

// discard closes and removes the file if it was not committed. It can be
// called more than once.
func (t *tempFile) discard() {
	if t.f != nil {
		_ = t.f.Close()
		t.f = nil
	}
	if t.name != "" {
		_ = os.Remove(t.name)
		t.name = ""
	}
}
