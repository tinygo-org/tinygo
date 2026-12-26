package doctor

import (
	"os"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var udevDirs = []string{"/etc/udev/rules.d", "/run/udev/rules.d", "/usr/local/lib/udev/rules.d", "/usr/lib/udev/rules.d", "/lib/udev/rules.d"}

var (
	stlinkIDs   = []string{"0483:3748", "0483:374b", "0483:374e", "0483:374f", "0483:3752", "0483:3753"}
	cmsisDAPIDs = []string{"0d28:0204", "2e8a:000c"}
	jlinkIDs    = []string{"1366:*"}
)

// probeIDs maps an openocd interface, or probe-rs, to USB vendor:product IDs.
var probeIDs = map[string][]string{
	"cmsis-dap":    cmsisDAPIDs,
	"picoprobe":    {"2e8a:0004", "2e8a:000c"},
	"stlink":       stlinkIDs,
	"stlink-v2":    stlinkIDs,
	"stlink-v2-1":  stlinkIDs,
	"jlink":        jlinkIDs,
	"esp_usb_jtag": {"303a:1001"},
	"probe-rs":     slices.Concat(cmsisDAPIDs, stlinkIDs, jlinkIDs),
}

// commandUSBIDs returns the USB IDs that a flash-command opens directly.
func commandUSBIDs(args []string) []string {
	switch args[0] {
	case "dfu-util":
		for i, arg := range args[:len(args)-1] {
			if arg == "-d" || arg == "--device" {
				return dfuDeviceIDs(args[i+1])
			}
		}
		return []string{"0483:df11"} // STM32 system bootloader, AN3156
	case "teensy_loader_cli":
		return []string{"16c0:0478"}
	case "micronucleus":
		return []string{"16d0:0753"}
	case "avrdude":
		if slices.Contains(args, "usbasp") {
			return []string{"16c0:05dc"}
		}
	case "nrfjprog":
		return jlinkIDs
	case "pyocd":
		return probeIDs["probe-rs"]
	}
	return nil
}

// dfuDeviceIDs parses the dfu-util -d value, such as 2341:0069,:0369.
func dfuDeviceIDs(s string) []string {
	var ids []string
	vid := ""
	for part := range strings.SplitSeq(s, ",") {
		v, p, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		if v != "" {
			vid = v
		}
		if vid != "" && p != "" {
			ids = append(ids, strings.ToLower(vid+":"+p))
		}
	}
	return ids
}

var (
	udevVendor  = regexp.MustCompile(`(?:ATTRS?\{idVendor\}|ENV\{ID_VENDOR_ID\})\s*==\s*"([^"]*)"`)
	udevProduct = regexp.MustCompile(`(?:ATTRS?\{idProduct\}|ENV\{ID_MODEL_ID\})\s*==\s*"([^"]*)"`)
	udevName    = regexp.MustCompile(`ATTRS?\{product\}\s*==\s*"([^"]*)"`)
	udevSubsys  = regexp.MustCompile(`\bSUBSYSTEM\s*==\s*"([^"]*)"`)
	udevKernel  = regexp.MustCompile(`\bKERNEL\s*==\s*"([^"]*)"`)
	udevMode    = regexp.MustCompile(`MODE\s*:?=\s*"([0-7]+)"`)
	udevGroup   = regexp.MustCompile(`GROUP\s*:?=\s*"([^"]+)"`)
	udevUaccess = regexp.MustCompile(`TAG\s*\+=\s*"uaccess"`)
)

// udevSeatLate is the systemd rules file that acts on the uaccess tag, so
// only files sorted before it can add the tag.
const udevSeatLate = "73-seat-late.rules"

// udevMatch reports whether a udev(7) match value such as "2e8a" or
// "000[cd]|0004" matches s.
func udevMatch(pattern, s string) bool {
	for alt := range strings.SplitSeq(strings.ToLower(pattern), "|") {
		if ok, _ := path.Match(alt, s); ok {
			return true
		}
	}
	return false
}

// matchesNode reports whether a rule can apply to a node with this subsystem
// and kernel name.
func matchesNode(rule, subsystem, kernel string) bool {
	if m := udevSubsys.FindStringSubmatch(rule); len(m) > 1 && !udevMatch(m[1], subsystem) {
		return false
	}
	m := udevKernel.FindStringSubmatch(rule)
	return len(m) < 2 || udevMatch(m[1], kernel)
}

// ruleMatches reports whether one udev rule matches the device id. Rules for
// other nodes of the device, such as ttyACM0, do not match.
func ruleMatches(rule, id string) bool {
	isDAP := slices.Contains(cmsisDAPIDs, id)
	// USB devices have kernel names like 1-1. CMSIS-DAP v1 probes are opened
	// through hidraw, see openocd src/jtag/drivers/cmsis_dap_usb_hid.c.
	if !matchesNode(rule, "usb", "1-1") &&
		!(isDAP && matchesNode(rule, "hidraw", "hidraw0")) {
		return false
	}
	vid, pid, _ := strings.Cut(id, ":")
	v := udevVendor.FindStringSubmatch(rule)
	p := udevProduct.FindStringSubmatch(rule)
	if v == nil && p == nil && isDAP {
		// The openocd rules match the product name, see contrib/60-openocd.rules.
		n := udevName.FindStringSubmatch(rule)
		return len(n) > 1 && udevMatch(n[1], "cmsis-dap")
	}
	if len(v) < 2 || !udevMatch(v[1], vid) {
		return false
	}
	return p == nil || pid == "*" || udevMatch(p[1], pid)
}

// ruleGivesAccess reports whether a rule in file gives the user read and write
// access. GROUP without MODE means 0660, see systemd src/udev/udev-node.c.
func ruleGivesAccess(rule, file string, inGroup func(string) bool) bool {
	if udevUaccess.MatchString(rule) && filepath.Base(file) < udevSeatLate {
		return true
	}
	mode := uint64(0o600)
	if m := udevMode.FindStringSubmatch(rule); m != nil {
		mode, _ = strconv.ParseUint(m[1], 8, 32)
	} else if udevGroup.MatchString(rule) {
		mode = 0o660
	}
	if mode&0o006 == 0o006 {
		return true
	}
	g := udevGroup.FindStringSubmatch(rule)
	return g != nil && mode&0o060 == 0o060 && inGroup(g[1])
}

// udevFiles returns the rules files udev reads, in the order it reads them.
// A file in an earlier directory hides one with the same name in a later
// directory, and a link to /dev/null masks it, see udev(7) Rules Files.
func udevFiles(dirs []string) []string {
	seen := map[string]bool{}
	var files []string
	for _, dir := range dirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.rules"))
		for _, f := range matches {
			name := filepath.Base(f)
			if seen[name] {
				continue
			}
			seen[name] = true
			if target, err := os.Readlink(f); err == nil && target == "/dev/null" {
				continue
			}
			files = append(files, f)
		}
	}
	slices.SortFunc(files, func(a, b string) int {
		return strings.Compare(filepath.Base(a), filepath.Base(b))
	})
	return files
}

