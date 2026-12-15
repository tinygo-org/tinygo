package ir

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"tinygo.org/x/go-llvm"
)

// floatBitsRe matches a float constant that LLVM 23 prints as its own bits.
var floatBitsRe = regexp.MustCompile(`\bf0x([0-9A-Fa-f]{8})\b`)

// floatBitsToHex rewrites a match of floatBitsRe to the hex spelling of LLVM
// 22, which is the bits of the double with the same value.
func floatBitsToHex(match string) string {
	bits, _ := strconv.ParseUint(match[3:], 16, 32)
	value := float64(math.Float32frombits(uint32(bits)))
	return fmt.Sprintf("0x%016X", math.Float64bits(value))
}

// gepRe matches a getelementptr instruction with one index. The groups are the
// text before the source element type, the type, and the operands.
var gepRe = regexp.MustCompile(`(?m)(= getelementptr (?:inbounds )?(?:nusw )?(?:nuw )?)(.+?)(, ptr [%@][^,\s]+, i\d+ [^,\s]+)$`)

// typeDefRe matches the definition of a named type.
var typeDefRe = regexp.MustCompile(`(?m)^(%[^\s=]+) = type (.+)\n?`)

// dataLayoutRe matches the data layout of a module.
var dataLayoutRe = regexp.MustCompile(`(?m)^target datalayout = "([^"]*)"`)

// byteArrayRe matches the i8 array types that LLVM 23 uses as GEP source
// element types.
var byteArrayRe = regexp.MustCompile(`^\[\d+ x i8\]$`)

// normalizeGEPTypes rewrites the source element type of each GEP with one
// index to i8, or to an i8 array with the alloc size of the type. It also
// removes the named type definitions that only such a GEP used, because LLVM
// 23 does not print them.
func normalizeGEPTypes(s string) string {
	if !gepRe.MatchString(s) {
		return s
	}
	defs := map[string]string{}
	for _, m := range typeDefRe.FindAllStringSubmatch(s, -1) {
		defs[m[1]] = m[2]
	}
	layout := ""
	if m := dataLayoutRe.FindStringSubmatch(s); m != nil {
		layout = m[1]
	}

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	targetData := llvm.NewTargetData(layout)
	defer targetData.Dispose()
	p := &typeParser{ctx: ctx, defs: defs, named: map[string]llvm.Type{}}

	s = gepRe.ReplaceAllStringFunc(s, func(match string) string {
		m := gepRe.FindStringSubmatch(match)
		typ := m[2]
		if typ == "i8" || byteArrayRe.MatchString(typ) {
			return match
		}
		t, ok := p.parse(typ)
		if !ok {
			return match
		}
		size := targetData.TypeAllocSize(t)
		if size == 1 {
			return m[1] + "i8" + m[3]
		}
		return fmt.Sprintf("%s[%d x i8]%s", m[1], size, m[3])
	})
	return removeUnusedTypeDefs(s)
}

// removeUnusedTypeDefs removes the definitions of named types that no other
// line references.
func removeUnusedTypeDefs(s string) string {
	for {
		removed := false
		for _, m := range typeDefRe.FindAllStringSubmatch(s, -1) {
			rest := strings.Replace(s, m[0], "", 1)
			ref := regexp.MustCompile(regexp.QuoteMeta(m[1]) + `([^-$.\w]|$)`)
			if !ref.MatchString(rest) {
				s = rest
				removed = true
			}
		}
		if !removed {
			return s
		}
	}
}

// typeParser creates LLVM types from their text.
type typeParser struct {
	ctx   llvm.Context
	defs  map[string]string    // text of named types
	named map[string]llvm.Type // named types created so far
}

// parse returns the type of text, or false if parse does not know a part of it.
func (p *typeParser) parse(text string) (llvm.Type, bool) {
	t, rest, ok := p.parseType(strings.TrimSpace(text))
	if !ok || strings.TrimSpace(rest) != "" {
		return llvm.Type{}, false
	}
	return t, true
}

