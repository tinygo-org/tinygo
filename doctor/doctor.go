// Package doctor checks that the host is set up to build and flash TinyGo
// programs, and gives a command to fix each problem it finds.
package doctor

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/google/shlex"
	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"tinygo.org/x/go-llvm"
)

// Status values of a Check.
const (
	OK   = "ok"
	Warn = "warn"
	Fail = "fail"
)

// Check is the result of one check.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Options configures Run.
type Options struct {
	// Compiler options. Target checks run only when Target is set.
	Compiler *compileopts.Options

	// Port is the -port flag.
	Port string

	// FindPort returns the serial port to use, as tinygo flash picks it.
	FindPort func(port string, usbInterfaces []string) (string, error)

	// FATVolumes returns the names of the mounted FAT volumes.
	FATVolumes func() ([]string, error)
}

type doctor struct {
	opts   Options
	pm     string
	checks []Check
}

func (d *doctor) add(name, status, detail, fix string) {
	d.checks = append(d.checks, Check{Name: name, Status: status, Detail: detail, Fix: fix})
}

// Run runs all checks and returns their results.
func Run(opts Options) []Check {
	d := &doctor{opts: opts, pm: packageManager()}
	goOK := d.checkGo()
	d.checkRoots()
	d.checkLLVM()
	d.checkCache()
	d.checkSerialGroup()
	if opts.Compiler.Target == "" {
		return d.checks
	}
	if !goOK {
		d.add("target", Warn, "target checks skipped until Go is fixed", "")
		return d.checks
	}
	config, err := builder.NewConfig(opts.Compiler)
	if err != nil {
		d.add("target", Fail, err.Error(), "tinygo targets")
		return d.checks
	}
	d.checkTarget(config)
	return d.checks
}

// Failed reports whether any check failed.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// Print writes the checks as text, or as JSON when asJSON is set.
func Print(w io.Writer, checks []Check, asJSON bool) {
	if asJSON {
		out, _ := json.MarshalIndent(checks, "", "  ")
		fmt.Fprintln(w, string(out))
		return
	}
	width := 0
	for _, c := range checks {
		width = max(width, len(c.Name))
	}
	for _, c := range checks {
		status := c.Status
		if status == Fail {
			status = "FAIL"
		}
		fmt.Fprintf(w, "%-4s  %-*s  %s\n", status, width, c.Name, c.Detail)
		if c.Fix == "" {
			continue
		}
		indent := strings.Repeat(" ", width+8)
		for i, line := range strings.Split(c.Fix, "\n") {
			if i == 0 {
				fmt.Fprintf(w, "%sfix: %s\n", indent, line)
			} else {
				fmt.Fprintf(w, "%s     %s\n", indent, line)
			}
		}
	}
}

func (d *doctor) checkGo() bool {
	minMinor := compileopts.MinimumGoMinorVersion
	maxMinor := compileopts.MaximumGoMinorVersion
	if runtime.Compiler != "tinygo" {
		if _, buildMinor, _, err := goenv.Parse(runtime.Version()); err == nil {
			maxMinor = min(maxMinor, buildMinor)
		}
	}
	install := fmt.Sprintf("go install golang.org/dl/go1.%d.0@latest && go1.%d.0 download\nexport GOROOT=$(go1.%d.0 env GOROOT)", maxMinor, maxMinor, maxMinor)
	version, err := goenv.GorootVersionString()
	if err != nil {
		d.add("go", Fail, err.Error(), "install Go 1."+strconv.Itoa(maxMinor)+" from https://go.dev/dl/ and add it to PATH")
		return false
	}
	major, minor, _, err := goenv.Parse(version)
	if err != nil {
		d.add("go", Fail, err.Error(), install)
		return false
	}
	detail := version + " in " + goenv.Get("GOROOT")
	if major != 1 || minor < minMinor || minor > maxMinor {
		d.add("go", Fail, fmt.Sprintf("%s, need go1.%d through go1.%d", detail, minMinor, maxMinor), install)
		return false
	}
	d.add("go", OK, detail, "")
	return true
}

