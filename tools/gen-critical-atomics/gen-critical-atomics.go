package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"strings"
	"text/template"
)

var tmpl = template.Must(template.New("go").Funcs(template.FuncMap{
	"mul": func(x, y int) int {
		return x * y
	},
	"tuple": func(v ...any) []any {
		return v
	},
	"title": func(s string) string {
		return strings.ToUpper(s[:1]) + s[1:]
	},
}).Parse(`//go:build (baremetal || mips || mipsle) && !tinygo.wasm

// Automatically generated file. DO NOT EDIT.
// This file implements standins for non-native atomics using critical sections.

package runtime

import (
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// Documentation:
// * https://llvm.org/docs/Atomics.html
// * https://gcc.gnu.org/onlinedocs/gcc/_005f_005fsync-Builtins.html
//
// Some atomic operations are emitted inline while others are emitted as libcalls.
// How many are emitted as libcalls depends on the MCU arch and core variant.

{{- define "rp2040-atomic32"}}
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		{{- $result := .}}
		{{- if eq . "load"}}
		value := *ptr
		{{- $result = "value"}}
		{{- else if eq . "store"}}
		*ptr = val
		{{- $result = ""}}
		{{- else}}
		old := *ptr
		new := old + value
		*ptr = new
		{{- end}}
		unlockAtomics(mask)
		return {{$result}}
	}
{{- end}}
{{- define "load"}}{{$bits := mul . 8 -}}
//export __atomic_load_{{.}}
func __atomic_load_{{.}}(ptr *uint{{$bits}}, ordering uintptr) uint{{$bits}} {
{{- if eq . 4}}
{{- template "rp2040-atomic32" "load"}}
{{- end}}
	// The LLVM docs for this say that there is a val argument after the pointer.
	// That is a typo, and the GCC docs omit it.
	mask := lockAtomics()
	val := *ptr
	unlockAtomics(mask)
	return val
}
{{end}}
{{- define "store"}}{{$bits := mul . 8 -}}
//export __atomic_store_{{.}}
func __atomic_store_{{.}}(ptr *uint{{$bits}}, val uint{{$bits}}, ordering uintptr) {
{{- if eq . 4}}
{{- template "rp2040-atomic32" "store"}}
{{- end}}
	mask := lockAtomics()
	*ptr = val
	unlockAtomics(mask)
}
{{end}}
{{- define "cas"}}{{$bits := mul . 8 -}}
func doAtomicCAS{{$bits}}(ptr *uint{{$bits}}, expected, desired uint{{$bits}}) uint{{$bits}} {
	mask := lockAtomics()
	old := *ptr
	if old == expected {
		*ptr = desired
	}
	unlockAtomics(mask)
	return old
}

//export __sync_val_compare_and_swap_{{.}}
func __sync_val_compare_and_swap_{{.}}(ptr *uint{{$bits}}, expected, desired uint{{$bits}}) uint{{$bits}} {
	return doAtomicCAS{{$bits}}(ptr, expected, desired)
}

//export __atomic_compare_exchange_{{.}}
func __atomic_compare_exchange_{{.}}(ptr, expected *uint{{$bits}}, desired uint{{$bits}}, successOrder, failureOrder uintptr) bool {
	exp := *expected
	old := doAtomicCAS{{$bits}}(ptr, exp, desired)
	return old == exp
}
{{end}}
{{- define "swap"}}{{$bits := mul . 8 -}}
func doAtomicSwap{{$bits}}(ptr *uint{{$bits}}, new uint{{$bits}}) uint{{$bits}} {
	mask := lockAtomics()
	old := *ptr
	*ptr = new
	unlockAtomics(mask)
	return old
}

//export __sync_lock_test_and_set_{{.}}
func __sync_lock_test_and_set_{{.}}(ptr *uint{{$bits}}, new uint{{$bits}}) uint{{$bits}} {
	return doAtomicSwap{{$bits}}(ptr, new)
}

//export __atomic_exchange_{{.}}
func __atomic_exchange_{{.}}(ptr *uint{{$bits}}, new uint{{$bits}}, ordering uintptr) uint{{$bits}} {
	return doAtomicSwap{{$bits}}(ptr, new)
}
{{end}}
{{- define "rmw"}}
	{{- $opname := index . 0}}
	{{- $bytes := index . 1}}{{$bits := mul $bytes 8}}
	{{- $signed := index . 2}}
	{{- $opdef := index . 3}}

{{- $type := printf "int%d" $bits}}
{{- if not $signed}}{{$type = printf "u%s" $type}}{{end -}}
{{- $opfn := printf "doAtomic%s%d" (title $opname) $bits}}

func {{$opfn}}(ptr *{{$type}}, value {{$type}}) (old, new {{$type}}) {
	mask := lockAtomics()
	old = *ptr
	{{$opdef}}
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_{{$opname}}_{{$bytes}}
func __atomic_fetch_{{$opname}}_{{$bytes}}(ptr *{{$type}}, value {{$type}}, ordering uintptr) {{$type}} {
{{- if and (eq $bytes 4) (eq $opname "add")}}
{{- template "rp2040-atomic32" "old"}}
{{- end}}
	old, _ := {{$opfn}}(ptr, value)
	return old
}

//export __sync_fetch_and_{{$opname}}_{{$bytes}}
func __sync_fetch_and_{{$opname}}_{{$bytes}}(ptr *{{$type}}, value {{$type}}) {{$type}} {
{{- if and (eq $bytes 4) (eq $opname "add")}}
{{- template "rp2040-atomic32" "old"}}
{{- end}}
	old, _ := {{$opfn}}(ptr, value)
	return old
}

//export __atomic_{{$opname}}_fetch_{{$bytes}}
func __atomic_{{$opname}}_fetch_{{$bytes}}(ptr *{{$type}}, value {{$type}}, ordering uintptr) {{$type}} {
{{- if and (eq $bytes 4) (eq $opname "add")}}
{{- template "rp2040-atomic32" "new"}}
{{- end}}
	_, new := {{$opfn}}(ptr, value)
	return new
}
{{end}}
{{- define "atomics"}}
// {{mul . 8}}-bit atomics.

{{/* These atomics are accessible directly from sync/atomic. */ -}}
{{template "load" .}}
{{template "store" .}}
{{template "cas" .}}
{{template "swap" .}}
{{template "rmw" (tuple "add" . false "new = old + value")}}
{{template "rmw" (tuple "sub" . false "new = old - value")}}
{{template "rmw" (tuple "and" . false "new = old & value")}}
{{template "rmw" (tuple "or" . false "new = old | value")}}

{{- end}}
{{template "atomics" 2 -}}
{{template "atomics" 4 -}}
{{template "atomics" 8}}
// Generic atomics.

// LLVM calls these for an atomic that is not aligned to its size.
// See https://gcc.gnu.org/wiki/Atomic/GCCMM/LIbrary
//
//export __atomic_load
func __atomic_load(size uintptr, ptr, ret unsafe.Pointer, ordering uintptr) {
	mask := lockAtomics()
	memcpy(ret, ptr, size)
	unlockAtomics(mask)
}

//export __atomic_store
func __atomic_store(size uintptr, ptr, val unsafe.Pointer, ordering uintptr) {
	mask := lockAtomics()
	memcpy(ptr, val, size)
	unlockAtomics(mask)
}
`))

func main() {
	var out string
	flag.StringVar(&out, "out", "-", "output path")
	flag.Parse()
	f := os.Stdout
	if out != "-" {
		var err error
		f, err = os.Create(out)
		if err != nil {
			panic(err)
		}
		defer f.Close()
	}
	var buf bytes.Buffer
	err := tmpl.Execute(&buf, nil)
	if err != nil {
		panic(err)
	}
	cmd := exec.Command("gofmt")
	cmd.Stdin = &buf
	cmd.Stdout = f
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err != nil {
		panic(err)
	}
}
