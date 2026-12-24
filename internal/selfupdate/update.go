// Package selfupdate installs stable GitHub releases over standalone Plur binaries.
package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/fsutil"
)

type asset struct {
	Name, Digest string
	URL          string `json:"browser_download_url"`
}

func Run(check bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	resolved := filepath.ToSlash(path)
	switch {
	case strings.Contains(resolved, "/Cellar/plur/"):
		return errors.New("managed by Homebrew. Run brew upgrade rsanheim/tap/plur")
	case strings.Contains(resolved, "/mise/installs/github-rsanheim-plur/"):
		return errors.New("managed by mise. Run mise upgrade --bump github:rsanheim/plur")
	case strings.Contains(resolved, "/mise/installs/plur/"):
		return errors.New("managed by mise. Run mise upgrade --bump plur")
	}
	current := buildinfo.Version
	stable := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	if buildinfo.BuiltBy != "goreleaser" || !stable.MatchString(current) {
		return errors.New("self-update requires a standalone stable Plur release")
	}
	if runtime.GOOS == "windows" && !check {
		return errors.New("only self-update --check is available on Windows. Download Plur from GitHub Releases")
	}
	before, err := os.Stat(path)
	if err != nil {
		return err
	}

	data, err := download("https://api.github.com/repos/rsanheim/plur/releases/latest")
	if err != nil {
		return err
	}
	var r struct {
		Tag                          string `json:"tag_name"`
		Immutable, Draft, Prerelease bool
		Assets                       []asset
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("reading GitHub release: %w", err)
	}
	latest, tagged := strings.CutPrefix(r.Tag, "v")
	if !tagged || !stable.MatchString(latest) || !r.Immutable || r.Draft || r.Prerelease {
		return errors.New("expected an immutable stable GitHub release")
	}
	if latest == current {
		fmt.Printf("Plur %s is up to date\n", current)
		return nil
	}

	base := fmt.Sprintf("plur_%s_%s_%s", latest, runtime.GOOS, runtime.GOARCH)
	name := base + ".tar.gz"
	if runtime.GOOS == "windows" {
		name = base + ".zip"
	}
	i := slices.IndexFunc(r.Assets, func(a asset) bool { return a.Name == name })
	if i < 0 {
		return fmt.Errorf("missing release asset %s", name)
	}
	selected := r.Assets[i]
	if !strings.HasPrefix(selected.URL, "https://") {
		return fmt.Errorf("invalid download URL for %s", name)
	}
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(selected.Digest) {
		return fmt.Errorf("invalid SHA-256 digest for %s", name)
	}
	if check {
		fmt.Printf("Update available: Plur %s -> %s\n", current, latest)
		return nil
	}

	archive, err := download(selected.URL)
	if err != nil {
		return err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(archive)) != selected.Digest {
		return fmt.Errorf("SHA-256 mismatch for %s", name)
	}
	binary, err := extract(archive, base+"/plur")
	if err != nil {
		return fmt.Errorf("extracting %s: %w", name, err)
	}
	if now, err := os.Lstat(path); err != nil || !os.SameFile(before, now) {
		return errors.New("executable changed during update")
	}
	if err := fsutil.ReplaceBinary(path, binary, before.Mode().Perm()); err != nil {
		return err
	}
	fmt.Printf("Updated Plur %s -> %s at %s\n", current, latest, path)
	return nil
}

func download(url string) ([]byte, error) {
	// -q must come first to ignore ~/.curlrc.
	cmd := exec.Command("curl", "-q", "-fsSL", "--proto", "=https", "--max-time", "60", "--max-filesize", "32M", url)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("downloading %s with curl: %w", url, err)
	}
	return data, nil
}

func extract(archive []byte, member string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 64<<20))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("missing %s", member)
		}
		if err != nil {
			return nil, err
		}
		if h.Name == member && h.Typeflag == tar.TypeReg && h.Size > 0 {
			return io.ReadAll(tr)
		}
	}
}