func (d *doctor) checkRoots() {
	root := goenv.Get("TINYGOROOT")
	for _, dir := range []string{"src", "targets"} {
		if _, err := os.Stat(filepath.Join(root, dir)); err != nil {
			d.add("tinygoroot", Fail, root+" has no "+dir+" directory", "reinstall TinyGo, see https://tinygo.org/getting-started/install/\nor set TINYGOROOT to the TinyGo source directory")
			return
		}
	}
	d.add("tinygoroot", OK, root, "")
}

func (d *doctor) checkLLVM() {
	if builder.HasBuiltinTools() {
		d.add("llvm", OK, "LLVM "+llvm.Version+", clang and lld built in", "")
		return
	}
	if _, err := builder.LookupCommand("clang"); err != nil {
		d.add("llvm", Fail, "LLVM "+llvm.Version+", clang not found", d.installFix("llvm"))
		return
	}
	d.add("llvm", OK, "LLVM "+llvm.Version+", external clang found", "")
}

// checkLinker checks the external LLVM linker the target uses.
func (d *doctor) checkLinker(config *compileopts.Config) {
	linker := config.Target.Linker
	if builder.HasBuiltinTools() || (linker != "ld.lld" && linker != "wasm-ld") {
		return
	}
	path, err := builder.LookupCommand(linker)
	if err != nil {
		d.add("linker", Fail, linker+" not found", d.installFix("llvm"))
		return
	}
	d.add("linker", OK, linker+" at "+path, "")
}

func (d *doctor) checkCache() {
	dir := goenv.Get("GOCACHE")
	err := os.MkdirAll(dir, 0o777)
	if err == nil {
		var f *os.File
		f, err = os.CreateTemp(dir, "doctor-*")
		if err == nil {
			f.Close()
			os.Remove(f.Name())
		}
	}
	if err != nil {
		d.add("cache", Fail, dir+" is not writable", "sudo chown -R $USER "+dir)
		return
	}
	d.add("cache", OK, dir, "")
}

func (d *doctor) checkTarget(config *compileopts.Config) {
	d.add("target", OK, d.opts.Compiler.Target+" ("+config.Triple()+")", "")
	d.checkLinker(config)
	tool, usb := d.checkFlash(config)
	d.checkEmulator(config, tool == "")
	if strings.HasPrefix(config.Triple(), "wasm32") {
		d.checkWasmOpt()
		d.checkWasmTools(config)
	}
	if runtime.GOOS == "linux" && len(usb) > 0 {
		d.checkUdev(targetName(d.opts.Compiler.Target), tool, usb, udevDirs)
	}
	if usesSerial(config) {
		d.checkPort(config)
	}
}

// checkFlash checks the flash tool and returns its name and the USB IDs it
// opens directly, or "" if the target cannot be flashed.
func (d *doctor) checkFlash(config *compileopts.Config) (string, []string) {
	method, iface := config.Programmer()
	switch method {
	case "", "command":
		if config.Target.FlashCommand == "" {
			return "", nil
		}
		args, err := shlex.Split(config.Target.FlashCommand)
		if err != nil || len(args) == 0 {
			d.add("flash", Fail, "cannot parse flash-command", "")
			return "", nil
		}
		d.lookTool("flash", args[0], Fail)
		return args[0], commandUSBIDs(args)
	case "openocd":
		if _, err := config.OpenOCDConfiguration(); err != nil {
			d.add("flash", Fail, err.Error(), "")
			return "", nil
		}
		d.lookTool("flash", "openocd", Fail)
		return "openocd", probeIDs[iface]
	case "probe-rs", "adb":
		d.lookTool("flash", method, Fail)
		if method == "probe-rs" {
			return method, probeIDs["probe-rs"]
		}
		return method, nil
	case "bmp":
		gdb, err := config.Target.LookupGDB()
		if err != nil {
			d.add("flash", Fail, err.Error(), d.installFix("gdb"))
			return "", nil
		}
		d.add("flash", OK, "bmp with "+gdb, "")
		return "bmp", nil
	case "msd":
		d.checkVolume(config.Target.FlashVolume)
		return "msd", nil
	case "esp32flash", "esp32jtag":
		d.add("flash", OK, method+" is built in", "")
		return method, nil
	}
	return "", nil
}

