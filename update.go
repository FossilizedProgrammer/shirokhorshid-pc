package main

// Update check against GitHub Releases of the desktop repo.
// The app only notifies; it never downloads or installs anything.
import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const updateRepo = "FossilizedProgrammer/shirokhorshid-pc"

var updateAPIURL = "https://api.github.com/repos/" + updateRepo + "/releases/latest"

type releaseInfo struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
	Draft   bool   `json:"draft"`
	Pre     bool   `json:"prerelease"`
}

// parseVersion turns "v25", "25", "v1.2.3" into numeric parts.
func parseVersion(s string) ([]int, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if s == "" {
		return nil, false
	}
	// drop suffixes like -beta
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

// versionNewer reports whether latest > current (numeric compare).
func versionNewer(latest, current string) bool {
	a, okA := parseVersion(latest)
	b, okB := parseVersion(current)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func parseRelease(data []byte) (releaseInfo, error) {
	var r releaseInfo
	err := json.Unmarshal(data, &r)
	return r, err
}

// checkForUpdate returns the latest release if it is newer than the
// running version. found=false with err=nil means up to date or no
// releases yet (GitHub 404 when a repo has no releases).
func checkForUpdate(ctx context.Context, client *http.Client, url, current string) (rel releaseInfo, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return rel, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "shir-o-khorshid-desktop/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return rel, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return rel, false, nil // no releases yet
	}
	if resp.StatusCode != http.StatusOK {
		return rel, false, fmt.Errorf("github releases: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return rel, false, err
	}
	rel, err = parseRelease(data)
	if err != nil {
		return rel, false, err
	}
	if rel.Draft || rel.TagName == "" {
		return rel, false, nil
	}
	if rel.HTMLURL == "" {
		rel.HTMLURL = "https://github.com/" + updateRepo + "/releases/tag/" + rel.TagName
	}
	return rel, versionNewer(rel.TagName, current), nil
}

func openURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// runUpdateCheck is called on startup (silent) and manually from
// Options. manual=true also reports "up to date" / failure.
func (u *UI) runUpdateCheck(manual bool) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		rel, found, err := checkForUpdate(ctx, http.DefaultClient, updateAPIURL, appVersion)
		switch {
		case err != nil:
			u.addLog("update check failed: " + err.Error())
			if manual {
				u.updateMsg = tr(u.lang, "update_failed")
				u.updateURL = ""
				u.dlgKind = "update"
				u.dlgTitle = tr(u.lang, "update_check")
			}
		case found:
			u.addLog("update available: " + rel.TagName)
			u.updateMsg = fmt.Sprintf(tr(u.lang, "update_available"), rel.TagName, appVersion)
			u.updateURL = rel.HTMLURL
			u.dlgKind = "update"
			u.dlgTitle = tr(u.lang, "update_check")
		default:
			u.addLog("update check: up to date (" + appVersion + ")")
			if manual {
				u.updateMsg = fmt.Sprintf(tr(u.lang, "update_uptodate"), appVersion)
				u.updateURL = ""
				u.dlgKind = "update"
				u.dlgTitle = tr(u.lang, "update_check")
			}
		}
		if u.win != nil {
			u.win.Invalidate()
		}
	}()
}
