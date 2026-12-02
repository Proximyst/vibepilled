package pr

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefreshPreservesEditsMadeAfterScanning(t *testing.T) {
	const envelope = "From 0123456789012345678901234567890123456789 Mon Sep 17 00:00:00 2001\n"
	original := []byte(envelope + "Subject: [PATCH] original\n\nOriginal message\n")
	path := filepath.Join(t.TempDir(), "0001-pr-305.patch")
	patch := trackedPatch{
		path:   path,
		source: "https://github.com/lullabyx/sone/pull/305",
		digest: fmt.Sprintf("%x", sha256.Sum256(original)),
	}
	if err := writePatch(patch, original, nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err := readTracking(path, false)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(onDisk, []byte("Original message"), []byte("Local edit"), 1)
	if err := os.WriteFile(path, edited, 0644); err != nil {
		t.Fatal(err)
	}

	updated := []byte(envelope + "Subject: [PATCH] updated\n\nUpdated message\n")
	if err := refreshPatch(t.Context(), snapshot, updated); err == nil || !strings.Contains(err.Error(), "has local edits") {
		t.Fatalf("refresh error = %v, want a local-edits error", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, edited) {
		t.Fatal("refresh changed the locally edited patch")
	}
}
