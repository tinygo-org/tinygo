package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/pprof/profile"
	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/compileopts"
	"tinygo.org/x/go-llvm"
)

func TestTest(t *testing.T) {
	t.Parallel()

	type targ struct {
		name string
		opts compileopts.Options
	}
	targs := []targ{
		// Host
		{"Host", optionsFromTarget("", sema)},
	}
	if !testing.Short() {
		if runtime.GOOS == "linux" {
			for name, osArch := range supportedLinuxArches {
				options := optionsFromOSARCH(osArch, sema)
				if options.GOARCH != runtime.GOARCH { // Native architecture already run above.
					targs = append(targs, targ{name, options})
				}
			}
		}

		targs = append(targs,
			// QEMU microcontrollers
			targ{"EmulatedCortexM3", optionsFromTarget("cortex-m-qemu", sema)},
			targ{"EmulatedRISCV", optionsFromTarget("riscv-qemu", sema)},

			// Node/Wasmtime
			targ{"WASM", optionsFromTarget("wasm", sema)},
			targ{"WASI", optionsFromTarget("wasip1", sema)},
		)
	}
	for _, targ := range targs {
		t.Run(targ.name, func(t *testing.T) {
			t.Parallel()

			emuCheck(t, targ.opts)

			t.Run("StringComparisons", func(t *testing.T) {
				t.Parallel()

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				opts := targ.opts
				passed, err := Test("github.com/tinygo-org/tinygo/testdata/stringcompare", false, out, out, &opts, "")
				if err != nil {
					t.Errorf("test error: %v", err)
				}
				if !passed {
					t.Error("test failed")
				}
			})

			t.Run("Pass", func(t *testing.T) {
				t.Parallel()

				// Test a package which builds and passes normally.

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				opts := targ.opts
				passed, err := Test("github.com/tinygo-org/tinygo/testdata/testing/pass", false, out, out, &opts, "")
				if err != nil {
					t.Errorf("test error: %v", err)
				}
				if !passed {
					t.Error("test failed")
				}
			})

			t.Run("Fail", func(t *testing.T) {
				t.Parallel()

				// Test a package which builds fine but fails.

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				opts := targ.opts
				passed, err := Test("github.com/tinygo-org/tinygo/testdata/testing/fail", false, out, out, &opts, "")
				if err != nil {
					t.Errorf("test error: %v", err)
				}
				if passed {
					t.Error("test passed")
				}
			})

			if targ.name != "Host" {
				// Emulated tests are somewhat slow, and these do not need to be run across every platform.
				return
			}

			t.Run("Nothing", func(t *testing.T) {
				t.Parallel()

				// Test a package with no test files.

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				var output bytes.Buffer
				opts := targ.opts
				passed, err := Test("github.com/tinygo-org/tinygo/testdata/testing/nothing", false, io.MultiWriter(&output, out), out, &opts, "")
				if err != nil {
					t.Errorf("test error: %v", err)
				}
				if !passed {
					t.Error("test failed")
				}
				if !strings.Contains(output.String(), "[no test files]") {
					t.Error("missing [no test files] in output")
				}
			})

			t.Run("BuildErr", func(t *testing.T) {
				t.Parallel()

				// Test a package which fails to build.

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				opts := targ.opts
				passed, err := Test("github.com/tinygo-org/tinygo/testdata/testing/builderr", false, out, out, &opts, "")
				if err == nil {
					t.Error("test did not error")
				}
				if passed {
					t.Error("test passed")
				}
			})

			t.Run("Profiles", func(t *testing.T) {
				t.Parallel()

				// Profiles must name the kept test binary, since the temporary one is removed.
				if (runtime.GOOS != "darwin" && runtime.GOOS != "linux") || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
					t.Skip("CPU profiles need darwin or linux on amd64 or arm64")
				}

				var wg sync.WaitGroup
				defer wg.Wait()

				out := ioLogger(t, &wg)
				defer out.Close()

				// Keep 64 MB live so the heap profile, sampled every 512 KB, has samples.
				dir := t.TempDir()
				for name, content := range map[string]string{
					"go.mod":        "module example.com/profiles\n\ngo 1.25.0\n",
					"alloc_test.go": "package profiles\n\nimport \"testing\"\n\nvar sink [][]byte\n\nfunc TestAlloc(t *testing.T) {\n\tfor i := 0; i < 1<<16; i++ {\n\t\tsink = append(sink, make([]byte, 1024))\n\t}\n}\n",
				} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				binary := filepath.Join(dir, "profiles.test")
				opts := targ.opts
				opts.Directory = dir
				opts.TestConfig.CPUProfile = filepath.Join(dir, "cpu.out")
				opts.TestConfig.MemProfile = filepath.Join(dir, "mem.out")
				passed, err := Test(".", false, out, out, &opts, binary)
				if err != nil {
					t.Fatalf("test error: %v", err)
				}
				if !passed {
					t.Fatal("test failed")
				}
				for _, path := range []string{opts.TestConfig.CPUProfile, opts.TestConfig.MemProfile} {
					f, err := os.Open(path)
					if err != nil {
						t.Fatal(err)
					}
					p, err := profile.Parse(f)
					f.Close()
					if err != nil {
						t.Fatalf("%s: %v", path, err)
					}
					if len(p.Mapping) == 0 || p.Mapping[0].File != binary {
						t.Errorf("%s: main mapping is %v, want %s", path, p.Mapping, binary)
					}
				}
			})

			t.Run("NoTestsInvalid", func(t *testing.T) {
				t.Parallel()

				for _, test := range []struct {
					name   string
					source string
					want   string
				}{
					{"undefined", "package probe\nfunc check() { undefinedName() }\n", "undefinedName"},
					{"syntax", "package probe\nfunc check() {\n", "expected"},
				} {
					t.Run(test.name, func(t *testing.T) {
						dir := t.TempDir()
						for name, content := range map[string]string{
							"go.mod":   "module example.com/notests\n\ngo 1.25.0\n",
							"probe.go": test.source,
						} {
							if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
								t.Fatal(err)
							}
						}
						opts := targ.opts
						opts.Directory = dir
						var output bytes.Buffer
						passed, err := Test(".", false, &output, &output, &opts, "")
						if err == nil || !strings.Contains(err.Error(), test.want) {
							t.Fatalf("error = %v, want diagnostic containing %q", err, test.want)
						}
						if passed {
							t.Error("invalid package passed")
						}
						if strings.Contains(output.String(), "[no test files]") {
							t.Error("invalid package reported as having no test files")
						}
					})
				}
			})
		})
	}
}