// findUdevRule returns the first rules file with a rule for one of ids. ok
// reports whether that rule gives the user access. A rule that gives access
// is preferred.
func findUdevRule(dirs, ids []string, inGroup func(string) bool) (file, id string, ok bool) {
	for _, f := range udevFiles(dirs) {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(data), "\\\n", "")
		for rule := range strings.SplitSeq(text, "\n") {
			rule = strings.TrimSpace(rule)
			if rule == "" || rule[0] == '#' {
				continue
			}
			for _, i := range ids {
				if !ruleMatches(rule, i) {
					continue
				}
				if ruleGivesAccess(rule, f, inGroup) {
					return f, i, true
				}
				if file == "" {
					file, id = f, i
				}
			}
		}
	}
	return file, id, false
}

// udevRule returns a udev(7) rule file that gives the logged in user access
// to the devices.
func udevRule(ids []string) []string {
	var rules []string
	for _, id := range ids {
		vid, pid, _ := strings.Cut(id, ":")
		subsystem := "usb"
		if slices.Contains(cmsisDAPIDs, id) {
			subsystem = "usb|hidraw"
		}
		rule := `SUBSYSTEM=="` + subsystem + `", ATTRS{idVendor}=="` + vid + `", `
		if pid != "*" {
			rule += `ATTRS{idProduct}=="` + pid + `", `
		}
		rules = append(rules, rule+`MODE="0660", TAG+="uaccess"`)
	}
	return rules
}

func (d *doctor) checkUdev(target, tool string, ids, dirs []string) {
	file, id, ok := findUdevRule(dirs, ids, inGroup)
	if ok {
		d.add("udev", OK, tool+" device "+id+" in "+file, "")
		return
	}
	// The file must sort before 73-seat-late.rules for uaccess to apply.
	name := "/etc/udev/rules.d/70-tinygo-" + target + ".rules"
	var fix strings.Builder
	fix.WriteString("printf '%s\\n' \\\n")
	for _, r := range udevRule(ids) {
		fix.WriteString("  '" + r + "' \\\n")
	}
	fix.WriteString("  | sudo tee " + name + " > /dev/null\n" +
		"sudo udevadm control --reload-rules && sudo udevadm trigger")
	if file != "" {
		d.add("udev", Warn, "the rule for "+tool+" device "+id+" in "+file+" does not give you access, reconnect the device after the fix", fix.String())
		return
	}
	d.add("udev", Fail, "no udev rule for "+tool+" device "+strings.Join(ids, ", ")+", reconnect the device after the fix", fix.String())
}

// serialGroup returns the group that owns serial ports, dialout on Debian
// and Fedora, uucp on Arch.
func serialGroup() string {
	for _, name := range []string{"dialout", "uucp"} {
		if _, err := user.LookupGroup(name); err == nil {
			return name
		}
	}
	return ""
}

func serialGroupFix() string {
	return "sudo usermod -aG " + serialGroup() + " $USER, then log out and back in"
}

// inGroup reports whether this process has the group.
func inGroup(name string) bool {
	g, err := user.LookupGroup(name)
	if err != nil {
		return false
	}
	gids, _ := os.Getgroups()
	return slices.Contains(gids, atoi(g.Gid)) || os.Getegid() == atoi(g.Gid)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (d *doctor) checkSerialGroup() {
	if runtime.GOOS != "linux" {
		return
	}
	group := serialGroup()
	if group == "" {
		return
	}
	if inGroup(group) {
		d.add("serial", OK, "in the "+group+" group", "")
		return
	}
	g, _ := user.LookupGroup(group)
	if u, err := user.Current(); err == nil && g != nil {
		if ids, err := u.GroupIds(); err == nil && slices.Contains(ids, g.Gid) {
			d.add("serial", Warn, "added to the "+group+" group, but this login does not have it yet", "log out and back in")
			return
		}
	}
	d.add("serial", Warn, "not in the "+group+" group, serial ports may not open", serialGroupFix())
}
