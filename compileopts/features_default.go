//go:build llvm20 || llvm21

package compileopts

// patchFeatures applies LLVM-version-specific feature name mappings.
// For LLVM 20/21, features in the target JSON files are already correct.
func patchFeatures(features []string) []string {
	return features
}
