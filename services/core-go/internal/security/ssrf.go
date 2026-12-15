package security

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrInvalidPRURL = errors.New("only public HTTPS github.com/<owner>/<repo>/pull/<number> URLs are allowed")
	ownerRepoRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
)

type GitHubPRRef struct {
	Owner  string
	Repo   string
	Number int
}

func (r GitHubPRRef) FullName() string {
	return r.Owner + "/" + r.Repo
}

// APIDiffURL constructs a trusted GitHub API URL for fetching PR diffs.
func (r GitHubPRRef) APIDiffURL() string {
	return fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls/%d", r.Owner, r.Repo, r.Number)
}

// ParseGitHubPRURL enforces a strict allowlist on user-supplied PR URLs to prevent SSRF.
func ParseGitHubPRURL(raw string) (GitHubPRRef, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return GitHubPRRef{}, ErrInvalidPRURL
	}
	if u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") {
		return GitHubPRRef{}, ErrInvalidPRURL
	}
	if u.User != nil {
		return GitHubPRRef{}, ErrInvalidPRURL
	}

	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) < 4 || segments[2] != "pull" {
		return GitHubPRRef{}, ErrInvalidPRURL
	}

	owner, repo, numStr := segments[0], segments[1], segments[3]
	if !ownerRepoRe.MatchString(owner) || !ownerRepoRe.MatchString(repo) {
		return GitHubPRRef{}, ErrInvalidPRURL
	}
	if owner == "." || owner == ".." || repo == "." || repo == ".." {
		return GitHubPRRef{}, ErrInvalidPRURL
	}

	num, err := strconv.Atoi(numStr)
	if err != nil || num <= 0 {
		return GitHubPRRef{}, ErrInvalidPRURL
	}

	return GitHubPRRef{
		Owner:  owner,
		Repo:   repo,
		Number: num,
	}, nil
}
