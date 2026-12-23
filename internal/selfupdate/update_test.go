package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows supports checks only")
	}
	base := "plur_0.10.0_" + runtime.GOOS + "_" + runtime.GOARCH
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: base + "/plur", Size: 3}))
	_, err := tw.Write([]byte("new"))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())

	metadata := fmt.Sprintf(`{"tag_name":"v0.10.0","immutable":true,"assets":[{"name":"%s.tar.gz","digest":"sha256:%x"}]}`, base, sha256.Sum256(archive.Bytes()))
	const curl = `#!/bin/sh
for url do :; done
case "$url" in
  https://api.github.com/repos/rsanheim/plur/releases/latest) echo "$RELEASE" ;;
  https://github.com/rsanheim/plur/releases/download/v0.10.0/"$ARCHIVE") test -f "$0.tar.gz" && /bin/cat "$0.tar.gz" ;;
  *) exit 1 ;;
esac
`
	for _, tc := range []struct {
		name, current, release string
		check                  bool
		body                   []byte
		failure                string
	}{
		{"upgrade", "0.9.9", metadata, false, archive.Bytes(), ""},
		{"check", "0.9.9", metadata, true, nil, ""},
		{"current", "0.10.0", metadata, false, nil, ""},
		{"no downgrade", "0.11.0", metadata, false, nil, ""},
		{"corrupt", "0.9.9", metadata, false, []byte("bad"), "SHA-256 mismatch"},
		{"download failed", "0.9.9", metadata, false, nil, "curl"},
		{"missing asset", "0.9.9", strings.ReplaceAll(metadata, base, "other"), false, nil, "missing release asset"},
		{"bad digest", "0.9.9", strings.ReplaceAll(metadata, "sha256:", ""), true, nil, "invalid SHA-256"},
		{"prerelease", "0.9.9", strings.ReplaceAll(metadata, "v0.10.0", "v0.10.0-rc.1"), false, nil, "stable"},
		{"mutable", "0.9.9", strings.ReplaceAll(metadata, "true", "false"), false, nil, "immutable"},
		{"snapshot", "0.9.9-dev-123", metadata, false, nil, "standalone stable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "plur-local")
			require.NoError(t, os.WriteFile(target, []byte("old"), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "curl"), []byte(curl), 0o755))
			t.Setenv("PATH", dir)
			t.Setenv("RELEASE", tc.release)
			t.Setenv("ARCHIVE", base+".tar.gz")
			if tc.body != nil {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "curl.tar.gz"), tc.body, 0o600))
			}
			err := update(target, tc.current, "goreleaser", tc.check)
			if tc.failure != "" {
				require.ErrorContains(t, err, tc.failure)
			} else {
				require.NoError(t, err)
			}

			got, err := os.ReadFile(target)
			require.NoError(t, err)
			if tc.name == "upgrade" {
				assert.Equal(t, "new", string(got))
			} else {
				assert.Equal(t, "old", string(got))
			}
			info, err := os.Stat(target)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
		})
	}
}
