//go:build llvm15 || llvm16 || llvm17 || llvm18 || llvm19

package compileopts

import "slices"

// patchFeatures applies LLVM-version-specific feature name mappings.
// LLVM 19 and earlier do not have +bulk-memory-opt or
// +call-indirect-overlong for WebAssembly (added in LLVM 20).
// It may modify features in place.
func patchFeatures(features []string) []string {
	return slices.DeleteFunc(features, func(f string) bool {
		return f == "+bulk-memory-opt" || f == "+call-indirect-overlong"
	})
}
