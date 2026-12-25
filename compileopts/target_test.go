package compileopts

import (
	"encoding/csv"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLoadTarget_Opt(t *testing.T) {
	for _, tc := range []struct {
		json string
		want string
	}{
		{`{"llvm-target": "x86_64"}`, "opt is not set"},
		{`{"llvm-target": "x86_64", "opt": "3"}`, `invalid opt "3"`},
	} {
		path := filepath.Join(t.TempDir(), "custom.json")
		if err := os.WriteFile(path, []byte(tc.json), 0o666); err != nil {
			t.Fatal(err)
		}
		_, err := LoadTarget(&Options{Target: path})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("LoadTarget(%s) = %v, want %q", tc.json, err, tc.want)
		}
	}
}

func TestEmulator(t *testing.T) {
	for _, test := range []bool{false, true} {
		for _, tc := range []struct {
			name     string
			template string
			want     []string
		}{
			{"wasmtime", "wasmtime run --dir={tmpDir}::/tmp {}", []string{"wasmtime", "run", "--dir=" + os.TempDir() + "::/tmp", "program.wasm"}},
			{"wasmtime-windows-path", `wasmtime run '--dir=C:\Temp files\package::/custom' {}`, []string{"wasmtime", "run", `--dir=C:\Temp files\package::/custom`, "program.wasm"}},
			{"wazero", "wazero run -mount={tmpDir}:/tmp {}", []string{"wazero", "run", "-mount=" + os.TempDir() + ":/tmp", "program.wasm"}},
			{"qemu", "qemu-system-arm -kernel {} -chardev file,path={tmpDir}/output", []string{"qemu-system-arm", "-kernel", "program.wasm", "-chardev", "file,path=" + os.TempDir() + "/output"}},
		} {
			mode := "Run"
			if test {
				mode = "Test"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				config := Config{
					Target:     &TargetSpec{Emulator: tc.template},
					TestConfig: TestConfig{CompileTestBinary: test},
				}
				got, err := config.Emulator("", "program.wasm")
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("emulator = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestLoadTarget(t *testing.T) {
	_, err := LoadTarget(&Options{Target: "arduino"})
	if err != nil {
		t.Error("LoadTarget test failed:", err)
	}

	_, err = LoadTarget(&Options{Target: "notexist"})
	if err == nil {
		t.Error("LoadTarget should have failed with non existing target")
	}

	if !errors.Is(err, fs.ErrNotExist) {
		t.Error("LoadTarget failed for wrong reason:", err)
	}
}

func TestGetTargetSpecs_InheritableOnlyTargetsExcluded(t *testing.T) {
	specs, err := GetTargetSpecs("testdata")
	if err != nil {
		t.Fatal("GetTargetSpecs failed:", err)
	}
	if _, ok := specs["chip"]; ok {
		t.Error("inheritable-only target chip should not appear in GetTargetSpecs")
	}
	if _, ok := specs["board"]; !ok {
		t.Error("target board should appear in GetTargetSpecs")
	}
}

func TestLoadTarget_InheritableOnlyTargetStillLoadable(t *testing.T) {
	_, err := LoadTarget(&Options{Target: "testdata/targets/chip.json"})
	if err != nil {
		t.Errorf("LoadTarget should still load inheritable-only target chip: %v", err)
	}
}

func TestLoadTarget_FirmwareExtensionsInherited(t *testing.T) {
	for _, target := range []string{"pico", "pico2"} {
		t.Run(target, func(t *testing.T) {
			spec, err := LoadTarget(&Options{Target: target})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{".elf", ".hex", ".uf2"}
			if !slices.Equal(spec.FirmwareExts, want) {
				t.Errorf("firmware extensions = %v, want %v", spec.FirmwareExts, want)
			}
			config := &Config{
				Options: &Options{Target: target},
				Target:  spec,
			}
			err = config.ValidateOutputExtension(".bin")
			wantErr := "target " + target + " does not support firmware output extension .bin; use .elf, .hex, or .uf2"
			if err == nil || err.Error() != wantErr {
				t.Errorf("ValidateOutputExtension(.bin) error = %v, want %q", err, wantErr)
			}
		})
	}
}

func TestLoadPY32ConcreteTargets(t *testing.T) {
	file, err := os.Open("../tools/gen-py32-targets/devices.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records[1:] {
		part, core := record[0], record[2]
		t.Run(part, func(t *testing.T) {
			spec, err := LoadTarget(&Options{Target: part})
			if err != nil {
				t.Fatal(err)
			}
			if spec.LinkerScript == "" {
				t.Error("concrete target has no linker script")
			}
			wantCPU := "cortex-m0plus"
			if core == "m4" {
				wantCPU = "cortex-m4"
			}
			if spec.CPU != wantCPU {
				t.Errorf("CPU is %q, want %q", spec.CPU, wantCPU)
			}
		})
	}
}

func TestOverrideProperties(t *testing.T) {
	baseAutoStackSize := true
	base := &TargetSpec{
		GOOS:             "baseGoos",
		CPU:              "baseCpu",
		CFlags:           []string{"-base-foo", "-base-bar"},
		BuildTags:        []string{"bt1", "bt2"},
		DefaultStackSize: 42,
		AutoStackSize:    &baseAutoStackSize,
	}
	childAutoStackSize := false
	child := &TargetSpec{
		GOOS:             "",
		CPU:              "chlidCpu",
		CFlags:           []string{"-child-foo", "-child-bar"},
		AutoStackSize:    &childAutoStackSize,
		DefaultStackSize: 64,
	}

	base.overrideProperties(child)

	if base.GOOS != "baseGoos" {
		t.Errorf("Overriding failed : got %v", base.GOOS)
	}
	if base.CPU != "chlidCpu" {
		t.Errorf("Overriding failed : got %v", base.CPU)
	}
	if !reflect.DeepEqual(base.CFlags, []string{"-base-foo", "-base-bar", "-child-foo", "-child-bar"}) {
		t.Errorf("Overriding failed : got %v", base.CFlags)
	}
	if !reflect.DeepEqual(base.BuildTags, []string{"bt1", "bt2"}) {
		t.Errorf("Overriding failed : got %v", base.BuildTags)
	}
	if *base.AutoStackSize != false {
		t.Errorf("Overriding failed : got %v", base.AutoStackSize)
	}
	if base.DefaultStackSize != 64 {
		t.Errorf("Overriding failed : got %v", base.DefaultStackSize)
	}

	baseAutoStackSize = true
	base = &TargetSpec{
		AutoStackSize:    &baseAutoStackSize,
		DefaultStackSize: 42,
	}
	child = &TargetSpec{
		AutoStackSize:    nil,
		DefaultStackSize: 0,
	}
	base.overrideProperties(child)
	if *base.AutoStackSize != true {
		t.Errorf("Overriding failed : got %v", base.AutoStackSize)
	}
	if base.DefaultStackSize != 42 {
		t.Errorf("Overriding failed : got %v", base.DefaultStackSize)
	}

}

func TestOverridePropertiesFirmwareExtensions(t *testing.T) {
	base := &TargetSpec{FirmwareExts: []string{".uf2"}}
	child := &TargetSpec{FirmwareExts: []string{".hex"}}

	if err := base.overrideProperties(child); err != nil {
		t.Fatal(err)
	}
	want := []string{".uf2", ".hex"}
	if !slices.Equal(base.FirmwareExts, want) {
		t.Errorf("firmware extensions = %v, want %v", base.FirmwareExts, want)
	}
}

func TestConfigLinkerFlavor(t *testing.T) {
	tests := []struct {
		name   string
		target *TargetSpec
		goos   string
		want   string
	}{
		{
			name:   "default gnu",
			target: &TargetSpec{},
			goos:   "linux",
			want:   "gnu",
		},
		{
			name:   "default coff",
			target: &TargetSpec{},
			goos:   "windows",
			want:   "coff",
		},
		{
			name:   "default darwin",
			target: &TargetSpec{},
			goos:   "darwin",
			want:   "darwin",
		},
		{
			name: "target override",
			target: &TargetSpec{
				LinkerFlavor: "coff",
			},
			goos: "linux",
			want: "coff",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.target.GOOS = tc.goos
			config := &Config{
				Options: &Options{},
				Target:  tc.target,
			}
			if got := config.LinkerFlavor(); got != tc.want {
				t.Fatalf("LinkerFlavor() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConfigPanicUnwind(t *testing.T) {
	tests := []struct {
		name    string
		options Options
		target  TargetSpec
		want    string
	}{
		{
			name:   "native defaults to setjmp",
			target: TargetSpec{Triple: "x86_64-unknown-linux"},
			want:   "setjmp",
		},
		{
			name:   "riscv64 defaults to setjmp",
			target: TargetSpec{Triple: "riscv64-unknown-unknown"},
			want:   "setjmp",
		},
		{
			name:   "xtensa defaults to setjmp",
			target: TargetSpec{Triple: "xtensa-unknown-unknown"},
			want:   "setjmp",
		},
		{
			name:    "explicit command line opt in",
			options: Options{PanicUnwind: "explicit"},
			target:  TargetSpec{Triple: "riscv64-unknown-unknown"},
			want:    "explicit",
		},
		{
			name:    "auto overrides target opt in",
			options: Options{PanicUnwind: "auto"},
			target:  TargetSpec{Triple: "riscv64-unknown-unknown", PanicUnwind: "explicit"},
			want:    "setjmp",
		},
		{
			name:    "asyncify enables unwinding",
			options: Options{Scheduler: "asyncify"},
			target:  TargetSpec{Triple: "wasm32-unknown-unknown", PanicUnwind: "auto"},
			want:    "asyncify",
		},
		{
			name:    "none disables asyncify unwinding",
			options: Options{Scheduler: "asyncify", PanicUnwind: "none"},
			target:  TargetSpec{Triple: "wasm32-unknown-unknown"},
			want:    "none",
		},
		{
			name:    "none disables setjmp unwinding",
			options: Options{PanicUnwind: "none"},
			target:  TargetSpec{Triple: "x86_64-unknown-linux"},
			want:    "none",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			config := Config{Options: &tc.options, Target: &tc.target}
			if got := config.PanicUnwind(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoadTargetUSBSerial(t *testing.T) {
	// Custom targets may predate the machine.usbserial tag.
	custom := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(custom, []byte(`{"inherits":["riscv32"],"build-tags":["esp32c3","esp","machine.uart"]}`), 0o666); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		serial string
		tags   []string
		want   string
	}{
		{"bluepill", "usb", nil, "-serial=usb is not supported for bluepill"},
		{"arduino", "usb", nil, "-serial=usb is not supported for arduino"},
		{"arduino-uno-r4-minima", "usb", nil, "-serial=usb is not supported for arduino-uno-r4-minima"},
		{"py32f403xc", "usb", []string{"py32f403_usb"}, "-serial=usb is not supported for py32f403xc"},
		{"bluepill", "", nil, ""},
		{"arduino-uno-r4-minima", "", nil, ""},
		{"wasm", "usb", nil, ""},
		{custom, "usb", nil, ""},
		{"py32f403xc", "none", []string{"py32f403_usb"}, ""},
		{"pico", "usb", nil, ""},
		{"esp32c3-12f", "usb", nil, ""},
		{"m5stamp-c3", "usb", nil, ""},
		{"esp32s3-generic", "usb", []string{"usbotg"}, ""},
		{"arduino-nano-r4", "usb", nil, ""},
		{"arduino-uno-r4-wifi", "usb", nil, ""},
	} {
		_, err := LoadTarget(&Options{Target: tc.target, Serial: tc.serial, Tags: tc.tags})
		var got string
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("LoadTarget(%s, serial=%q, tags=%v) = %q, want %q", tc.target, tc.serial, tc.tags, got, tc.want)
		}
	}
}

func TestLoadTargetLibc(t *testing.T) {
	tests := []struct {
		name    string
		options Options
	}{
		{"glibc with a target", Options{Target: "arduino", Libc: "glibc"}},
		{"musl with a target", Options{Target: "wasip1", Libc: "musl"}},
		{"glibc on windows", Options{GOOS: "windows", GOARCH: "amd64", Libc: "glibc"}},
		{"glibc on 386", Options{GOOS: "linux", GOARCH: "386", Libc: "glibc"}},
		{"glibc on arm", Options{GOOS: "linux", GOARCH: "arm", GOARM: "6", Libc: "glibc"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadTarget(&tc.options); err == nil {
				t.Errorf("LoadTarget should reject -libc=%s", tc.options.Libc)
			}
		})
	}

	if _, err := LoadTarget(&Options{GOOS: "linux", GOARCH: "amd64", Libc: "musl"}); err != nil {
		t.Errorf("LoadTarget should accept -libc=musl on linux/amd64: %v", err)
	}
}

func TestGlibcLibDirs(t *testing.T) {
	tests := []struct {
		goarch, hostGOARCH string
		want               []string
	}{
		{"amd64", "amd64", []string{"/usr/lib/x86_64-linux-gnu", "/usr/lib64", "/usr/lib"}},
		{"arm64", "arm64", []string{"/usr/lib/aarch64-linux-gnu", "/usr/lib64", "/usr/lib"}},
		{"arm64", "amd64", []string{"/usr/lib/aarch64-linux-gnu"}},
		{"amd64", "arm64", []string{"/usr/lib/x86_64-linux-gnu"}},
	}
	for _, tc := range tests {
		got := glibcLibDirs(tc.goarch, tc.hostGOARCH)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("glibcLibDirs(%q, %q) = %v, want %v", tc.goarch, tc.hostGOARCH, got, tc.want)
		}
	}
}

func TestGlibcLinkLibraries(t *testing.T) {
	for _, goarch := range []string{"amd64", "arm64"} {
		t.Run(goarch, func(t *testing.T) {
			if _, err := GlibcLibDir(goarch); err != nil {
				t.Skip(err)
			}
			target, err := LoadTarget(&Options{GOOS: "linux", GOARCH: goarch, Libc: "glibc"})
			if err != nil {
				t.Fatal(err)
			}
			for _, library := range []string{"-lm", "-lpthread"} {
				if !slices.Contains(target.LDFlags, library) {
					t.Errorf("glibc linker flags %v do not contain %s", target.LDFlags, library)
				}
			}
		})
	}
}

func TestOverridePropertiesIntGlobals(t *testing.T) {
	parent := map[string]map[string]uint64{"runtime": {"a": 16, "b": 32}}
	base := &TargetSpec{IntGlobals: parent}
	child := &TargetSpec{IntGlobals: map[string]map[string]uint64{
		"runtime": {"b": 4},
		"machine": {"c": 8},
	}}

	if err := base.overrideProperties(child); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]uint64{
		"runtime": {"a": 16, "b": 4},
		"machine": {"c": 8},
	}
	if !reflect.DeepEqual(base.IntGlobals, want) {
		t.Errorf("int globals = %v, want %v", base.IntGlobals, want)
	}
	if parent["runtime"]["b"] != 32 {
		t.Errorf("parent int globals changed to %v", parent)
	}
}
