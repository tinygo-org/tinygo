package loader

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

// GoEnv returns the environment variables that make the go tool see the same
// GOROOT and target as TinyGo.
func GoEnv(config *compileopts.Config) ([]string, error) {
	goroot, err := GetCachedGoroot(config)
	if err != nil {
		return nil, err
	}
	env := []string{"GOROOT=" + goroot, "GOOS=" + config.GOOS(), "GOARCH=" + config.GOARCH(), "CGO_ENABLED=1"}
	if config.GoMinorVersion > 27 {
		// Go 1.28 enables simdstable by default. TinyGo does not implement simd/archsimd.
		experiment := "nosimdstable"
		if user := os.Getenv("GOEXPERIMENT"); user != "" {
			experiment += "," + user
		}
		env = append(env, "GOEXPERIMENT="+experiment)
	}
	return env, nil
}

// List returns a ready-to-run *exec.Cmd for running the `go list` command with
// the configuration used for TinyGo.
func List(config *compileopts.Config, extraArgs, pkgs []string) (*exec.Cmd, error) {
	env, err := GoEnv(config)
	if err != nil {
		return nil, err
	}
	args := append([]string{"list"}, extraArgs...)
	if len(config.BuildTags()) != 0 {
		args = append(args, "-tags", strings.Join(config.BuildTags(), " "))
	}
	args = append(args, pkgs...)
	cmd := exec.Command(filepath.Join(goenv.Get("GOROOT"), "bin", "go"), args...)
	if config.Options.Directory != "" {
		cmd.Dir = config.Options.Directory
	}
	cmd.Env = append(cmd.Environ(), env...)
	return cmd, nil
}
