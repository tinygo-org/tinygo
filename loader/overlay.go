package loader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

type goOverlay struct {
	Replace map[string]string `json:"Replace"`
}

// GetBoardOverlay generates a Go -overlay JSON file mapping virtual
// `import "board"` (under cachedGOROOT/src/board) to the target's boardpackage
// source files so external Go tooling such as gopls can resolve `import "board"`.
// Returns "" if the target has no boardpackage configured.
func GetBoardOverlay(config *compileopts.Config, cachedGOROOT string) (string, error) {
	boardPkg := config.Target.BoardPackage
	if boardPkg == "" || boardPkg == "-" {
		return "", nil
	}

	boardDir, err := compileopts.ResolvePackageDir(config.Options.Directory, boardPkg)
	if err != nil {
		return "", fmt.Errorf("could not resolve boardpackage %q for overlay: %w", boardPkg, err)
	}

	entries, err := os.ReadDir(boardDir)
	if err != nil {
		return "", fmt.Errorf("could not read boardpackage directory %s: %w", boardDir, err)
	}

	replace := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		dst := filepath.Join(cachedGOROOT, "src", "board", name)
		src := filepath.Join(boardDir, name)
		replace[dst] = src
	}
	if len(replace) == 0 {
		return "", nil
	}

	data, err := json.MarshalIndent(goOverlay{Replace: replace}, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')

	cacheDir := goenv.Get("GOCACHE")
	if err := os.MkdirAll(cacheDir, 0o777); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	overlayPath := filepath.Join(cacheDir, "overlay-"+hex.EncodeToString(sum[:8])+".json")
	if existing, err := os.ReadFile(overlayPath); err == nil && string(existing) == string(data) {
		return overlayPath, nil
	}
	tmpFile, err := os.CreateTemp(cacheDir, "overlay-*.json.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, overlayPath); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	return overlayPath, nil
}