func TestGetListOfPackages(t *testing.T) {
	opts := optionsFromTarget("", sema)
	tests := []struct {
		pkgs          []string
		expectedPkgs  []string
		expectesError bool
	}{
		{
			pkgs: []string{"./testdata/testing/recurse/..."},
			expectedPkgs: []string{
				"github.com/tinygo-org/tinygo/testdata/testing/recurse",
				"github.com/tinygo-org/tinygo/testdata/testing/recurse/subdir",
			},
		},
		{
			pkgs: []string{"./testdata/testing/pass"},
			expectedPkgs: []string{
				"github.com/tinygo-org/tinygo/testdata/testing/pass",
			},
		},
		{
			pkgs: []string{"fmt", "./testdata/testing/pass"},
			expectedPkgs: []string{
				"fmt",
				"github.com/tinygo-org/tinygo/testdata/testing/pass",
			},
		},
		{
			pkgs:          []string{"./testdata/testing"},
			expectesError: true,
		},
	}

	for _, test := range tests {
		packages, err := getListOfPackages(test.pkgs, &opts)
		if err != nil && !test.expectesError {
			t.Errorf("unexpected error: %v", err)
		} else if err == nil && test.expectesError {
			t.Error("expected error, but got none")
		}

		var actualPkgs []string
		for _, pkg := range packages {
			actualPkgs = append(actualPkgs, pkg.ImportPath)
			if pkg.Standard != (pkg.ImportPath == "fmt") {
				t.Errorf("package %s: unexpected Standard value %v", pkg.ImportPath, pkg.Standard)
			}
		}
		if !reflect.DeepEqual(test.expectedPkgs, actualPkgs) {
			t.Errorf("expected two slices to be equal, expected %v got %v", test.expectedPkgs, actualPkgs)
		}
	}
}

