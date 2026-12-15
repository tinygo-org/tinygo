package ir

import "testing"

func TestNormalizeWasiTriple(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{`target triple = "wasm32-unknown-wasi"`, `target triple = "wasm32-unknown-wasip1"`},
		{`target triple = "wasm32-unknown-wasip1"`, `target triple = "wasm32-unknown-wasip1"`},
		{`target triple = "wasm32-unknown-wasip2"`, `target triple = "wasm32-unknown-wasip2"`},
		{`target triple = "wasm32-unknown-unknown"`, `target triple = "wasm32-unknown-unknown"`},
	} {
		if got := Normalize(tc.in); got != tc.want {
			t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The LLVM 23 spellings come from TestCompiler output, and the LLVM 22
// spellings from the golden files.
func TestNormalizeLLVM23Canonical(t *testing.T) {
	const wasm = `target datalayout = "e-m:e-p:32:32-p10:8:8-p20:8:8-i64:64-i128:128-n32:64-S128-ni:1:10:20"` + "\n"
	const types = "%main.pair = type { i32, %runtime._string, %runtime._interface }\n" +
		"%runtime._string = type { ptr, i32 }\n" +
		"%runtime._interface = type { ptr, ptr }\n"
	for _, tc := range []struct {
		name, llvm22, llvm23 string
	}{
		{"float bits",
			"  %withinmax = fcmp ole float %v, 0x41EFFFFFE0000000\n  ret float 0x41F0000000000000\n",
			"  %withinmax = fcmp ole float %v, f0x4F7FFFFF\n  ret float f0x4F800000\n"},
		{"GEP over a scalar",
			wasm + "  %0 = getelementptr inbounds i32, ptr %ints.data, i32 %index\n",
			wasm + "  %0 = getelementptr inbounds [4 x i8], ptr %ints.data, i32 %index\n"},
		{"GEP over a named struct",
			wasm + types + "  %1 = getelementptr inbounds nuw %main.pair, ptr %p, i32 %i\n",
			wasm + "  %1 = getelementptr inbounds nuw [20 x i8], ptr %p, i32 %i\n"},
		{"GEP over a byte",
			wasm + "  %2 = getelementptr inbounds i8, ptr %p, i32 %i\n",
			wasm + "  %2 = getelementptr inbounds i8, ptr %p, i32 %i\n"},
		{"attribute groups",
			"declare void @llvm.lifetime.start.p0(ptr captures(none)) #8\n" +
				"declare void @llvm.memcpy.p0.p0.i32(ptr, ptr, i32, i1 immarg) #2\n" +
				"  call void @f() #9\n" +
				"attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }\n" +
				"attributes #8 = { nocallback nofree nosync nounwind willreturn memory(argmem: readwrite) }\n" +
				"attributes #9 = { nounwind }\n",
			"declare void @llvm.lifetime.start.p0(ptr captures(none)) #2\n" +
				"declare void @llvm.memcpy.p0.p0.i32(ptr, ptr, i32, i1 immarg) #2\n" +
				"  call void @f() #8\n" +
				"attributes #2 = { nocallback nofree nounwind willreturn memory(argmem: readwrite) }\n" +
				"attributes #8 = { nounwind }\n"},
	} {
		if diff := Diff(tc.llvm22, tc.llvm23); diff != "" {
			t.Errorf("%s: LLVM 22 and LLVM 23 output differ:\n%s", tc.name, diff)
		}
	}

	// A GEP over a type of a different size must still differ.
	if Diff(wasm+"  %0 = getelementptr inbounds i64, ptr %p, i32 %i\n", wasm+"  %0 = getelementptr inbounds [4 x i8], ptr %p, i32 %i\n") == "" {
		t.Error("GEP over i64 compared equal to a GEP over [4 x i8]")
	}
	// A changed named type must still differ, with and without a GEP rewrite.
	if Diff("%main.t = type { i32 }\n  %x = alloca %main.t\n", "%main.t = type { i64 }\n  %x = alloca %main.t\n") == "" {
		t.Error("different named types compared equal")
	}
	gep := wasm + "  %0 = getelementptr inbounds i32, ptr %p, i32 %i\n  %x = alloca %main.t\n"
	if Diff("%main.t = type { i32 }\n"+gep, "%main.t = type { i64 }\n"+gep) == "" {
		t.Error("different named types compared equal in a module with a GEP rewrite")
	}
	// A changed attribute group must still differ.
	if Diff("  call void @f() #1\nattributes #1 = { nounwind }\n", "  call void @f() #1\nattributes #1 = { nounwind willreturn }\n") == "" {
		t.Error("different attribute groups compared equal")
	}
}
