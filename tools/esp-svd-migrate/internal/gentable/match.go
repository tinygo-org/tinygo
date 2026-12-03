package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A rule rewrites one selector expression, in gofmt -r syntax. A rule with an
// empty replacement records an old name that has no equivalent. A rule with a
// type applies only if the wildcard x has that old device/esp type.
type rule struct {
	kind        string // "rule", "keep", "none" or "ambiguous"
	typ         string
	pattern     string
	replacement string
}

// target is a new identifier that an old identifier maps to.
type target struct {
	typ  string // struct type for members, "" otherwise
	path string
}

// index maps keys of new identifiers to the identifiers.
type index map[string][]target

// elemSep separates the new method path from the array index in the target
// of an old method that maps to one element of an indexed method.
const elemSep = "\x00"

func (ix index) add(key string, t target) {
	for _, x := range ix[key] {
		if x == t {
			return
		}
	}
	ix[key] = append(ix[key], t)
}

func memberKey(m member, base uint64) string {
	if m.method == "" {
		return fmt.Sprintf("R:%x", base+m.offset)
	}
	// An indexed method takes an extra argument, so it only matches another
	// indexed method.
	return fmt.Sprintf("M:%s:%x:%x:%t", m.method, base+m.offset, m.mask, m.indexed)
}

func constKey(c constant, abs uint64) string {
	switch c.kind {
	case "pos":
		return fmt.Sprintf("C:pos:%x:%x", abs, c.value)
	case "msk":
		return fmt.Sprintf("C:msk:%x:%x", abs, c.value)
	case "bit":
		return fmt.Sprintf("C:bit:%x:%x", abs, c.mask)
	}
	return fmt.Sprintf("C:enum:%x:%x:%x", abs, c.mask, c.value)
}

// constAddrs returns the absolute addresses of the register that a constant
// header names. A header such as "CH.CONF0" names every element of the CH
// cluster array.
func constAddrs(d *device, c constant) []uint64 {
	var owner *peripheral
	for _, p := range d.peripherals {
		if p.name == c.peripheral {
			owner = p
			break
		}
	}
	if owner == nil {
		return nil
	}
	ti := d.types[owner.typ]
	if ti == nil {
		return nil
	}
	parts := strings.Split(c.register, ".")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p) + `(\[\d+\])?`
		// gen-device-svd writes the constants of a numbered register series
		// such as CORE_0_INTR_MAP0, CORE_0_INTR_MAP1 once, under the first
		// register, and names them after the series without the number.
		if i == len(parts)-1 {
			short := strings.TrimRight(p, "0123456789")
			if short != p && !strings.Contains(c.name, "_"+p+"_") && strings.Contains(c.name, "_"+short+"_") {
				parts[i] = regexp.QuoteMeta(short) + `\d+(\[\d+\])?`
			}
		}
	}
	re := regexp.MustCompile(`^` + strings.Join(parts, `\.`) + `$`)
	var out []uint64
	for _, m := range ti.members {
		if m.method == "" && re.MatchString(m.path) {
			out = append(out, owner.base+m.offset)
		}
	}
	return out
}

// firstAddr returns the address of element 0 for a constant header.
func firstAddr(d *device, c constant) (uint64, bool) {
	addrs := constAddrs(d, c)
	if len(addrs) == 0 {
		return 0, false
	}
	sort.Slice(addrs, func(i, j int) bool { return addrs[i] < addrs[j] })
	return addrs[0], true
}

