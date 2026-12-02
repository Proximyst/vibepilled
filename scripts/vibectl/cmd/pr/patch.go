package pr

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const originHeader = "X-Vibectl-PR: "

type trackedPatch struct {
	path   string
	source string
	digest string
}

// The first message's mail header tracks the PR without altering commit messages.
// The checksum covers the original mailbox, excluding the added header.
func readTracking(path string, verify bool) (trackedPatch, error) {
	f, err := os.Open(path)
	if err != nil {
		return trackedPatch{}, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	digest := sha256.New()
	envelope, err := r.ReadSlice('\n')
	if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
		return trackedPatch{}, nil
	}
	if err != nil {
		return trackedPatch{}, err
	}
	if verify {
		_, _ = digest.Write(envelope)
	}
	line, err := r.ReadSlice('\n')
	value, tracked := bytes.CutPrefix(line, []byte(originHeader))
	if !tracked && (err == nil || errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull)) {
		return trackedPatch{}, nil
	}
	if err != nil {
		return trackedPatch{}, fmt.Errorf("%s: read PR header: %w", path, err)
	}
	source, hash, ok := strings.Cut(string(value[:len(value)-1]), " sha256=")
	canonical, _, sourceErr := parseSource("", source)
	var sum [sha256.Size]byte
	if !ok || sourceErr != nil || canonical != source || len(hash) != hex.EncodedLen(len(sum)) {
		return trackedPatch{}, fmt.Errorf("%s: invalid PR tracking header", path)
	}
	if _, err := hex.Decode(sum[:], []byte(hash)); err != nil {
		return trackedPatch{}, fmt.Errorf("%s: invalid PR patch checksum: %w", path, err)
	}
	if verify {
		if _, err := io.Copy(digest, r); err != nil {
			return trackedPatch{}, err
		}
		if !bytes.Equal(digest.Sum(nil), sum[:]) {
			return trackedPatch{}, fmt.Errorf("%s: PR patch has local edits; refusing to overwrite it", path)
		}
	}
	return trackedPatch{path: path, source: source, digest: hash}, nil
}

func (p trackedPatch) verify() error {
	current, err := readTracking(p.path, true)
	if err != nil {
		return err
	}
	if current != p {
		return fmt.Errorf("%s: PR tracking changed; retry refresh", p.path)
	}
	return nil
}

func writePatch(p trackedPatch, mailbox []byte, previous *trackedPatch) error {
	// Use a sibling temporary file so readers never see a partially written patch.
	f, err := os.CreateTemp(filepath.Dir(p.path), ".vibectl-pr-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	envelopeEnd := bytes.IndexByte(mailbox, '\n') + 1
	_, writeErr := f.Write(mailbox[:envelopeEnd])
	if writeErr == nil {
		_, writeErr = fmt.Fprintf(f, "%s%s sha256=%s\n", originHeader, p.source, p.digest)
	}
	if writeErr == nil {
		_, writeErr = f.Write(mailbox[envelopeEnd:])
	}
	if writeErr == nil {
		writeErr = f.Chmod(0644)
	}
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if previous != nil {
		if err := previous.verify(); err != nil {
			return err
		}
		return os.Rename(f.Name(), p.path)
	}
	return os.Link(f.Name(), p.path)
}