// Flags that wasmtime needs to run a wasip3 component.
var wasip3WasmtimeFlags = []string{"--wasm", "component-model", "-Sp3", "-Wcomponent-model-async", "-Wcomponent-model-threading"}

func TestWASIWorkingDirectory(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"wasip1", "wasip2", "wasip3"} {
		t.Run(target, func(t *testing.T) {
			var wasmtimeFlags []string
			if target == "wasip3" {
				if llvm.VersionMajor < 23 {
					t.Skipf("wasip3 requires LLVM 23 or newer, have %s", llvm.Version)
				}
				wasmtimeFlags = wasip3WasmtimeFlags
			}
			opts := optionsFromTarget(target, sema)
			emuCheck(t, opts)
			config, err := builder.NewConfig(&opts)
			if err != nil {
				t.Fatal(err)
			}
			result, err := builder.Build(TESTDATA+"/env.go", "wasm", t.TempDir(), config)
			if err != nil {
				t.Fatal(err)
			}
			wd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			preopen := "--dir=" + wd + "::/workspace"
			for _, tc := range []struct {
				name string
				cwd  string
				args []string
			}{
				{"NoPreopens", "", nil},
				{"FirstPreopen", "/workspace", []string{preopen, "--env=EXPECT_FILE=testdata/filesystem.txt"}},
				{"PWD", "/workspace/testdata", []string{preopen, "--env=PWD=/workspace/testdata", "--env=EXPECT_FILE=filesystem.txt"}},
				{"RelativePWD", "/workspace/testdata", []string{preopen, "--env=PWD=workspace/testdata", "--env=EXPECT_FILE=filesystem.txt"}},
				{"NormalizedPWD", "/workspace/testdata", []string{preopen, "--env=PWD=/workspace/../workspace/testdata", "--env=EXPECT_FILE=filesystem.txt"}},
				{"TrailingSlash", "/workspace/testdata/", []string{preopen, "--env=PWD=/workspace/testdata/", "--env=EXPECT_FILE=filesystem.txt"}},
				{"UnmappedPWD", "/no-access", []string{"--env=PWD=/no-access", "--env=EXPECT_FILE_FAILURE=missing"}},
				{"UnmappedPWDWithPreopen", "/no-access", []string{preopen, "--env=PWD=/no-access", "--env=EXPECT_FILE_FAILURE=missing"}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					args := append([]string{"run"}, wasmtimeFlags...)
					args = append(args, "--env=ENV1=VALUE1", "--env=ENV2=VALUE2", "--env=EXPECT_CWD="+tc.cwd)
					args = append(args, tc.args...)
					args = append(args, result.Binary, "first", "second")
					ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
					defer cancel()
					output, err := exec.CommandContext(ctx, "wasmtime", args...).CombinedOutput()
					if err != nil {
						t.Fatalf("failed to run: %v\n%s", err, output)
					}
					checkOutput(t, TESTDATA+"/env.txt", output)
				})
			}
		})
	}
}

func TestWASIComponentWorkingDirectory(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("cross-target tests disabled")
	}
	t.Run("wasip2", func(t *testing.T) {
		testWASIComponentWorkingDirectory(t, "wasip2", nil)
	})
	t.Run("wasip3", func(t *testing.T) {
		if llvm.VersionMajor < 23 {
			t.Skipf("wasip3 requires LLVM 23 or newer, have %s", llvm.Version)
		}
		testWASIComponentWorkingDirectory(t, "wasip3", wasip3WasmtimeFlags)
	})
}

