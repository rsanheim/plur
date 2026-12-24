package fsutil

import (
	"os"
	"path/filepath"
)

// FileExists checks if a file exists (not a directory)
func FileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// DirExists checks if a directory exists
func DirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// ReplaceBinary stages the executable on the same filesystem for a single rename.
func ReplaceBinary(binaryPath string, data []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(binaryPath), "."+filepath.Base(binaryPath)+"-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, binaryPath)
}
