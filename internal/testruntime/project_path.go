package testruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var unsafeNameChars = regexp.MustCompile(`[^A-Za-z0-9._]+`)

// computeRuntimeFilePath names the cache after the project and a hash of its
// identity, e.g. rubocop-5a1129c4bc21edab.json. The hash keeps same-named
// projects apart; the name only makes the file recognizable.
func computeRuntimeFilePath(runtimeDir string) (string, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	cwd = canonicalPath(cwd)
	identity := "cwd\x00" + cwd
	name := filepath.Base(cwd)

	// Share across worktrees, keeping project subdirectories separate.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", cwd, "rev-parse", "--path-format=absolute", "--git-common-dir", "--show-toplevel")
	cmd.WaitDelay = 100 * time.Millisecond
	output, err := cmd.Output()
	if err == nil {
		paths := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
		if len(paths) == 2 && filepath.IsAbs(paths[0]) && filepath.IsAbs(paths[1]) {
			root := canonicalPath(paths[1])
			rel, err := filepath.Rel(root, cwd)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				gitDir := canonicalPath(paths[0])
				identity = "git\x00" + gitDir + "\x00" + filepath.ToSlash(rel)
				// The main checkout's directory, so every worktree gets the same name.
				name = filepath.Base(strings.TrimSuffix(gitDir, string(filepath.Separator)+".git"))
				if rel != "." {
					name += "-" + rel
				}
			}
		}
	}

	name = unsafeNameChars.ReplaceAllString(name, "-")
	name = strings.Trim(name[:min(len(name), 60)], "-.")
	hash := sha256.Sum256([]byte(identity))
	fileName := strings.TrimLeft(name+"-"+hex.EncodeToString(hash[:8]), "-") + ".json"
	return filepath.Join(runtimeDir, fileName), cwd, nil
}

func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}
