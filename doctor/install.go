package doctor

import (
	"os"
	"runtime"
	"strings"

	"tinygo.org/x/go-llvm"
)

type toolInstall struct {
	pkgs map[string]string // package manager to package name
	any  string            // command that works on every OS
	url  string
}

var installs = map[string]toolInstall{
	"openocd": {
		pkgs: map[string]string{"apt": "openocd", "dnf": "openocd", "pacman": "openocd", "brew": "open-ocd"},
		url:  "https://github.com/xpack-dev-tools/openocd-xpack/releases",
	},
	"avrdude": {
		pkgs: map[string]string{"apt": "avrdude", "dnf": "avrdude", "pacman": "avrdude", "brew": "avrdude"},
		url:  "https://github.com/avrdudes/avrdude/releases",
	},
	"dfu-util": {
		pkgs: map[string]string{"apt": "dfu-util", "dnf": "dfu-util", "pacman": "dfu-util", "brew": "dfu-util"},
		url:  "https://dfu-util.sourceforge.net/releases/",
	},
	"bossac": {
		pkgs: map[string]string{"apt": "bossa-cli"},
		url:  "https://github.com/shumatech/BOSSA/releases",
	},
	"bossac_arduino2": {
		url: "https://github.com/arduino/BOSSA/releases",
	},
	"teensy_loader_cli": {
		pkgs: map[string]string{"apt": "teensy-loader-cli", "brew": "teensy_loader_cli"},
		url:  "https://github.com/PaulStoffregen/teensy_loader_cli",
	},
	"micronucleus": {
		url: "https://github.com/micronucleus/micronucleus/releases",
	},
	"pyocd":     {any: "pipx install pyocd"},
	"pymcuprog": {any: "pipx install pymcuprog"},
	"kflash":    {any: "pipx install kflash"},
	"nrfjprog": {
		url: "https://www.nordicsemi.com/Products/Development-tools/nRF-Command-Line-Tools/Download",
	},
	"nrfutil": {
		url: "https://www.nordicsemi.com/Products/Development-tools/nRF-Util",
	},
	"tkey-runapp": {
		url: "https://github.com/tillitis/tkey-devtools/releases",
	},
	"probe-rs": {
		pkgs: map[string]string{"brew": "probe-rs-tools"},
		url:  "https://probe.rs/docs/getting-started/installation/",
	},
	"adb": {
		pkgs: map[string]string{"apt": "adb", "dnf": "android-tools", "pacman": "android-tools", "brew": "--cask android-platform-tools", "winget": "Google.PlatformTools"},
		url:  "https://developer.android.com/tools/releases/platform-tools",
	},
	"gdb": {
		pkgs: map[string]string{"apt": "gdb-multiarch", "dnf": "gdb", "pacman": "gdb", "brew": "gdb"},
		url:  "https://developer.arm.com/downloads/-/arm-gnu-toolchain-downloads",
	},
	"qemu-system-arm": {
		pkgs: map[string]string{"apt": "qemu-system-arm", "dnf": "qemu-system-arm", "pacman": "qemu-system-arm", "brew": "qemu", "winget": "SoftwareFreedomConservancy.QEMU"},
		url:  "https://www.qemu.org/download/",
	},
	"qemu-system-riscv32": {
		pkgs: map[string]string{"apt": "qemu-system-misc", "dnf": "qemu-system-riscv", "pacman": "qemu-system-riscv", "brew": "qemu", "winget": "SoftwareFreedomConservancy.QEMU"},
		url:  "https://www.qemu.org/download/",
	},
	"qemu-system-xtensa": {
		url: "https://github.com/espressif/qemu/releases",
	},
	"simavr": {
		pkgs: map[string]string{"apt": "simavr", "dnf": "simavr"},
		url:  "https://github.com/buserror/simavr",
	},
	"mgba": {
		pkgs: map[string]string{"apt": "mgba-sdl", "dnf": "mgba", "pacman": "mgba-sdl", "brew": "--cask mgba"},
		url:  "https://mgba.io/downloads.html",
	},
	"wasmtime": {
		pkgs: map[string]string{"brew": "wasmtime"},
		url:  "https://docs.wasmtime.dev/cli-install.html",
	},
	"node": {
		pkgs: map[string]string{"apt": "nodejs", "dnf": "nodejs", "pacman": "nodejs", "brew": "node", "winget": "OpenJS.NodeJS"},
		url:  "https://nodejs.org/en/download",
	},
	"wasm-tools": {
		pkgs: map[string]string{"brew": "wasm-tools"},
		url:  "https://github.com/bytecodealliance/wasm-tools/releases",
	},
	"wasm-opt": {
		pkgs: map[string]string{"apt": "binaryen", "dnf": "binaryen", "pacman": "binaryen", "brew": "binaryen"},
		url:  "https://github.com/WebAssembly/binaryen/releases",
	},
}

func init() {
	v, _, _ := strings.Cut(llvm.Version, ".")
	installs["llvm"] = toolInstall{
		pkgs: map[string]string{"apt": "clang-" + v + " lld-" + v, "dnf": "clang lld", "pacman": "clang lld", "brew": "llvm@" + v + " lld"},
		url:  "https://github.com/llvm/llvm-project/releases",
	}
}

// installFix returns the command that installs tool on this host.
func (d *doctor) installFix(tool string) string {
	return installCommand(d.pm, tool)
}

func installCommand(pm, tool string) string {
	t, ok := installs[tool]
	if !ok {
		return "install " + tool + " and add it to PATH"
	}
	if t.any != "" {
		return t.any
	}
	if pkg, ok := t.pkgs[pm]; ok {
		switch pm {
		case "apt", "dnf":
			return "sudo " + pm + " install " + pkg
		case "pacman":
			return "sudo pacman -S " + pkg
		case "brew":
			return "brew install " + pkg
		case "winget":
			return "winget install " + pkg
		}
	}
	return "install " + tool + " from " + t.url
}

// packageManager returns the package manager of this host, or "".
func packageManager() string {
	switch runtime.GOOS {
	case "darwin":
		return "brew"
	case "windows":
		return "winget"
	case "linux":
		data, err := os.ReadFile("/etc/os-release")
		if err != nil {
			return ""
		}
		return osReleaseManager(string(data))
	}
	return ""
}

// osReleaseManager maps the ID and ID_LIKE fields of os-release(5) to a
// package manager.
func osReleaseManager(data string) string {
	var ids []string
	for line := range strings.SplitSeq(data, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && (key == "ID" || key == "ID_LIKE") {
			ids = append(ids, strings.Fields(strings.Trim(value, `"'`))...)
		}
	}
	for _, id := range ids {
		switch id {
		case "debian", "ubuntu":
			return "apt"
		case "fedora", "rhel", "centos":
			return "dnf"
		case "arch":
			return "pacman"
		}
	}
	return ""
}