// buildRules matches every identifier of the old device to the new device by
// register address and field mask.
func buildRules(old, new *device) []rule {
	var rules []rule

	// Peripheral variables and their types, by base address. Several
	// peripherals can share a base, such as INTERRUPT_CORE0 and
	// INTERRUPT_CORE1 on the ESP32-S3, so prefer the one with the old name.
	newByBase := map[uint64][]*peripheral{}
	newNames := map[string]bool{}
	for _, p := range new.peripherals {
		newByBase[p.base] = append(newByBase[p.base], p)
		newNames[p.name] = true
	}
	newAt := func(p *peripheral) *peripheral {
		at := newByBase[p.base]
		for _, np := range at {
			if np.name == p.name {
				return np
			}
		}
		if len(at) == 0 {
			return nil
		}
		return at[0]
	}
	typeMap := map[string]map[string]bool{}
	for _, p := range old.peripherals {
		np := newAt(p)
		switch {
		case np == nil:
			if !newNames[p.name] {
				rules = append(rules, rule{"none", "", "esp." + p.name, ""})
			}
		case np.name != p.name:
			rules = append(rules, rule{"rule", "", "esp." + p.name, "esp." + np.name})
		}
		if np != nil {
			if typeMap[p.typ] == nil {
				typeMap[p.typ] = map[string]bool{}
			}
			typeMap[p.typ][np.typ] = true
		}
	}
	for ot, nts := range typeMap {
		if len(nts) != 1 {
			continue
		}
		for nt := range nts {
			if nt != ot {
				rules = append(rules, rule{"rule", "", "esp." + ot, "esp." + nt})
			}
		}
	}

	// Index the registers and methods of every new peripheral.
	ix := index{}
	for _, p := range new.peripherals {
		ti := new.types[p.typ]
		if ti == nil {
			continue
		}
		for _, m := range ti.members {
			ix.add(memberKey(m, p.base), target{p.typ, m.path})
		}
	}

	// Index the indexed methods of every new peripheral by the address of
	// each array element.
	eix := index{}
	for _, p := range new.peripherals {
		ti := new.types[p.typ]
		if ti == nil {
			continue
		}
		for _, m := range ti.elems {
			key := fmt.Sprintf("E:%s:%x:%x", m.method, p.base+m.offset, m.mask)
			eix.add(key, target{p.typ, m.path + elemSep + strconv.Itoa(m.elem)})
		}
	}

	// Map each member path of each old peripheral type.
	type mapping struct {
		periph string
		typ    string
		to     string // new path, or "" if none
	}
	byPath := map[string][]mapping{}
	seenType := map[string]bool{}
	for _, p := range old.peripherals {
		ti := old.types[p.typ]
		if ti == nil || seenType[p.typ] {
			continue
		}
		seenType[p.typ] = true
		np := newAt(p)
		lookup := func(m member) string {
			cands := ix[memberKey(m, p.base)]
			for _, c := range cands {
				if np != nil && c.typ == np.typ {
					return c.path
				}
			}
			if len(cands) == 1 {
				return cands[0].path
			}
			return ""
		}
		regTo := map[uint64]string{}
		for _, m := range ti.members {
			if m.method == "" {
				regTo[m.offset] = lookup(m)
			}
		}
		for _, m := range ti.members {
			to := lookup(m)
			// A whole register method can use the register's own Set or Get
			// method if the new register no longer has a whole register method.
			if to == "" && m.method != "" && !m.indexed && fullMask(m.mask) && !strings.Contains(m.path, "[") && regTo[m.offset] != "" {
				to = regTo[m.offset] + "." + m.method
			}
			// A method of one register of a list maps to the indexed
			// method of the array, with the element as the index.
			if to == "" && m.method != "" && !m.indexed {
				cands := eix[fmt.Sprintf("E:%s:%x:%x", m.method, p.base+m.offset, m.mask)]
				for _, c := range cands {
					if np != nil && c.typ == np.typ {
						to = c.path
					}
				}
				if to == "" && len(cands) == 1 {
					to = cands[0].path
				}
			}
			for _, q := range old.peripherals {
				if q.typ == p.typ {
					byPath[m.path] = append(byPath[m.path], mapping{q.name, p.typ, to})
				}
			}
		}
	}
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, path := range paths {
		ms := byPath[path]
		same := true
		for _, m := range ms[1:] {
			if m.to != ms[0].to {
				same = false
			}
		}
		if same {
			if r, ok := memberRule("", "x", path, ms[0].to); ok {
				rules = append(rules, r)
			}
			continue
		}
		rules = append(rules, rule{"ambiguous", "", "x." + path, ""})
		typed := map[string]bool{}
		for _, m := range ms {
			if !typed[m.typ] {
				typed[m.typ] = true
				if m.to == path {
					rules = append(rules, rule{"keep", m.typ, "x." + path, ""})
				} else if r, ok := memberRule(m.typ, "x", path, m.to); ok {
					rules = append(rules, r)
				}
			}
			if r, ok := memberRule("", "esp."+m.periph, path, m.to); ok {
				rules = append(rules, r)
			}
		}
	}

	// Constants, by register address, kind, field mask and value.
	cix := map[string]map[string]bool{}
	newConsts := map[string]bool{}
	for _, c := range new.constants {
		newConsts[c.name] = true
		for _, abs := range constAddrs(new, c) {
			k := constKey(c, abs)
			if cix[k] == nil {
				cix[k] = map[string]bool{}
			}
			cix[k][c.name] = true
		}
	}
	for _, c := range old.constants {
		abs, ok := firstAddr(old, c)
		if !ok {
			continue
		}
		var names []string
		for n := range cix[constKey(c, abs)] {
			names = append(names, n)
		}
		sort.Strings(names)
		switch {
		case len(names) == 1 && names[0] == c.name:
		case len(names) == 1:
			rules = append(rules, rule{"rule", "", "esp." + c.name, "esp." + names[0]})
		case len(names) > 1:
			found := false
			for _, n := range names {
				if n == c.name {
					found = true
				}
			}
			if !found {
				rules = append(rules, rule{"ambiguous", "", "esp." + c.name, ""})
			}
		case !newConsts[c.name]:
			rules = append(rules, rule{"none", "", "esp." + c.name, ""})
		}
	}

	// Interrupt numbers, by value.
	irqNames := map[uint64][]string{}
	for n, v := range new.irqs {
		irqNames[v] = append(irqNames[v], n)
	}
	for n, v := range old.irqs {
		if _, ok := new.irqs[n]; ok {
			continue
		}
		names := irqNames[v]
		sort.Strings(names)
		switch len(names) {
		case 0:
			rules = append(rules, rule{"none", "", "esp." + n, ""})
		case 1:
			rules = append(rules, rule{"rule", "", "esp." + n, "esp." + names[0]})
		default:
			rules = append(rules, rule{"ambiguous", "", "esp." + n, ""})
		}
	}

	return collapseIndexes(dedupe(rules))
}

