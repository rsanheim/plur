package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelfUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix release archives and curl stub")
	}

	dir := t.TempDir()
	const pkg = "github.com/rsanheim/plur/internal/buildinfo"
	flags := "-X " + pkg + ".Version=0.9.9 -X " + pkg + ".BuiltBy=goreleaser"
	bin := filepath.Join(dir, "plur")
	out, err := exec.Command("go", "build", "-ldflags", flags, "-o", bin, "../..").CombinedOutput()
	require.NoError(t, err, "%s", out)
	original, err := os.ReadFile(bin)
	require.NoError(t, err)

	base := "plur_0.10.0_" + runtime.GOOS + "_" + runtime.GOARCH
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: base + "/plur", Size: 3}))
	_, err = tw.Write([]byte("new"))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())

	metadata := fmt.Sprintf(`{"tag_name":"v0.10.0","immutable":true,"assets":[{
		"name":"%s.tar.gz","digest":"sha256:%x","browser_download_url":"https://example.invalid/archive"
	}]}`, base, sha256.Sum256(archive.Bytes()))
	const curl = `#!/bin/sh
for url do :; done
case "$url" in
  https://api.github.com/repos/rsanheim/plur/releases/latest) echo "$RELEASE" ;;
  https://example.invalid/archive) /bin/cat archive ;;
  *) exit 1 ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0o755))
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("PLUR_HOME", filepath.Join(dir, ".plur"))
	t.Setenv("PLUR_CONFIG_FILE", "")
	t.Setenv("RELEASE", metadata)

	run := func(t *testing.T, body, want []byte, flags ...string) (string, error) {
		t.Helper()
		t.Chdir(t.TempDir())
		if body != nil {
			require.NoError(t, os.WriteFile("archive", body, 0o600))
		}
		const target = "./plur-local"
		require.NoError(t, os.WriteFile(target, original, 0o700))
		cmd := exec.Command(target, "self-update")
		cmd.Args = append(cmd.Args, flags...)
		out, runErr := cmd.CombinedOutput()
		got, err := os.ReadFile(target)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(want, got), "unexpected executable contents")
		info, err := os.Stat(target)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
		return string(out), runErr
	}

	t.Run("upgrade", func(t *testing.T) {
		output, err := run(t, archive.Bytes(), []byte("new"))
		require.NoError(t, err, output)
	})

	for _, flag := range []string{"--check", "--dry-run"} {
		t.Run(flag, func(t *testing.T) {
			output, err := run(t, nil, original, flag)
			require.NoError(t, err, output)
			assert.Contains(t, output, "Update available")
		})
	}

	t.Run("current", func(t *testing.T) {
		t.Setenv("RELEASE", strings.ReplaceAll(metadata, "0.10.0", "0.9.9"))
		output, err := run(t, nil, original)
		require.NoError(t, err, output)
		assert.Contains(t, output, "up to date")
	})

	t.Run("corrupt archive", func(t *testing.T) {
		output, err := run(t, []byte("bad"), original)
		require.Error(t, err)
		assert.Contains(t, output, "SHA-256 mismatch")
	})

	for _, tc := range []struct{ name, release, failure string }{
		{"download failed", metadata, "curl"},
		{"missing asset", strings.ReplaceAll(metadata, base, "other"), "missing release asset"},
		{"bad digest", strings.ReplaceAll(metadata, "sha256:", ""), "invalid SHA-256"},
		{"bad URL", strings.ReplaceAll(metadata, "https:", "http:"), "invalid download URL"},
		{"prerelease", strings.ReplaceAll(metadata, "v0.10.0", "v0.10.0-rc.1"), "stable"},
		{"mutable", strings.ReplaceAll(metadata, "true", "false"), "immutable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RELEASE", tc.release)
			output, err := run(t, nil, original)
			require.Error(t, err)
			assert.Contains(t, output, tc.failure)
		})
	}
}
