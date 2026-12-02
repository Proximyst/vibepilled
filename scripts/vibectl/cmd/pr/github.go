package pr

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	decimalPRNumber = regexp.MustCompile(`^[0-9]+$`)
	githubRepoPath  = regexp.MustCompile(`^/([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/?$`)
	githubPRPath    = regexp.MustCompile(`^/([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/pull/([0-9]+)/?$`)
	patchEnvelope   = regexp.MustCompile(`^From [0-9a-fA-F]{40} Mon Sep 17 00:00:00 2001\r?$`)
)

func parseSource(upstream, argument string) (string, uint64, error) {
	var repo string
	number := argument
	if decimalPRNumber.MatchString(argument) {
		var path string
		if gitPath, ok := strings.CutPrefix(upstream, "git@github.com:"); ok {
			path = "/" + gitPath
		} else if u, err := url.Parse(upstream); err == nil && isGitHubHTTPS(u) {
			path = u.EscapedPath()
		}
		match := githubRepoPath.FindStringSubmatch(path)
		if match == nil {
			return "", 0, fmt.Errorf("cannot resolve PR #%s: configure a GitHub upstream repository or use a full GitHub PR URL", argument)
		}
		repo = strings.TrimSuffix(match[1], ".git")
	} else {
		u, err := url.Parse(argument)
		if err != nil || !isGitHubHTTPS(u) {
			return "", 0, fmt.Errorf("expected a positive PR number or an https://github.com/<owner>/<repo>/pull/<number> URL, got %q", argument)
		}
		match := githubPRPath.FindStringSubmatch(u.EscapedPath())
		if match == nil {
			return "", 0, fmt.Errorf("invalid GitHub PR path %q: expected /<owner>/<repo>/pull/<number>", u.EscapedPath())
		}
		repo, number = match[1], match[2]
	}

	_, name, _ := strings.Cut(repo, "/")
	if name == "" || name == "." || name == ".." {
		return "", 0, fmt.Errorf("invalid GitHub repository %q", repo)
	}
	id, err := strconv.ParseUint(number, 10, 64)
	if err != nil || id == 0 {
		return "", 0, fmt.Errorf("invalid GitHub PR number %q: expected a positive decimal integer fitting in uint64", number)
	}
	return fmt.Sprintf("https://github.com/%s/pull/%d", strings.ToLower(repo), id), id, nil
}

func isGitHubHTTPS(u *url.URL) bool {
	return u.Scheme == "https" && strings.EqualFold(u.Host, "github.com") && u.User == nil
}

func download(ctx context.Context, source string) ([]byte, error) {
	const maxPatchBytes = 32 << 20
	patchURL := source + ".patch"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, patchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create patch download request for %s: %w", patchURL, err)
	}
	client := http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			u := req.URL
			if len(via) >= 10 {
				return fmt.Errorf("too many GitHub patch redirects")
			}
			if !isGitHubHTTPS(u) && !(u.Scheme == "https" && strings.EqualFold(u.Host, "patch-diff.githubusercontent.com") && u.User == nil) {
				return fmt.Errorf("GitHub patch redirected outside allowed hosts: %s", u.Host)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download GitHub patch %s: %w", patchURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download GitHub patch %s: HTTP %s", patchURL, resp.Status)
	}
	patch, err := io.ReadAll(io.LimitReader(resp.Body, maxPatchBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read GitHub patch %s: %w", patchURL, err)
	}
	if len(patch) > maxPatchBytes {
		return nil, fmt.Errorf("GitHub patch %s exceeds %d MiB", patchURL, maxPatchBytes>>20)
	}
	firstLine, rest, ok := bytes.Cut(patch, []byte("\n"))
	if !ok || len(rest) == 0 || !patchEnvelope.Match(firstLine) {
		return nil, fmt.Errorf("GitHub patch %s is empty or does not start with a git format-patch mailbox envelope", patchURL)
	}
	return patch, nil
}
