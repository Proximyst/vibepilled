package patchstack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
)

// Fingerprint accumulates the pin and applied files in stack order.
type Fingerprint struct {
	stack hash.Hash
	file  hash.Hash
}

func NewFingerprint(pin string) *Fingerprint {
	f := &Fingerprint{stack: sha256.New(), file: sha256.New()}
	io.WriteString(f.stack, pin)
	return f
}

func (f *Fingerprint) Add(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	f.file.Reset()
	if _, err := io.Copy(f.file, file); err != nil {
		return fmt.Errorf("fingerprint %s: %w", path, err)
	}
	// Filenames cannot contain NUL, and every file digest is the same length.
	io.WriteString(f.stack, filepath.Base(path))
	f.stack.Write([]byte{0})
	var sum [sha256.Size]byte
	f.stack.Write(f.file.Sum(sum[:0]))
	return nil
}

func (f *Fingerprint) AddDirectory(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		applicable, err := IsApplicable(entry)
		if err != nil {
			return err
		}
		if !applicable {
			continue
		}
		if err := f.Add(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// IsApplicable reports whether apply treats an entry as a patch or script.
func IsApplicable(entry os.DirEntry) (bool, error) {
	if !entry.Type().IsRegular() {
		return false, nil
	}
	if filepath.Ext(entry.Name()) == ".patch" {
		return true, nil
	}
	info, err := entry.Info()
	if err != nil {
		return false, err
	}
	return info.Mode().Perm()&0111 != 0, nil
}

func (f *Fingerprint) Sum() string {
	var sum [sha256.Size]byte
	return hex.EncodeToString(f.stack.Sum(sum[:0]))
}
