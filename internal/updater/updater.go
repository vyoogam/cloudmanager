package updater

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const repository = "vyoogam/cloudmanager"

type Release struct {
	Version string
	Tag     string
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func Check(current string) (Release, bool, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repository+"/releases/latest", nil)
	if err != nil {
		return Release{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "cloudmanager-updater")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, false, fmt.Errorf("GitHub release check returned %s", resp.Status)
	}
	var remote githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&remote); err != nil {
		return Release{}, false, err
	}
	version := strings.TrimPrefix(remote.TagName, "v")
	if remote.Draft || remote.Prerelease || !stableVersion(version) || !stableVersion(current) {
		return Release{}, false, nil
	}
	return Release{Version: version, Tag: remote.TagName}, newer(version, current), nil
}

func Install(release Release) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	if strings.Contains(filepath.ToSlash(executable), "/Cellar/cloudmanager/") {
		if _, err := exec.LookPath("brew"); err != nil {
			return fmt.Errorf("this Homebrew installation must be upgraded with brew")
		}
		cmd := exec.Command("brew", "upgrade", "cloudmanager")
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("brew upgrade failed: %w: %s", err, strings.TrimSpace(string(output)))
		}
		installed, err := exec.Command("brew", "list", "--versions", "cloudmanager").Output()
		if err != nil {
			return fmt.Errorf("could not confirm Homebrew's installed version: %w", err)
		}
		fields := strings.Fields(string(installed))
		if len(fields) < 2 || !newerOrEqual(strings.TrimPrefix(fields[len(fields)-1], "v"), release.Version) {
			return fmt.Errorf("Homebrew's formula has not reached %s yet; update after its formula PR is merged", release.Tag)
		}
		return nil
	}
	archive, err := assetName()
	if err != nil {
		return err
	}
	base := "https://github.com/" + repository + "/releases/download/" + release.Tag + "/"
	client := &http.Client{Timeout: 2 * time.Minute}
	checksumsResp, err := client.Get(base + "checksums.txt")
	if err != nil {
		return err
	}
	defer checksumsResp.Body.Close()
	if checksumsResp.StatusCode != http.StatusOK {
		return fmt.Errorf("download checksums returned %s", checksumsResp.Status)
	}
	var expected string
	for _, line := range strings.Split(readLimited(checksumsResp.Body, 1<<20), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == archive {
			expected = fields[0]
			break
		}
	}
	if len(expected) != sha256.Size*2 {
		return fmt.Errorf("checksum for %s was not found", archive)
	}
	archiveResp, err := client.Get(base + archive)
	if err != nil {
		return err
	}
	defer archiveResp.Body.Close()
	if archiveResp.StatusCode != http.StatusOK {
		return fmt.Errorf("download release archive returned %s", archiveResp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(executable), ".cloudmanager-update-*.tar.gz")
	if err != nil {
		return fmt.Errorf("cannot write update beside %s: %w", executable, err)
	}
	archivePath := tmp.Name()
	defer os.Remove(archivePath)
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(archiveResp.Body, 256<<20)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected) {
		return fmt.Errorf("release archive checksum did not match")
	}
	binaryPath, err := extractBinary(archivePath, filepath.Dir(archivePath))
	if err != nil {
		return err
	}
	defer os.Remove(binaryPath)
	info, err := os.Stat(executable)
	if err != nil {
		return err
	}
	staged := executable + ".new"
	if err := copyFile(binaryPath, staged, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Rename(staged, executable); err != nil {
		os.Remove(staged)
		return fmt.Errorf("cannot replace %s: %w", executable, err)
	}
	return nil
}

func stableVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func newer(left, right string) bool {
	a, b := strings.Split(left, "."), strings.Split(right, ".")
	for i := range a {
		var x, y int
		fmt.Sscanf(a[i], "%d", &x)
		fmt.Sscanf(b[i], "%d", &y)
		if x != y {
			return x > y
		}
	}
	return false
}

func newerOrEqual(left, right string) bool { return left == right || newer(left, right) }

func assetName() (string, error) {
	osName := ""
	switch runtime.GOOS {
	case "darwin":
		osName = "Darwin"
	case "linux":
		osName = "Linux"
	default:
		return "", fmt.Errorf("automatic updates are not supported on %s", runtime.GOOS)
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86_64"
	}
	if runtime.GOOS == "darwin" {
		arch = "all"
	}
	if arch != "x86_64" && arch != "arm64" && arch != "all" {
		return "", fmt.Errorf("automatic updates are not supported on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return fmt.Sprintf("cloudmanager_%s_%s.tar.gz", osName, arch), nil
}

func extractBinary(archivePath, dir string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if filepath.Base(header.Name) != "cloudmanager" || header.Typeflag != tar.TypeReg {
			continue
		}
		out, err := os.CreateTemp(dir, ".cloudmanager-binary-*")
		if err != nil {
			return "", err
		}
		name := out.Name()
		if _, err := io.Copy(out, io.LimitReader(tr, 128<<20)); err != nil {
			out.Close()
			os.Remove(name)
			return "", err
		}
		if err := out.Close(); err != nil {
			os.Remove(name)
			return "", err
		}
		return name, nil
	}
	return "", fmt.Errorf("release archive does not contain cloudmanager")
}

func readLimited(r io.Reader, n int64) string {
	b, _ := io.ReadAll(io.LimitReader(r, n))
	return string(b)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}
