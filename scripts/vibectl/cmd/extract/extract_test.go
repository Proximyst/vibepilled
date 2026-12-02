package extract

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"vibepilled/vibectl/internal/patchstack"
	"vibepilled/vibectl/internal/project"
)

func TestExtractRejectsChangedAppliedStack(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	p := project.Project{Path: t.TempDir()}
	checkout := p.Checkout()
	patches := filepath.Join(p.Path, "patches")
	for _, dir := range []string{checkout, patches} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Vibectl Test", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir = checkout
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", cmd, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(parent, message, contents string) string {
		t.Helper()
		write(filepath.Join(checkout, "input"), contents)
		git("add", "input")
		args := []string{"commit-tree", git("write-tree"), "-m", message}
		if parent != "" {
			args = append(args, "-p", parent)
		}
		id := git(args...)
		git("update-ref", "HEAD", id)
		return id
	}

	git("init", "--quiet", "--object-format=sha1")
	p.Metadata.Commit = commit("", "Upstream", "upstream\n")
	tip := commit(p.Metadata.Commit, "Applied patch", "upstream\napplied\n")
	patch := filepath.Join(patches, "0001-applied.patch")
	mailbox := git("format-patch", "--stdout", "-1", tip) + "\n"
	write(patch, mailbox)
	fingerprint := patchstack.NewFingerprint(p.Metadata.Commit)
	if err := fingerprint.AddDirectory(patches); err != nil {
		t.Fatal(err)
	}
	if err := (patchstack.Tracking{}).Advance(t.Context(), checkout, tip, fingerprint.Sum()); err != nil {
		t.Fatal(err)
	}
	commit(tip, "Local change", "upstream\napplied\nlocal\n")
	write(patch, strings.Replace(mailbox, "+applied", "+refreshed", 1))

	if err := extract(t.Context(), p, "", false); err == nil || !strings.Contains(err.Error(), "patch stack changed") {
		t.Fatalf("extract error = %v, want a stale-stack error", err)
	}
	entries, err := os.ReadDir(patches)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || git("rev-parse", "refs/vibectl/patch-tip") != tip {
		t.Fatal("extraction appended a patch or advanced the marker despite the changed stack")
	}
}