// parseType parses the type at the start of s and returns the rest of s.
func (p *typeParser) parseType(s string) (llvm.Type, string, bool) {
	s = strings.TrimLeft(s, " ")
	switch {
	case strings.HasPrefix(s, "<{"):
		elems, rest, ok := p.parseList(s[2:], "}>")
		if !ok {
			return llvm.Type{}, "", false
		}
		return p.ctx.StructType(elems, true), rest, true
	case strings.HasPrefix(s, "{"):
		elems, rest, ok := p.parseList(s[1:], "}")
		if !ok {
			return llvm.Type{}, "", false
		}
		return p.ctx.StructType(elems, false), rest, true
	case strings.HasPrefix(s, "[") || strings.HasPrefix(s, "<"):
		closing := "]"
		if s[0] == '<' {
			closing = ">"
		}
		x := strings.Index(s, " x ")
		if x < 0 {
			return llvm.Type{}, "", false
		}
		n, err := strconv.Atoi(strings.TrimSpace(s[1:x]))
		if err != nil {
			return llvm.Type{}, "", false
		}
		elem, rest, ok := p.parseType(s[x+3:])
		rest = strings.TrimLeft(rest, " ")
		if !ok || !strings.HasPrefix(rest, closing) {
			return llvm.Type{}, "", false
		}
		if closing == ">" {
			return llvm.VectorType(elem, n), rest[1:], true
		}
		return llvm.ArrayType(elem, n), rest[1:], true
	case strings.HasPrefix(s, "%"):
		end := len(s)
		if i := strings.IndexAny(s, " ,}]>"); i >= 0 {
			end = i
		}
		t, ok := p.namedType(s[:end])
		return t, s[end:], ok
	}

	end := len(s)
	if i := strings.IndexAny(s, ",}]>"); i >= 0 {
		end = i
	}
	word, rest := strings.TrimSpace(s[:end]), s[end:]
	switch word {
	case "half", "bfloat":
		// go-llvm has no constructor for these types. Only the size matters
		// here, and i16 has the same size.
		return p.ctx.Int16Type(), rest, true
	case "float":
		return p.ctx.FloatType(), rest, true
	case "double":
		return p.ctx.DoubleType(), rest, true
	case "fp128":
		return p.ctx.FP128Type(), rest, true
	case "x86_fp80":
		return p.ctx.X86FP80Type(), rest, true
	case "ptr":
		return llvm.PointerType(p.ctx.Int8Type(), 0), rest, true
	}
	if strings.HasPrefix(word, "ptr addrspace(") && strings.HasSuffix(word, ")") {
		as, err := strconv.Atoi(word[len("ptr addrspace(") : len(word)-1])
		if err != nil {
			return llvm.Type{}, "", false
		}
		return llvm.PointerType(p.ctx.Int8Type(), as), rest, true
	}
	if strings.HasPrefix(word, "i") {
		bits, err := strconv.Atoi(word[1:])
		if err == nil && bits > 0 {
			return p.ctx.IntType(bits), rest, true
		}
	}
	return llvm.Type{}, "", false
}

// parseList parses the element types of a struct up to closing.
func (p *typeParser) parseList(s, closing string) ([]llvm.Type, string, bool) {
	var elems []llvm.Type
	s = strings.TrimLeft(s, " ")
	if strings.HasPrefix(s, closing) {
		return nil, s[len(closing):], true
	}
	for {
		t, rest, ok := p.parseType(s)
		if !ok {
			return nil, "", false
		}
		elems = append(elems, t)
		rest = strings.TrimLeft(rest, " ")
		switch {
		case strings.HasPrefix(rest, ","):
			s = rest[1:]
		case strings.HasPrefix(rest, closing):
			return elems, rest[len(closing):], true
		default:
			return nil, "", false
		}
	}
}

// namedType returns the named struct type name, created from its definition.
func (p *typeParser) namedType(name string) (llvm.Type, bool) {
	if t, ok := p.named[name]; ok {
		return t, true
	}
	def, ok := p.defs[name]
	if !ok || def == "opaque" {
		return llvm.Type{}, false
	}
	t := p.ctx.StructCreateNamed(strings.Trim(name[1:], `"`))
	p.named[name] = t
	packed := strings.HasPrefix(def, "<{")
	var elems []llvm.Type
	var rest string
	if packed {
		elems, rest, ok = p.parseList(def[2:], "}>")
	} else if strings.HasPrefix(def, "{") {
		elems, rest, ok = p.parseList(def[1:], "}")
	} else {
		return llvm.Type{}, false
	}
	if !ok || strings.TrimSpace(rest) != "" {
		return llvm.Type{}, false
	}
	t.StructSetBody(elems, packed)
	return t, true
}

// attrGroupRe matches the definition of an attribute group.
var attrGroupRe = regexp.MustCompile(`(?m)^attributes #(\d+) = \{ (.*) \}\n?`)

// attrRefRe matches a reference to an attribute group.
var attrRefRe = regexp.MustCompile(`#(\d+)\b`)

// resolveAttributeGroups replaces each reference to an attribute group with the
// contents of the group, and removes the group definitions.
func resolveAttributeGroups(s string) string {
	groups := map[string]string{}
	for _, m := range attrGroupRe.FindAllStringSubmatch(s, -1) {
		groups[m[1]] = m[2]
	}
	if len(groups) == 0 {
		return s
	}
	s = attrGroupRe.ReplaceAllString(s, "")
	return attrRefRe.ReplaceAllStringFunc(s, func(ref string) string {
		if contents, ok := groups[ref[1:]]; ok {
			return "#{ " + contents + " }"
		}
		return ref
	})
}
