//go:build !llvm15 && !llvm16 && !llvm17 && !llvm18 && !llvm19 && !llvm20 && !llvm21

package compileopts

import "slices"

// patchFeatures applies LLVM-version-specific feature name mappings.
// LLVM 22 renamed several Xtensa target features, assumed unchanged in 23.
// It may modify features in place.
func patchFeatures(features []string) []string {
	// Xtensa feature renames in LLVM 22:
	//   atomctl → (removed, no direct replacement)
	//   memctl  → (removed, no direct replacement)
	//   esp32s3 → esp32s3ops
	//   timerint → timers3 (for esp32/esp32s3) or timers1 (for esp8266)
	// Since we can't distinguish which timer variant at this level,
	// just remove the obsolete features. The CPU definition already
	// implies the correct features in LLVM 22.
	features = slices.DeleteFunc(features, func(f string) bool {
		return f == "+atomctl" || f == "+memctl" || f == "+timerint"
	})
	for i, f := range features {
		if f == "+esp32s3" {
			features[i] = "+esp32s3ops"
		}
	}
	return features
}
