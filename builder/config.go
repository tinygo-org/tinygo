package builder

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

// NewConfig builds a new Config object from a set of compiler options. It also
// loads some information from the environment while doing that. For example, it
// uses the currently active GOPATH (from the goenv package) to determine the Go
// version to use.
// The options must provide a semaphore with positive capacity.
func NewConfig(options *compileopts.Options) (*compileopts.Config, error) {
	if cap(options.Semaphore) == 0 {
		return nil, errors.New("cannot run 0 jobs at a time")
	}

	spec, err := compileopts.LoadTarget(options)
	if err != nil {
		return nil, err
	}

	if options.OpenOCDCommands != nil {
		// Override the OpenOCDCommands from the target spec if specified on
		// the command-line
		spec.OpenOCDCommands = options.OpenOCDCommands
	}

	// Check that we support this Go toolchain version.
	gorootMajor, gorootMinor, err := goenv.GetGorootVersion()
	if err != nil {
		return nil, err
	}

	if options.GoCompatibility {
		if gorootMajor != 1 || gorootMinor < compileopts.MinimumGoMinorVersion || gorootMinor > compileopts.MaximumGoMinorVersion {
			// Note: when this gets updated, also update the Go compatibility matrix:
			// https://github.com/tinygo-org/tinygo-site/blob/dev/content/docs/reference/go-compat-matrix.md
			return nil, fmt.Errorf("requires go version 1.%d through 1.%d, got go%d.%d", compileopts.MinimumGoMinorVersion, compileopts.MaximumGoMinorVersion, gorootMajor, gorootMinor)
		}
	}

	// Check that the Go toolchain version isn't too new, if we haven't been
	// compiled with the latest Go version.
	// This may be a bit too aggressive: if the newer version doesn't change the
	// Go language we will most likely be able to compile it.
	if runtime.Compiler != "tinygo" {
		buildMajor, buildMinor, _, err := goenv.Parse(runtime.Version())
		if err != nil {
			return nil, err
		}
		if buildMajor != 1 || buildMinor < gorootMinor {
			return nil, fmt.Errorf("cannot compile with Go toolchain version go%d.%d (TinyGo was built using toolchain version %s)", gorootMajor, gorootMinor, runtime.Version())
		}
	}

	config := &compileopts.Config{
		Options:        options,
		Target:         spec,
		GoMinorVersion: gorootMinor,
		TestConfig:     options.TestConfig,
	}
	requestedPanicUnwind := options.PanicUnwind
	if requestedPanicUnwind == "" {
		requestedPanicUnwind = spec.PanicUnwind
	}
	if requestedPanicUnwind == "explicit" && config.Scheduler() == "asyncify" {
		return nil, errors.New("explicit panic unwinding cannot be used with the asyncify scheduler")
	}
	if config.PanicUnwind() == "explicit" && !config.SupportsExplicitUnwind() {
		return nil, fmt.Errorf("explicit panic unwinding is not supported on %s", config.Triple())
	}
	// Cooperative threads (wasip3) only switch at blocking calls, so a single
	// unwind signal is enough there.
	if config.PanicUnwind() == "explicit" && config.Scheduler() == "threads" && !slices.Contains(config.BuildTags(), "wasip3") {
		return nil, errors.New("explicit panic unwinding is not supported with the threads scheduler")
	}
	return config, nil
}

// PrepareCGoForAnalysis sets up generated libc headers in a temporary directory.
func PrepareCGoForAnalysis(config *compileopts.Config) (func(), error) {
	libc, err := configuredLibc(config)
	if err != nil {
		return nil, err
	}
	if libc == nil || libc.makeHeaders == nil || libc == &libWasmBuiltins {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "tinygo-analysis-headers-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	if err := libc.makeHeaders(config.Triple(), dir); err != nil {
		cleanup()
		return nil, err
	}
	config.LibcHeaderDir = dir
	return cleanup, nil
}
