package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/loader"
)

const usageGopls = `usage: tinygo gopls [-target=<target>] [-tags=<tags>] [--] [gopls arguments]

Start gopls with GOROOT, GOOS, GOARCH and GOFLAGS set for the selected target,
so editors and language server clients see the machine package of that board.
Arguments after the TinyGo flags go to gopls. Put -- before gopls flags.

	tinygo gopls -target=pico
	tinygo gopls -target=pico check main.go`

// targetGoEnv returns the go tool environment for config, with the TinyGo
// build tags in GOFLAGS.
func targetGoEnv(config *compileopts.Config) ([]string, error) {
	config.GoMinorVersion = 0 // the go tool adds the go1.x tags itself
	env, err := loader.GoEnv(config)
	if err != nil {
		return nil, err
	}
	if config.GOARM() != "" && config.GOARCH() == "arm" {
		env = append(env, "GOARM="+config.GOARM())
	}
	if config.GOMIPS() != "" && strings.HasPrefix(config.GOARCH(), "mips") {
		env = append(env, "GOMIPS="+config.GOMIPS())
	}
	return append(env, "GOFLAGS=-tags="+strings.Join(config.BuildTags(), ",")), nil
}

// findGopls looks for gopls on PATH and then in GOPATH/bin.
func findGopls() (string, error) {
	if path, err := exec.LookPath("gopls"); err == nil {
		return path, nil
	}
	for _, dir := range filepath.SplitList(goenv.Get("GOPATH")) {
		path := filepath.Join(dir, "bin", "gopls")
		if p, err := exec.LookPath(path); err == nil {
			return p, nil
		}
	}
	return "", errors.New("gopls not found, run go install golang.org/x/tools/gopls@latest")
}

// runGopls runs gopls with the target environment and returns its exit code.
func runGopls(config *compileopts.Config, args []string) (int, error) {
	gopls, err := findGopls()
	if err != nil {
		return 1, err
	}
	env, err := targetGoEnv(config)
	if err != nil {
		return 1, err
	}
	if flags := os.Getenv("GOFLAGS"); flags != "" {
		last := len(env) - 1
		env[last] = "GOFLAGS=" + flags + " " + strings.TrimPrefix(env[last], "GOFLAGS=")
	}
	cmd := exec.Command(gopls, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if config.Options.Directory != "" {
		cmd.Dir = config.Options.Directory
	}
	err = cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}

// printTargetEnv prints env in the tinygo env format, or as JSON. If names is
// not empty, it prints only the values of those variables.
func printTargetEnv(env, names []string, asJSON bool) {
	values := map[string]string{}
	var keys []string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		values[k] = v
		keys = append(keys, k)
	}
	if len(names) > 0 {
		for _, name := range names {
			fmt.Println(values[name])
		}
		return
	}
	if asJSON {
		out, _ := json.MarshalIndent(values, "", "  ")
		fmt.Println(string(out))
		return
	}
	for _, k := range keys {
		fmt.Printf("%s=%#v\n", k, values[k])
	}
}