func (d *doctor) lookTool(name, tool, status string) {
	path, err := exec.LookPath(tool)
	if err != nil {
		d.add(name, status, tool+" not found in PATH", d.installFix(tool))
		return
	}
	d.add(name, OK, tool+" at "+path, "")
}

func (d *doctor) checkVolume(volumes []string) {
	want := strings.Join(volumes, " or ")
	if d.opts.FATVolumes != nil {
		if mounted, err := d.opts.FATVolumes(); err == nil {
			for _, m := range mounted {
				for _, v := range volumes {
					if m == v {
						d.add("flash", OK, "copies to volume "+v+", mounted", "")
						return
					}
				}
			}
		}
	}
	d.add("flash", OK, "copies to volume "+want+", no tool needed", "")
}

func (d *doctor) checkEmulator(config *compileopts.Config, noFlash bool) {
	if config.Target.Emulator == "" {
		return
	}
	// Missing emulator matters most when it is the only way to run.
	status := Warn
	if noFlash {
		status = Fail
	}
	d.lookTool("emulator", config.EmulatorName(), status)
}

func (d *doctor) checkWasmOpt() {
	var paths []string
	if path := os.Getenv("WASMOPT"); path != "" {
		paths = append(paths, path)
	} else {
		root := goenv.Get("TINYGOROOT")
		for _, dir := range []string{"bin", "build"} {
			path := filepath.Join(root, dir, "wasm-opt")
			if runtime.GOOS == "windows" {
				path += ".exe"
			}
			if _, err := os.Stat(path); err == nil {
				paths = append(paths, path)
			}
		}
		if path, err := exec.LookPath("wasm-opt"); err == nil {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		d.add("wasm-opt", Fail, "wasm-opt not found in PATH", d.installFix("wasm-opt"))
		return
	}
	var errs []string
	for _, path := range paths {
		err := goenv.WasmOptCheckVersion(path)
		if err == nil {
			d.add("wasm-opt", OK, path, "")
			return
		}
		errs = append(errs, path+": "+err.Error())
	}
	d.add("wasm-opt", Fail, "no usable wasm-opt, "+strings.Join(errs, ", "), d.installFix("wasm-opt"))
}

// checkWasmTools checks wasm-tools, which the build runs when the target or the
// flags set both a WIT package and a WIT world.
func (d *doctor) checkWasmTools(config *compileopts.Config) {
	if (config.Target.WITPackage == "" && config.Options.WITPackage == "") ||
		(config.Target.WITWorld == "" && config.Options.WITWorld == "") {
		return
	}
	tool := goenv.Get("WASMTOOLS")
	path, err := exec.LookPath(tool)
	if err != nil {
		d.add("wasm-tools", Fail, tool+" not found", d.installFix("wasm-tools"))
		return
	}
	d.add("wasm-tools", OK, path, "")
}

// usesSerial reports whether flashing or monitoring the target opens a
// serial port.
func usesSerial(config *compileopts.Config) bool {
	method, _ := config.Programmer()
	return strings.Contains(config.Target.FlashCommand, "{port}") ||
		method == "esp32flash" || method == "esp32jtag" ||
		config.Target.PortReset == "true" || len(config.Target.SerialPort) > 0
}

func (d *doctor) checkPort(config *compileopts.Config) {
	if d.opts.FindPort == nil {
		return
	}
	port, err := d.opts.FindPort(d.opts.Port, config.Target.SerialPort)
	if err != nil {
		fix := "connect the board, then run tinygo ports"
		if strings.Contains(err.Error(), "available ports are") {
			fix = "pass -port with one of the ports listed, or connect the board"
		}
		d.add("port", Warn, err.Error(), fix)
		return
	}
	if runtime.GOOS != "windows" {
		if _, err := os.Stat(port); err != nil {
			d.add("port", Fail, port+" does not exist", "connect the board, then run tinygo ports")
			return
		}
	}
	if err := checkAccess(port); err != nil {
		fix := "sudo chmod a+rw " + port
		if g := portGroup(port); g != "" && g != "root" {
			fix = "sudo usermod -aG " + g + " $USER, then log out and back in"
		}
		d.add("port", Fail, port+" is not readable and writable", fix)
		return
	}
	d.add("port", OK, port, "")
}

func targetName(target string) string {
	return strings.TrimSuffix(filepath.Base(target), ".json")
}