func testWASIComponentWorkingDirectory(t *testing.T, target string, wasmtimeFlags []string) {
	opts := optionsFromTarget(target, sema)
	opts.Tags = append(opts.Tags, "runtime_asserts")
	emuCheck(t, opts)
	config, err := builder.NewConfig(&opts)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	result, err := builder.Build("testdata/wasip2_cwd.go", "wasm", dir, config)
	if err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		pwd      string
		cwd      string
		unmapped bool
	}{
		{"FirstPreopen", "", "/workspace/test", false},
		{"NestedPreopen", "/workspace/testdata", "/workspace/testdata", false},
		{"NormalizedPWD", "/workspace/../workspace/testdata/", "/workspace/testdata/", false},
		{"UnmappedPWD", "/no-access", "/no-access", true},
		{"UnmappedNormalizedPWD", "/no-access/../no-access/", "/no-access/", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			args := append([]string{"run"}, wasmtimeFlags...)
			preopens := []string{"--dir=" + wd + "::/workspace", "--dir=" + filepath.Join(wd, "testdata") + "::/workspace/test"}
			if tc.name == "FirstPreopen" {
				preopens[0], preopens[1] = preopens[1], preopens[0]
				args = append(args, "--env=EXPECT_CHDIR=.")
			}
			args = append(args, preopens...)
			args = append(args,
				"--env=PWD="+tc.pwd, "--env=EXPECT_CWD="+tc.cwd,
				"--env=EXPECT_UNMAPPED_CWD="+fmt.Sprint(tc.unmapped), result.Binary)
			output, err := exec.CommandContext(ctx, "wasmtime", args...).CombinedOutput()
			if err != nil {
				t.Fatalf("failed to run: %v\n%s", err, output)
			}
		})
	}
}