// memberRule returns the rule that renames the member path of recv to the new path.
func memberRule(typ, recv, path, to string) (rule, bool) {
	switch {
	case to == path:
		return rule{}, false
	case to == "":
		return rule{"none", typ, recv + "." + path, ""}, true
	}
	if method, elem, ok := strings.Cut(to, elemSep); ok {
		// The rule matches the call, to insert the index argument.
		name := path[strings.LastIndexByte(path, '.')+1:]
		if strings.HasPrefix(name, "Set") {
			return rule{"rule", typ, recv + "." + path + "(v)", recv + "." + method + "(" + elem + ", v)"}, true
		}
		return rule{"rule", typ, recv + "." + path + "()", recv + "." + method + "(" + elem + ")"}, true
	}
	return rule{"rule", typ, recv + "." + path, recv + "." + to}, true
}

func fullMask(mask uint64) bool {
	return mask == 0xff || mask == 0xffff || mask == 0xffffffff
}

func dedupe(rules []rule) []rule {
	seen := map[rule]bool{}
	var out []rule
	for _, r := range rules {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pattern != out[j].pattern {
			return out[i].pattern < out[j].pattern
		}
		if out[i].typ != out[j].typ {
			return out[i].typ < out[j].typ
		}
		return out[i].kind < out[j].kind
	})
	return out
}

var indexRe = regexp.MustCompile(`\[(\d+)\]`)

// collapseIndexes replaces per-element rules for an array, such as
// x.CH[0].A -> x.CH2[0].B for every element, with one rule that uses the
// wildcard i for the index.
func collapseIndexes(rules []rule) []rule {
	type group struct {
		rules []rule
		ok    bool
	}
	groups := map[string]*group{}
	var order []string
	for _, r := range rules {
		key := ""
		if r.kind == "rule" && r.typ == "" {
			pi := indexRe.FindAllStringSubmatchIndex(r.pattern, -1)
			ri := indexRe.FindAllStringSubmatchIndex(r.replacement, -1)
			if len(pi) == 1 && len(ri) == 1 && r.pattern[pi[0][2]:pi[0][3]] == r.replacement[ri[0][2]:ri[0][3]] {
				key = indexRe.ReplaceAllString(r.pattern, "[i]") + "\x00" + indexRe.ReplaceAllString(r.replacement, "[i]")
			}
		}
		if key == "" {
			key = "\x01" + r.kind + "\x00" + r.typ + "\x00" + r.pattern + "\x00" + r.replacement
		}
		g := groups[key]
		if g == nil {
			g = &group{ok: true}
			groups[key] = g
			order = append(order, key)
		}
		g.rules = append(g.rules, r)
	}
	var out []rule
	for _, key := range order {
		g := groups[key]
		if !strings.HasPrefix(key, "\x01") && len(g.rules) > 1 {
			pat, rep, _ := strings.Cut(key, "\x00")
			out = append(out, rule{"rule", "", pat, rep})
			continue
		}
		out = append(out, g.rules...)
	}
	return out
}
