package deej

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UpdateRepo is the GitHub repository deej checks for new releases (owner/name).
// release builds set it with -ldflags "-X github.com/omriharel/deej/pkg/deej.UpdateRepo=owner/name"
var UpdateRepo = "MaceUmbrella/deejnuts"

const configKeyUpdates = "updates"

// UpdateInfo describes the newest release on GitHub
type UpdateInfo struct {
	Current      string `json:"current"`
	Latest       string `json:"latest"`
	Available    bool   `json:"available"`
	Notes        string `json:"notes"`
	PageURL      string `json:"pageUrl"`
	InstallerURL string `json:"installerUrl"`
	ChecksumsURL string `json:"checksumsUrl"`
	CanInstall   bool   `json:"canInstall"` // installed copies update in place; portable ones get the release page
	CheckedAt    int64  `json:"checkedAt"`
	Skipped      bool   `json:"skipped"` // the user chose to skip this version
	Error        string `json:"error,omitempty"`
}

type updateChecker struct {
	lock     sync.Mutex
	last     UpdateInfo
	notified string
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

var updateHTTP = &http.Client{Timeout: 20 * time.Second}

// CheckForUpdate asks GitHub for the latest release and compares it with this build
func (d *Deej) CheckForUpdate() UpdateInfo {
	info := UpdateInfo{Current: d.versionTag, CheckedAt: time.Now().Unix(), CanInstall: uninstallerPath() != ""}

	if UpdateRepo == "" {
		info.Error = "update checks aren't set up for this build"
		return d.storeUpdate(info)
	}

	req, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+UpdateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "deej-update-check")

	resp, err := updateHTTP.Do(req)
	if err != nil {
		info.Error = "couldn't reach GitHub"
		return d.storeUpdate(info)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		info.Error = "no releases published yet"
		return d.storeUpdate(info)
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		info.Error = "GitHub is limiting requests right now, try again in a while"
		return d.storeUpdate(info)
	}
	if resp.StatusCode != http.StatusOK {
		info.Error = fmt.Sprintf("GitHub answered %d", resp.StatusCode)
		return d.storeUpdate(info)
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		info.Error = "couldn't read GitHub's answer"
		return d.storeUpdate(info)
	}

	info.Latest = rel.TagName
	info.Notes = rel.Body
	info.PageURL = rel.HTMLURL
	for _, a := range rel.Assets {
		name := strings.ToLower(a.Name)
		switch {
		case strings.HasPrefix(name, "deej-setup") && strings.HasSuffix(name, ".exe"):
			info.InstallerURL = a.URL
		case name == "checksums.txt":
			info.ChecksumsURL = a.URL
		}
	}

	info.Available = !rel.Draft && !rel.Prerelease && newerVersion(rel.TagName, d.versionTag)
	info.CanInstall = info.CanInstall && info.InstallerURL != ""

	return d.storeUpdate(info)
}

func (d *Deej) storeUpdate(info UpdateInfo) UpdateInfo {
	info.Skipped = info.Available && updateSkipped(info.Latest, readLogText(updateSkipFile))
	d.updates.lock.Lock()
	d.updates.last = info
	d.updates.lock.Unlock()
	return info
}

// LastUpdateCheck returns the result of the most recent check
func (d *Deej) LastUpdateCheck() UpdateInfo {
	d.updates.lock.Lock()
	defer d.updates.lock.Unlock()
	last := d.updates.last
	last.Skipped = last.Available && updateSkipped(last.Latest, readLogText(updateSkipFile))
	return last
}

// startUpdateChecks checks shortly after startup and then daily, if enabled
func (d *Deej) startUpdateChecks() {
	go func() {
		defer recoverCrash()
		time.Sleep(30 * time.Second)
		for {
			if d.config.UpdateCheck {
				info := d.CheckForUpdate()
				d.updates.lock.Lock()
				notified := readLogText(updateNotifiedFile)
				shouldNotify := info.Available && shouldNotifyUpdate(info.Latest, notified, readLogText(updateSkipFile))
				if shouldNotify {
					d.updates.notified = info.Latest
					writeLogText(updateNotifiedFile, info.Latest)
				}
				d.updates.lock.Unlock()

				if shouldNotify {
					d.notifier.Notify(fmt.Sprintf("deej nuts %s is available", info.Latest),
						"To update, open the deej settings and go to General.")
				}
			}
			time.Sleep(24 * time.Hour)
		}
	}()
}

// InstallUpdate downloads the latest installer, checks it against checksums.txt when the release
// has one, and runs it silently. the installer closes deej and starts the new version
func (d *Deej) InstallUpdate() error {
	info := d.LastUpdateCheck()
	if !info.Available || info.InstallerURL == "" {
		info = d.CheckForUpdate()
	}
	if !info.Available {
		return fmt.Errorf("you already have the latest version")
	}
	if !info.CanInstall {
		return fmt.Errorf("this copy of deej wasn't installed with the installer. Download the new version from the release page")
	}

	dir, err := os.MkdirTemp("", "deej-update-")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "deej-setup.exe")

	sum, err := downloadFile(info.InstallerURL, path)
	if err != nil {
		return fmt.Errorf("download the update: %w", err)
	}

	if info.ChecksumsURL != "" {
		expected, err := fetchChecksum(info.ChecksumsURL, filepath.Base(info.InstallerURL))
		if err != nil {
			return fmt.Errorf("check the download: %w", err)
		}
		if !strings.EqualFold(expected, sum) {
			os.Remove(path)
			return fmt.Errorf("the download doesn't match the release's checksum, so it wasn't installed")
		}
	}

	d.logger.Infow("Starting update installer", "version", info.Latest)
	return launchProgramArgs(path, "/S /RELAUNCH")
}

func downloadFile(url, path string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server answered %d", resp.StatusCode)
	}

	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 200<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fetchChecksum(url, fileName string) (string, error) {
	resp, err := updateHTTP.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.EqualFold(strings.TrimPrefix(fields[1], "*"), fileName) {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("%s isn't listed in checksums.txt", fileName)
}

// newerVersion reports whether tag a (e.g. v1.4.0) is newer than b. builds without a version
// (development builds) never offer updates
func newerVersion(a, b string) bool {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// files in the logs folder: the last version that got a toast, and the version the user skipped
var (
	updateNotifiedFile = filepath.Join(logDirectory, "update-notified.txt")
	updateSkipFile     = filepath.Join(logDirectory, "update-skip.txt")
)

func readLogText(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func writeLogText(path, text string) {
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	_ = os.WriteFile(path, []byte(text), 0644)
}

// updateSkipped reports whether the user skipped this version. a newer version than the skipped
// one is not skipped
func updateSkipped(latest, skipped string) bool {
	if skipped == "" {
		return false
	}
	if strings.EqualFold(latest, skipped) {
		return true
	}
	return !newerVersion(latest, skipped)
}

// shouldNotifyUpdate decides if the update toast shows for the latest version: once per version,
// and never for a skipped one
func shouldNotifyUpdate(latest, notified, skipped string) bool {
	if latest == "" || strings.EqualFold(latest, notified) {
		return false
	}
	return !updateSkipped(latest, skipped)
}

// SkipUpdate remembers that the user does not want the update toast for this version
func (d *Deej) SkipUpdate() error {
	info := d.LastUpdateCheck()
	if !info.Available || info.Latest == "" {
		return fmt.Errorf("there is no update to skip")
	}
	writeLogText(updateSkipFile, info.Latest)
	return nil
}
