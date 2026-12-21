package doctor

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

func TestOSReleaseManager(t *testing.T) {
	tests := []struct {
		data, want string
	}{
		{"ID=ubuntu\nID_LIKE=debian\n", "apt"},
		{"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "apt"},
		{"ID=fedora\n", "dnf"},
		{"ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n", "dnf"},
		{"ID=endeavouros\nID_LIKE=arch\n", "pacman"},
		{"ID=nixos\n", ""},
	}
	for _, tt := range tests {
		if got := osReleaseManager(tt.data); got != tt.want {
			t.Errorf("osReleaseManager(%q) = %q, want %q", tt.data, got, tt.want)
		}
	}
}

func TestInstallCommand(t *testing.T) {
	tests := []struct {
		pm, tool, want string
	}{
		{"apt", "openocd", "sudo apt install openocd"},
		{"pacman", "dfu-util", "sudo pacman -S dfu-util"},
		{"brew", "openocd", "brew install open-ocd"},
		{"apt", "pyocd", "pipx install pyocd"},
		{"dnf", "bossac", "install bossac from https://github.com/shumatech/BOSSA/releases"},
		{"", "avrdude", "install avrdude from https://github.com/avrdudes/avrdude/releases"},
		{"apt", "unknown-tool", "install unknown-tool and add it to PATH"},
	}
	for _, tt := range tests {
		if got := installCommand(tt.pm, tt.tool); got != tt.want {
			t.Errorf("installCommand(%q, %q) = %q, want %q", tt.pm, tt.tool, got, tt.want)
		}
	}
}

func TestDFUDeviceIDs(t *testing.T) {
	got := dfuDeviceIDs("2341:0069,:0369")
	want := []string{"2341:0069", "2341:0369"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRuleMatches(t *testing.T) {
	tests := []struct {
		rule, id string
		want     bool
	}{
		{`ATTRS{idVendor}=="0483", ATTRS{idProduct}=="3748", MODE="660"`, "0483:3748", true},
		{`ATTRS{idVendor}=="0483", ATTRS{idProduct}=="3748", MODE="660"`, "0483:374b", false},
		{`SUBSYSTEM=="usb", ATTR{idVendor}=="2E8A", MODE="0666"`, "2e8a:000c", true},
		{`ATTRS{idVendor}=="2e8a", ATTRS{idProduct}=="000[cd]|0004", TAG+="uaccess"`, "2e8a:0004", true},
		{`ATTRS{idVendor}=="1366", ATTRS{idProduct}=="0101", MODE="0666"`, "1366:*", true},
		{`ENV{ID_VENDOR_ID}=="303a", ENV{ID_MODEL_ID}=="1001", TAG+="uaccess"`, "303a:1001", true},
		{`KERNEL=="ttyACM*", ATTRS{idVendor}=="16c0", MODE="0666"`, "16c0:0478", false},
		{`KERNEL=="hidraw*", SUBSYSTEMS=="usb", ATTRS{idVendor}=="0d28", MODE="0666"`, "0d28:0204", true},
		{`SUBSYSTEM=="hidraw", ATTRS{idVendor}=="2e8a", MODE="0666"`, "2e8a:000c", true},
		{`SUBSYSTEM=="usb", KERNEL=="hidraw*", ATTRS{idVendor}=="0d28", MODE="0666"`, "0d28:0204", false},
		{`KERNEL=="hidraw*", ATTRS{idVendor}=="0483", MODE="0666"`, "0483:3748", false},
		{`ATTRS{product}=="*CMSIS-DAP*", MODE="660", TAG+="uaccess"`, "2e8a:000c", true},
		{`ATTRS{product}=="*CMSIS-DAP*", MODE="660", TAG+="uaccess"`, "0483:3748", false},
		{`ATTRS{product}=="Other*", MODE="660", TAG+="uaccess"`, "0d28:0204", false},
		{`SUBSYSTEM=="tty", ATTRS{idVendor}=="2e8a", MODE="0666"`, "2e8a:000c", false},
		{`SUBSYSTEM=="usb|hidraw", ATTRS{idVendor}=="2e8a", MODE="0666"`, "2e8a:000c", true},
		{`KERNEL=="*", SUBSYSTEMS=="usb", ATTRS{idVendor}=="2e8a", MODE="0666"`, "2e8a:000c", true},
	}
	for _, tt := range tests {
		if got := ruleMatches(tt.rule, tt.id); got != tt.want {
			t.Errorf("ruleMatches(%q, %q) = %v, want %v", tt.rule, tt.id, got, tt.want)
		}
	}
}

func TestRuleGivesAccess(t *testing.T) {
	inPlugdev := func(g string) bool { return g == "plugdev" }
	tests := []struct {
		rule, file string
		want       bool
	}{
		{`MODE="660", GROUP="plugdev", TAG+="uaccess"`, "60-openocd.rules", true},
		{`TAG+="uaccess"`, "99-late.rules", false},
		{`MODE="0666"`, "99-x.rules", true},
		{`MODE="0644"`, "50-x.rules", false},
		{`GROUP="plugdev"`, "50-x.rules", true},
		{`GROUP="dialout"`, "50-x.rules", false},
		{`MODE="0640", GROUP="plugdev"`, "50-x.rules", false},
		{`SYMLINK+="pico"`, "50-x.rules", false},
	}
	for _, tt := range tests {
		if got := ruleGivesAccess(tt.rule, tt.file, inPlugdev); got != tt.want {
			t.Errorf("ruleGivesAccess(%q, %q) = %v, want %v", tt.rule, tt.file, got, tt.want)
		}
	}
}

func writeFile(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindUdevRule(t *testing.T) {
	noGroup := func(string) bool { return false }
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "49-teensy.rules"), "# ATTRS{idVendor}==\"16c0\", MODE=\"0666\"\n"+
		"ATTRS{idVendor}==\"16c0\", \\\n  ATTRS{idProduct}==\"0478\", MODE=\"0666\"\n")
	file, id, ok := findUdevRule([]string{dir}, []string{"16c0:0478"}, noGroup)
	if !ok || id != "16c0:0478" || filepath.Base(file) != "49-teensy.rules" {
		t.Errorf("got %q %q %v", file, id, ok)
	}
	if file, _, _ := findUdevRule([]string{dir}, []string{"16c0:05dc"}, noGroup); file != "" {
		t.Errorf("unexpected match in %s", file)
	}

	writeFile(t, filepath.Join(dir, "50-plugdev.rules"), `ATTRS{idVendor}=="0483", GROUP="plugdev"`+"\n")
	file, _, ok = findUdevRule([]string{dir}, []string{"0483:3748"}, noGroup)
	if ok || filepath.Base(file) != "50-plugdev.rules" {
		t.Errorf("plugdev rule: got %q %v", file, ok)
	}
}

func TestUdevFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("udev is Linux only")
	}
	etc, lib := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(lib, "60-a.rules"), "")
	writeFile(t, filepath.Join(lib, "50-b.rules"), "")
	writeFile(t, filepath.Join(etc, "60-a.rules"), "")
	writeFile(t, filepath.Join(lib, "70-c.rules"), "")
	if err := os.Symlink("/dev/null", filepath.Join(etc, "70-c.rules")); err != nil {
		t.Fatal(err)
	}
	got := udevFiles([]string{etc, lib})
	want := []string{filepath.Join(lib, "50-b.rules"), filepath.Join(etc, "60-a.rules")}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCheckUdevFix(t *testing.T) {
	d := &doctor{}
	d.checkUdev("teensy41", "teensy_loader_cli", []string{"16c0:0478", "1366:*"}, []string{t.TempDir()})
	want := "printf '%s\\n' \\\n" +
		`  'SUBSYSTEM=="usb", ATTRS{idVendor}=="16c0", ATTRS{idProduct}=="0478", MODE="0660", TAG+="uaccess"' \` + "\n" +
		`  'SUBSYSTEM=="usb", ATTRS{idVendor}=="1366", MODE="0660", TAG+="uaccess"' \` + "\n" +
		"  | sudo tee /etc/udev/rules.d/70-tinygo-teensy41.rules > /dev/null\n" +
		"sudo udevadm control --reload-rules && sudo udevadm trigger"
	if len(d.checks) != 1 || d.checks[0].Status != Fail || d.checks[0].Fix != want {
		t.Errorf("got %+v", d.checks)
	}
}

func TestUdevRuleCMSISDAP(t *testing.T) {
	want := []string{`SUBSYSTEM=="usb|hidraw", ATTRS{idVendor}=="0d28", ATTRS{idProduct}=="0204", MODE="0660", TAG+="uaccess"`}
	if got := udevRule([]string{"0d28:0204"}); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCheckFlash(t *testing.T) {
	tests := []struct {
		target, tool string
		ids          []string
	}{
		{"pico", "msd", nil},
		{"arduino", "avrdude", nil},
		{"digispark", "micronucleus", []string{"16d0:0753"}},
		{"teensy41", "teensy_loader_cli", []string{"16c0:0478"}},
		{"arduino-nano33", "bossac", nil},
		{"nucleo-f103rb", "openocd", stlinkIDs},
		{"xiao-esp32c3", "esp32jtag", nil},
		{"wasip1", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			options := &compileopts.Options{Target: tt.target}
			spec, err := compileopts.LoadTarget(options)
			if err != nil {
				t.Fatal(err)
			}
			d := &doctor{}
			tool, ids := d.checkFlash(&compileopts.Config{Options: options, Target: spec})
			if tool != tt.tool || !slices.Equal(ids, tt.ids) {
				t.Errorf("got %q %v, want %q %v", tool, ids, tt.tool, tt.ids)
			}
		})
	}
}

func TestCheckWasmTools(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "wasm-tools")
	t.Setenv("WASMTOOLS", missing)
	tests := []struct {
		target, pkg, world string
		want               bool
	}{
		{"wasip1", "", "", false},
		{"wasip1", "wit", "", false},
		{"wasip1", "wit", "world", true},
		{"wasip2", "", "", true},
		{"wasip3", "", "", true},
	}
	for _, tt := range tests {
		options := &compileopts.Options{Target: tt.target, WITPackage: tt.pkg, WITWorld: tt.world}
		spec, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatal(err)
		}
		d := &doctor{}
		d.checkWasmTools(&compileopts.Config{Options: options, Target: spec})
		if got := Failed(d.checks); got != tt.want {
			t.Errorf("%s package %q world %q: failed %v, want %v", tt.target, tt.pkg, tt.world, got, tt.want)
		}
	}
}

func TestCheckPortHint(t *testing.T) {
	const list = "available ports are /dev/ttyACM0, /dev/ttyACM1"
	tests := []struct {
		err, fix string
	}{
		{"no serial ports available", "connect the board, then"},
		{"multiple serial ports available - use -port flag, " + list, "pass -port"},
		{"unable to search for a default USB device - use -port flag, " + list, "pass -port"},
		{"port you specified 'a,b' does not exist, " + list, "pass -port"},
	}
	for _, tt := range tests {
		d := &doctor{opts: Options{FindPort: func(string, []string) (string, error) {
			return "", errors.New(tt.err)
		}}}
		d.checkPort(&compileopts.Config{Options: &compileopts.Options{}, Target: &compileopts.TargetSpec{}})
		if len(d.checks) != 1 || !strings.HasPrefix(d.checks[0].Fix, tt.fix) {
			t.Errorf("%q: got %v, want fix %q", tt.err, d.checks, tt.fix)
		}
	}
}

func TestPrint(t *testing.T) {
	var buf bytes.Buffer
	Print(&buf, []Check{
		{Name: "go", Status: OK, Detail: "go1.26.1"},
		{Name: "flash", Status: Fail, Detail: "openocd not found in PATH", Fix: "sudo apt install openocd\nsecond line"},
	}, false)
	want := strings.Join([]string{
		"ok    go     go1.26.1",
		"FAIL  flash  openocd not found in PATH",
		"             fix: sudo apt install openocd",
		"                  second line",
		"",
	}, "\n")
	if buf.String() != want {
		t.Errorf("got\n%s\nwant\n%s", buf.String(), want)
	}
}