func TestWasmtimePreopens(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"None", nil, false},
		{"Root", []string{"--dir=/"}, false},
		{"Custom", []string{"--dir=/host::/custom"}, false},
		{"Tmp", []string{"--dir=/tmp"}, true},
		{"AliasedTmp", []string{"--dir=/host::/tmp"}, true},
		{"SeparateFlag", []string{"--dir", "/host::/tmp"}, true},
		{"TrailingSlash", []string{"--dir=/host::/tmp/"}, true},
		{"LeadingDot", []string{"--dir=/host::/./tmp"}, true},
		{"RepeatedLeadingDot", []string{"--dir=/host::/.//./tmp/"}, true},
		{"RepeatedTrailingSlash", []string{"--dir=/host::/tmp//"}, false},
		{"UnnormalizedGuest", []string{"--dir=/host::/other/../tmp"}, false},
		{"IncompleteFlag", []string{"--dir"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasWasmtimePreopen(tc.args, "/tmp"); got != tc.want {
				t.Fatalf("tmp preopen = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	type directory struct {
		name   string
		target string
	}
	dirs := []directory{{target, target}}
	longTarget := filepath.Join(root, strings.Repeat("x", 240))
	if err := os.Mkdir(longTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	dirs = append(dirs, directory{longTarget, longTarget})
	link := filepath.Join(root, "link")
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("creating junction: %v\n%s", err, output)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	dirs = append(dirs, directory{link, target})
	for _, tc := range dirs {
		resolved, err := resolveDirectory(tc.name)
		if err != nil {
			t.Fatalf("resolve %q: %v", tc.name, err)
		}
		parent, err := os.Stat(filepath.Dir(resolved))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.Stat(root)
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(parent, want) || filepath.Base(resolved) != filepath.Base(tc.target) {
			t.Fatalf("resolved %q to %q, want %q", tc.name, resolved, tc.target)
		}
		if runtime.GOOS == "windows" {
			_, pwd := wasmtimePreopens(resolved, os.TempDir(), true, nil)
			if !strings.HasPrefix(pwd, "/") || strings.Contains(pwd, `\`) {
				t.Fatalf("resolved directory produced invalid guest PWD %q", pwd)
			}
		}
	}
	if _, err := resolveDirectory(filepath.Join(root, "missing")); !os.IsNotExist(err) {
		t.Fatalf("missing directory: %v", err)
	}
}

func TestWasmtimeWorkingDirectory(t *testing.T) {
	type testCase struct {
		name string
		wd   string
		tmp  string
		test bool
		dirs []string
		pwd  string
	}
	tests := []testCase{
		{"Run", "/workspace/package", "/host/tmp", false, []string{"--dir=.", "--dir=/workspace/package", "--dir=/host/tmp::/tmp"}, "/workspace/package"},
		{"Test", "/workspace/package", "/host/tmp", true, []string{"--dir=/"}, "/workspace/package"},
		{"Root", "/", "/host/tmp", true, []string{"--dir=/"}, "/"},
		{"Backslash", `/workspace/a\b`, "/host/tmp", true, []string{"--dir=/"}, `/workspace/a\b`},
	}
	if runtime.GOOS == "windows" {
		tests = []testCase{
			{"Run", `D:\workspace\package`, `C:\Temp`, false, []string{"--dir=.", `--dir=D:\workspace\package::/workspace/package`, `--dir=C:\Temp::/tmp`}, "/workspace/package"},
			{"Test", `D:\workspace\package`, `C:\Temp`, true, []string{`--dir=D:\::/`, `--dir=C:\Temp::/tmp`}, "/workspace/package"},
			{"Root", `D:\`, `C:\Temp`, true, []string{`--dir=D:\::/`, `--dir=C:\Temp::/tmp`}, "/"},
			{"UNC", `\\server\share\package`, `C:\Temp`, true, []string{`--dir=\\server\share\::/`, `--dir=C:\Temp::/tmp`}, "/package"},
			{"UNCRoot", `\\server\share`, `C:\Temp`, true, []string{`--dir=\\server\share\::/`, `--dir=C:\Temp::/tmp`}, "/"},
			{"ExtendedPath", `\\?\D:\workspace\package`, `C:\Temp`, true, []string{`--dir=\\?\D:\::/`, `--dir=C:\Temp::/tmp`}, "/workspace/package"},
			{"ExtendedUNC", `\\?\UNC\server\share\package`, `C:\Temp`, true, []string{`--dir=\\?\UNC\server\share\::/`, `--dir=C:\Temp::/tmp`}, "/package"},
			{"SpacesAndQuotes", `D:\workspace\package's files`, `C:\Temp files`, true, []string{`--dir=D:\::/`, `--dir=C:\Temp files::/tmp`}, "/workspace/package's files"},
		}
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dirs, pwd := wasmtimePreopens(tc.wd, tc.tmp, tc.test, nil)
			if !slices.Equal(dirs, tc.dirs) || pwd != tc.pwd {
				t.Fatalf("preopens = %q, PWD = %q; want %q, %q", dirs, pwd, tc.dirs, tc.pwd)
			}
			custom := []string{"--dir=/custom::/tmp"}
			dirs, pwd = wasmtimePreopens(tc.wd, tc.tmp, tc.test, custom)
			want := tc.dirs
			if !tc.test || runtime.GOOS == "windows" {
				want = want[:len(want)-1]
			}
			if !slices.Equal(dirs, want) || pwd != tc.pwd {
				t.Fatalf("explicit tmp preopen: preopens = %q, PWD = %q; want %q, %q", dirs, pwd, want, tc.pwd)
			}
		})
	}
}

func TestWASITestPreopens(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-target tests disabled")
	}
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "spaces and 'quotes'")
	pkgDir := filepath.Join(dir, "package")
	if err := os.MkdirAll(filepath.Join(pkgDir, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkgNameForTest := pkgDir
	if runtime.GOOS != "windows" {
		pkgNameForTest = filepath.Join(dir, "alias")
		if err := os.Symlink(pkgDir, pkgNameForTest); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{
		"go.mod":              "module example.com/wasi-test-root\n\ngo 1.23\n",
		"parent.txt":          "fixture\n",
		"package/fixture.txt": "fixture\n",
		"package/access_test.go": `package access

import (
	"os"
	"testing"
)

var initialCWD, initialCWDError = os.Getwd()

func TestFileAccess(t *testing.T) {
	if initialCWDError != nil {
		t.Fatal(initialCWDError)
	}
	if initialCWD != os.Getenv("PWD") {
		t.Fatalf("initial cwd = %q, want %q", initialCWD, os.Getenv("PWD"))
	}
	for _, name := range []string{"fixture.txt", "../parent.txt", "/custom/parent.txt"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != "fixture\n" {
			t.Fatalf("read %q: %q, %v", name, data, err)
		}
	}
	if err := os.Chdir("child"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile("../../parent.txt"); err != nil || string(data) != "fixture\n" {
		t.Fatalf("read after chdir: %q, %v", data, err)
	}
	tmp, err := os.CreateTemp("", "wasi-root")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}
}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"wasip1", "wasip2"} {
		for _, tc := range []struct {
			name        string
			compileTest bool
			tmpMount    bool
		}{
			{"Run", false, false},
			{"RunWithTmpMount", false, true},
			{"Test", true, false},
		} {
			pkgName := "testdata/init_multi.go"
			if tc.compileTest {
				pkgName = pkgNameForTest
			}
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				opts := optionsFromTarget(target, sema)
				opts.TestConfig.CompileTestBinary = tc.compileTest
				if tc.compileTest {
					opts.Directory = pkgDir
				}
				emuCheck(t, opts)
				config, err := builder.NewConfig(&opts)
				if err != nil {
					t.Fatal(err)
				}
				custom := "--dir=" + dir + "::/custom"
				mounts := "'" + strings.ReplaceAll(custom, `'`, `'\''`) + "'"
				customTmp := "--dir=" + dir + "::/tmp"
				if tc.tmpMount {
					mounts += " '" + strings.ReplaceAll(customTmp, `'`, `'\''`) + "'"
				}
				config.Target.Emulator = strings.Replace(config.Target.Emulator, " {}", " "+mounts+" {}", 1)
				output := &bytes.Buffer{}
				_, err = buildAndRun(pkgName, config, output, nil, nil, time.Minute, func(cmd *exec.Cmd, _ *builder.BuildResult) error {
					var dirs []string
					for _, arg := range cmd.Args {
						if strings.HasPrefix(arg, "--dir=") {
							dirs = append(dirs, arg)
						}
					}
					guestWD := wd
					mount := wd
					if runtime.GOOS == "windows" {
						volume := filepath.VolumeName(wd)
						guestWD = filepath.ToSlash(wd[len(volume):])
						mount += "::" + guestWD
					}
					want := []string{"--dir=.", "--dir=" + mount}
					if tc.compileTest {
						resolved, err := resolveDirectory(pkgDir)
						if err != nil {
							t.Fatal(err)
						}
						guestWD = filepath.ToSlash(resolved[len(filepath.VolumeName(resolved)):])
						root := "/"
						if runtime.GOOS == "windows" {
							root = filepath.VolumeName(resolved) + `\::/`
						}
						want = []string{"--dir=" + root}
					}
					if (!tc.compileTest || runtime.GOOS == "windows") && !tc.tmpMount {
						want = append(want, "--dir="+os.TempDir()+"::/tmp")
					}
					want = append(want, custom)
					if tc.tmpMount {
						want = append(want, customTmp)
					}
					if !slices.Equal(dirs, want) {
						t.Errorf("preopens = %v, want %v", dirs, want)
					}
					if !slices.Contains(cmd.Args, "--env=PWD="+guestWD) {
						t.Errorf("missing guest PWD %q in %v", guestWD, cmd.Args)
					}
					return cmd.Run()
				})
				if err != nil {
					t.Fatalf("failed to run: %v\n%s", err, output)
				}
			})
		}
	}
}
