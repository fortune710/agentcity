package citysync

import (
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	hostPattern     = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	repoPathPattern = regexp.MustCompile(`^[A-Za-z0-9._~+%/-]+$`)
)

// NormalizeRemote turns a git remote into a web address without credentials,
// or nil when there is none to share: no remote, or a path on this machine,
// which would tell others what is on it.
func NormalizeRemote(raw string) *string {
	raw = strings.TrimSpace(raw)
	if strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return nil
	}
	var host, repo string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return nil
		}
		host, repo = u.Hostname(), u.EscapedPath()
		switch u.Scheme {
		case "https", "http":
			if port := u.Port(); port != "" && port != "443" && port != "80" {
				host += ":" + port
			}
		case "ssh", "git", "git+ssh", "ssh+git": // their ports are not web ports
		default:
			return nil
		}
	} else {
		// The short form, [user@]host:path. A slash before the colon makes it a
		// path, and a single letter before it is a Windows drive.
		before, after, found := strings.Cut(raw, ":")
		if !found || strings.ContainsAny(before, `/\`) {
			return nil
		}
		host, repo = before[strings.LastIndexByte(before, '@')+1:], after
		if len(host) < 2 {
			return nil
		}
	}
	host = strings.ToLower(host)
	name, port, _ := strings.Cut(host, ":")
	if !hostPattern.MatchString(name) || strings.Trim(port, "0123456789") != "" || thisMachine(name) {
		return nil
	}
	for trimmed := ""; trimmed != repo; {
		trimmed = repo
		repo = strings.TrimSuffix(strings.Trim(repo, "/"), ".git")
	}
	if !repoPathPattern.MatchString(repo) {
		return nil
	}
	out := "https://" + host + "/" + repo
	u, err := url.Parse(out)
	if err != nil || u.EscapedPath() != "/"+repo ||
		slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool { return s == "." || s == ".." }) {
		return nil
	}
	return &out
}

// thisMachine reports whether a host name is a way of saying "here".
func thisMachine(name string) bool {
	if name == "localhost" || strings.HasSuffix(name, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(name)
	return err == nil && (ip.IsLoopback() || ip.IsUnspecified())
}
