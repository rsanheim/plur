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
	"strconv"
	"strings"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/fsutil"
)

type release struct {
	Tag                          string `json:"tag_name"`
	Immutable, Draft, Prerelease bool
	Assets                       []struct{ Name, Digest string }
}

func Run(check bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return update(exe, buildinfo.Version, buildinfo.BuiltBy, check)
}

func update(exe, current, builder string, check bool) error {
	path, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if strings.Contains(path, "/Cellar/plur/") {
		return errors.New("managed by Homebrew. Run brew upgrade rsanheim/tap/plur")
	}
	installed := version(current)
	if builder != "goreleaser" || installed == nil {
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
	var r release
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("reading GitHub release: %w", err)
	}
	latest, tagged := strings.CutPrefix(r.Tag, "v")
	next := version(latest)
	if !tagged || next == nil || !r.Immutable || r.Draft || r.Prerelease {
		return errors.New("expected an immutable stable GitHub release")
	}
	if slices.Compare(next, installed) <= 0 {
		fmt.Printf("Plur %s is up to date\n", current)
		return nil
	}

	base := fmt.Sprintf("plur_%s_%s_%s", latest, runtime.GOOS, runtime.GOARCH)
	name := base + ".tar.gz"
	if runtime.GOOS == "windows" {
		name = base + ".zip"
	}
	digest, err := r.digest(name)
	if err != nil {
		return err
	}
	if check {
		fmt.Printf("Update available: Plur %s -> %s\n", current, latest)
		return nil
	}

	archive, err := download("https://github.com/rsanheim/plur/releases/download/" + r.Tag + "/" + name)
	if err != nil {
		return err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(archive)) != digest {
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

func (r release) digest(name string) (string, error) {
	for _, asset := range r.Assets {
		if asset.Name == name {
			if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(asset.Digest) {
				return "", fmt.Errorf("invalid SHA-256 digest for %s", name)
			}
			return asset.Digest, nil
		}
	}
	return "", fmt.Errorf("missing release asset %s", name)
}

// Accept only the canonical X.Y.Z baked into stable GoReleaser builds.
func version(s string) []uint64 {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return nil
	}
	var numbers []uint64
	for _, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return nil
		}
		numbers = append(numbers, n)
	}
	return numbers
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
