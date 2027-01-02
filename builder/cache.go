package builder

import (
	"crypto/sha512"
	"encoding/hex"
	"os"
	"path/filepath"
)

// writeCacheFile writes data to path in the cache. Files with the same contents
// are hard links to one file, which is named for its contents.
func writeCacheFile(path string, data []byte) error {
	hash := sha512.Sum512_224(data)
	outputPath := filepath.Join(filepath.Dir(path), "out-"+hex.EncodeToString(hash[:])+".bc")

	// Check the size, so that a truncated file is not used again.
	if info, err := os.Stat(outputPath); err == nil && info.Size() == int64(len(data)) {
		if err := os.Link(outputPath, path); err == nil {
			return nil
		}
	}

	// Rename a temporary file, because other TinyGo processes can write the
	// same path at the same time.
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}

	// Not every file system supports hard links.
	os.Link(path, outputPath)
	return nil
}
