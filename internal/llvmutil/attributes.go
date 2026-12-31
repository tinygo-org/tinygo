package llvmutil

import (
	"strings"

	"tinygo.org/x/go-llvm"
)

// FunctionAttributes describes the attributes that TinyGo adds to every
// function it declares or defines.
type FunctionAttributes struct {
	SizeLevel int
	CPU       string
	Features  string
	Triple    string
}

// StandardAttributes contains the attributes of a FunctionAttributes, created
// in one LLVM context.
type StandardAttributes struct {
	declared []llvm.Attribute
	defined  []llvm.Attribute
}

// Create returns the attributes in ctx. LLVM keeps one attribute per context
// for each kind and value, so a caller creates them once per context.
func (attrs FunctionAttributes) Create(ctx llvm.Context) StandardAttributes {
	var s StandardAttributes
	if attrs.SizeLevel >= 1 {
		// Set the "optsize" attribute to make slightly smaller binaries at the
		// cost of minimal performance loss (-Os in Clang).
		s.declared = append(s.declared, ctx.CreateEnumAttribute(llvm.AttributeKindID("optsize"), 0))
	}
	if attrs.SizeLevel >= 2 {
		// Set the "minsize" attribute to reduce code size even further,
		// regardless of performance loss (-Oz in Clang).
		s.declared = append(s.declared, ctx.CreateEnumAttribute(llvm.AttributeKindID("minsize"), 0))
	}
	if attrs.CPU != "" {
		s.declared = append(s.declared, ctx.CreateStringAttribute("target-cpu", attrs.CPU))
	}
	if attrs.Features != "" {
		s.declared = append(s.declared, ctx.CreateStringAttribute("target-features", attrs.Features))
	}

	// TinyGo does not currently raise exceptions, so set the 'nounwind' flag.
	// This behavior matches Clang when compiling C source files.
	// It reduces binary size on Linux a little bit on non-x86_64 targets by
	// eliminating exception tables for these functions.
	s.defined = append(s.defined, ctx.CreateEnumAttribute(llvm.AttributeKindID("nounwind"), 0))
	if strings.Split(attrs.Triple, "-")[0] == "x86_64" {
		// Required by the ABI.
		// The uwtable has two possible values: sync (1) or async (2). We use
		// sync because we currently don't use async unwind tables.
		// For details, see: https://llvm.org/docs/LangRef.html#function-attributes
		s.defined = append(s.defined, ctx.CreateEnumAttribute(llvm.AttributeKindID("uwtable"), 1))
	}
	if attrs.hasFramePointers() {
		s.defined = append(s.defined, ctx.CreateStringAttribute("frame-pointer", "all"))
	}
	return s
}

// hasFramePointers reports whether functions keep a frame pointer, so that
// profilers can walk native stacks on Linux and macOS.
func (attrs FunctionAttributes) hasFramePointers() bool {
	parts := strings.Split(attrs.Triple, "-")
	if len(parts) < 3 {
		return false
	}
	switch parts[0] {
	case "x86_64", "aarch64", "arm64":
		return parts[2] == "linux" || strings.HasPrefix(parts[2], "macos") || parts[2] == "darwin"
	default:
		return false
	}
}

// ApplyDeclared adds the attributes that are set for any function, whether
// declared or defined.
func (s *StandardAttributes) ApplyDeclared(fn llvm.Value) {
	for _, attr := range s.declared {
		fn.AddFunctionAttr(attr)
	}
}

// ApplyDefined adds the attributes that are set only for functions that
// TinyGo defines (even thunks/wrappers).
func (s *StandardAttributes) ApplyDefined(fn llvm.Value) {
	for _, attr := range s.defined {
		fn.AddFunctionAttr(attr)
	}
}

// Apply adds all attributes of a function that TinyGo defines.
func (s *StandardAttributes) Apply(fn llvm.Value) {
	s.ApplyDeclared(fn)
	s.ApplyDefined(fn)
}
