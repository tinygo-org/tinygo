package main

import "slices"

func rulesFor(target targetInfo, opts options, hostOS string) ruleSet {
	hasTag := func(tag string) bool { return slices.Contains(target.BuildTags, tag) }
	baremetal := hasTag("baremetal")
	r := ruleSet{baremetal: baremetal}
	wasm := hasTag("tinygo.wasm")
	wasi := hasTag("tinygo.wasi")
	browser := wasm && !wasi
	qemu := baremetal && hasTag("tinygo.riscv") && hasTag("qemu")
	wasip1 := target.GOOS == "wasip1"
	wasip2 := hasTag("wasip2")
	wasip3 := hasTag("wasip3")
	hosted := !wasm && !baremetal
	linux := hosted && target.GOOS == "linux"
	darwin := hosted && target.GOOS == "darwin"
	windows := hosted && target.GOOS == "windows"

	// Package exclusions
	// Requires Unix sockets or socket-to-file conversion.
	if !windows && !wasip1 && !browser {
		r.skipPackage("bufio")
	}
	r.skipPackage("os/exec")
	r.skipPackage("syscall")
	// Syslog needs net.OpError.Temporary. SMTP tests need TLS APIs.
	r.skipPackage("log/syslog")
	r.skipPackage("net/smtp")
	// Local listener tests fail or stall.
	r.skipPackage("net/rpc")
	// Tests assume runtime.Compiler is gc or gccgo, or pass it to the go command.
	r.skipPackage("go/build")
	// Go's map implementation needs internal/abi.MapType.
	r.skipPackage("go/importer")
	r.skipPackage("go/internal/gccgoimporter")
	r.skipPackage("go/internal/gcimporter")
	r.skipPackage("go/internal/srcimporter")
	r.skipPackage("go/types")
	r.skipPackage("hash/maphash")
	r.skipPackage("internal/types/errors")
	r.skipPackage("internal/runtime/maps")
	// OID encoding and self-signed certificate tests fail.
	r.skipPackage("crypto/x509")
	// The tests need os.OpenRoot.
	r.skipPackage("crypto/internal/upki")
	// Go 1.28 needs internal/synctest.isInBubble and internal/runtime/atomic.Loadint32.
	r.skipPackage("internal/synctest")
	// TinyGo turns off the simdstable experiment. That excludes every file of these packages.
	r.skipPackage("simd")
	r.skipPackage("simd/archsimd")
	r.skipPackage("simd/archsimd/internal/simd_test")
	// Go 1.28 adds these packages. They depend on hash/maphash, which does not build with TinyGo.
	r.skipPackage("internal/analysis/gotestchecker/...")
	r.skipPackage("go/types/exportdata")
	r.skipPackage("go/types/internal/contraire")
	// Go 1.28 removes allocations from internal/mediatype. TinyGo allocates more than this test allows.
	r.skipTests("internal/mediatype", "TestAllocs")
	// Go 1.28 adds this test. TinyGo's os.StartProcess does not reject the new SysProcAttr fields.
	r.skipTests("os", "TestForkExecSysFields")
	// Go 1.28 adds this test. TinyGo loses NaN keys that a range over a growing map copies.
	r.skipTests("maps", "TestCopyNaNDuringRange")
	// Go 1.28 adds these tests. TinyGo allocates more than they allow.
	r.skipTests("crypto/mlkem", "TestAllocations")
	r.skipTests("encoding/base64", "TestEncodeToStringAllocs")
	r.skipTests("encoding/json", "TestUnmarshalRepeatedErrorAllocs")
	r.skipTests("encoding/json/v2", "TestMarshalInterfaceNoCopy")
	r.skipTests("regexp", "TestFindAllNoMatchAllocs")
	// Go 1.28 adds these tests. reflect.Value.CanInterface reports true for values that are not in the heap.
	r.skipTests("html/template", "TestNotInterfaceable")
	r.skipTests("text/template", "TestPrintNotInterfaceable")
	// Go 1.28 adds a case to this test. A type declared in a generic function has no type arguments in its name.
	r.skipTests("reflect", "TestNames")
	// The OutOfBounds subtests need mmap and mprotect for guard pages.
	if baremetal || wasip2 {
		r.skipTest("crypto", `TestChaCha20Poly1305/.*/OutOfBounds`)
		r.skipTest("crypto/aes", `TestAESBlock/.*/.*/OutOfBounds`)
		r.skipTest("crypto/des", `TestDESBlock/.*/.*/OutOfBounds`)
		r.skipTest("crypto/rc4", `TestRC4Stream/OutOfBounds`)
	}
	if wasi {
		r.skipTests("io",
			"TestMultiReaderFlatten",
			"TestMultiWriterSingleChainFlatten",
			"TestMultiReaderFreesExhaustedReaders",
			"TestMultiWriter_WriteStringSingleAlloc",
			"TestPipeAllocations",
		)
	} else {
		r.skipPackage("io")
	}
	// The logging tests check the caller's file and line.
	r.skipPackage("log")
	r.skipPackage("log/slog")
	r.skipPackage("testing/slogtest")
	// Unix signal runtime support is enabled for Linux stdlib tests.
	if !linux {
		r.skipPackage("os/signal")
	} else {
		// TestStop and TestNohup expect Go's default SIGUSR1 handler to ignore
		// uncaught SIGUSR1; TestSignalTrace needs runtime/trace;
		// TestTerminalSignal needs SysProcAttr.Setctty.
		r.skipTests("os/signal",
			"TestStop",
			"TestNohup",
			"TestSignalTrace",
			"TestTerminalSignal",
		)
	}
	// The plugin test programs fail to link libdl.
	r.skipPackage("plugin")
	// Conservative stack scanning keeps test pointers live across runtime.GC.
	r.skipPackage("weak")
	// TinyGo's build tags leave no runnable Linux tests.
	r.skipPackage("embed")
	// BoringCrypto's cache tests reference the missing registerCache symbol.
	r.skipPackage("crypto/internal/boring/...")
	// These tests are for the go command, not for TinyGo.
	r.skipPackage("internal/coverage/cfile")
	if !linux {
		r.skipPackage("internal/coverage/pods")
		r.skipPackage("internal/coverage/test")
	}
	if !linux && !wasi {
		r.skipPackage("internal/coverage/cformat")
		r.skipPackage("internal/coverage/cmerge")
		r.skipPackage("internal/coverage/slicereader")
		r.skipPackage("internal/coverage/slicewriter")
	}
	// The cgroup tests need stock runtime throw and Linux Syscall6 symbols.
	r.skipPackage("internal/cgrouptest")
	r.skipPackage("internal/runtime/cgroup")
	// The CPU and GC scan tests need Go's x86 CPU assembly.
	r.skipPackage("internal/cpu")
	r.skipPackage("internal/runtime/gc/scan")
	if linux {
		r.skipTests("internal/godebug", "TestMetrics", "TestCmdBisect", "TestBisectTestCase")
	} else {
		r.skipPackage("internal/godebug")
	}
	if linux {
		// TestSplicePipePool waits for GC to drain sync.Pool and finalize pipes.
		r.skipTests("internal/poll", "TestSplicePipePool")
	} else {
		r.skipPackage("internal/poll")
	}
	// The stock runtime tests need Go's atomic entry points and internal ABI types.
	r.skipPackage("internal/runtime/atomic")
	r.skipPackage("internal/runtime/maps")
	r.skipPackage("internal/sync")
	// The stock Linux syscall tests need Go's Syscall6 assembly.
	r.skipPackage("internal/runtime/syscall/linux")
	// Contains only cgo benchmarks.
	r.skipPackage("internal/runtime/cgobench")
	// The Wasm interop test uses integer constants too large for TinyGo's int.
	r.skipPackage("syscall/js")
	if !linux {
		r.skipPackage("internal/trace")
		r.skipPackage("internal/trace/testtrace")
	}
	if !linux && !wasi {
		r.skipPackage("internal/trace/internal/tracev1")
		r.skipPackage("internal/trace/tracev2")
	}

	if !linux {
		r.skipPackage("net/rpc/jsonrpc")
	}

	// Inherited exclusions without a confirmed failure.
	r.skipPackage("crypto/internal/fips140/edwards25519")
	r.skipPackage("crypto/internal/fips140cache")
	r.skipPackage("crypto/internal/fips140test")
	if !hosted {
		r.skipPackage("crypto/internal/fips140deps")
		r.skipPackage("os/exec/internal/fdtest")
	}
	if !hosted && !wasip1 {
		r.skipPackage("crypto/internal/sysrand")
	} else if darwin || windows {
		r.skipTests("crypto/internal/sysrand", "TestReadError")
	}
	if !hosted && !wasi {
		r.skipPackage("crypto/internal/fips140/bigmod")
		r.skipPackage("crypto/internal/fips140/rsa")
		r.skipPackage("math/big/internal/asmgen")
	}
	if baremetal {
		r.skipPackage("crypto/internal/cryptotest")
		r.skipPackage("crypto/internal/fips140/edwards25519/field")
		r.skipPackage("crypto/internal/fips140/mldsa")
		r.skipPackage("crypto/internal/fips140only")
		r.skipPackage("crypto/rand")
	}
	if baremetal {
		r.skipPackage("internal/nettest")
	}
	if !linux {
		r.skipPackage("internal/platform")
	}
	if !linux && !darwin {
		r.skipPackage("internal/syscall/unix")
	}
	if !hosted && !wasi {
		r.skipPackage("internal/testenv")
	}
	if !hosted && !wasi {
		r.skipPackage("internal/xcoff")
	}
	if (!hosted && !wasi) || (hostOS == "windows" && wasi) {
		r.skipPackage("internal/copyright")
	}
	r.skipPackage("internal/runtime/wasitest")
	r.skipPackage("internal/routebsd")
	r.skipPackage("internal/syscall/windows")
	r.skipPackage("internal/syscall/windows/registry")
	if baremetal {
		r.skipPackage("net/http/internal")
	}
	r.skipPackage("net/internal/cgotest")
	if !linux {
		r.skipPackage("net/internal/socktest")
	}
	if baremetal || browser {
		r.skipTests("embed/internal/embedtest", "TestXGlobal")
	}
	if baremetal && !qemu {
		r.skipPackage("expvar")
	}

	// Linux and macOS coverage
	if !linux && !darwin {
		if !windows {
			r.skipPackage("encoding/json/jsontext")
			r.skipPackage("encoding/json/v2")
			r.skipPackage("encoding/xml")
		}
		if !windows && !wasip1 {
			r.skipPackage("bytes")
			if !browser {
				r.skipPackage("crypto/cipher")
				r.skipPackage("crypto/sha3")
				r.skipPackage("crypto/subtle")
			}
		}
		if !windows && !wasi {
			r.skipPackage("archive/tar")
			r.skipPackage("compress/gzip")
			r.skipPackage("crypto/ecdh")
			r.skipPackage("crypto/ed25519")
			r.skipPackage("crypto/hpke")
			r.skipPackage("crypto/rsa")
			r.skipPackage("debug/buildinfo")
			r.skipPackage("debug/pe")
			r.skipPackage("encoding/gob")
			r.skipPackage("go/printer")
			r.skipPackage("math/big")
			r.skipPackage("uuid")
			if !browser {
				r.skipPackage("crypto/aes")
				r.skipPackage("crypto/fips140")
				r.skipPackage("crypto/hkdf")
				r.skipPackage("crypto/mlkem")
				r.skipPackage("crypto/pbkdf2")
				r.skipPackage("crypto/rc4")
				r.skipPackage("database/sql")
				r.skipPackage("math/rand")
				r.skipPackage("math/rand/v2")
				r.skipPackage("testing/cryptotest")
			}
			if !browser && !qemu {
				r.skipPackage("go/build/constraint")
				r.skipPackage("testing/quick")
			}
		}
		if !wasi && !browser && !qemu {
			r.skipPackage("os/user")
		}
		if !hosted && !wasi && !browser {
			r.skipPackage("image/gif")
			r.skipPackage("image/jpeg")
			r.skipPackage("image/png")
			r.skipPackage("regexp")
		}
		if !hosted && !wasi && !browser && !qemu {
			r.skipPackage("flag")
			r.skipPackage("fmt")
		}
		if !hosted && !wasi && !browser && !qemu {
			r.skipPackage("slices")
			r.skipPackage("strings")
		}
		r.skipPackage("crypto/mldsa")
		if !wasi && !windows {
			r.skipPackage("debug/dwarf")
		}
		if !windows && !wasi {
			r.skipPackage("debug/elf")
		}
		r.skipPackage("go/parser")
		r.skipPackage("net")
		if !wasm {
			r.skipPackage("net/netip")
			r.skipPackage("net/textproto")
		}
		r.skipPackage("path/filepath")

		if !windows && !wasi {
			r.skipPackage("debug/plan9obj")
		}
		r.skipPackage("time") // Takes more than 25 minutes on Windows.
	}
	if !linux && !darwin && !windows && !wasi {
		r.skipPackage("archive/zip")
	}

	if !hosted && !wasi {
		r.skipPackage("mime/multipart")
	}

	if windows || wasi {
		r.skipTests("flag", "TestExitCode")
	}
	if hasTag("scheduler.tasks") && !wasm {
		// The test spins without yielding, except on wasm.
		r.skipTests("context", "TestContextErrDoneRace")
	}
	// Flaky with threads and multi-core scheduling, see https://github.com/tinygo-org/tinygo/issues/6749.
	if hasTag("scheduler.threads") || hasTag("scheduler.cores") {
		r.skipTests("iter", "TestPull", "TestPull2")
	}
	if baremetal || browser {
		r.skipTests("image/draw", "TestPaletted")
	}
	if wasi {
		r.skipTests("fmt", "TestScanInts")
		r.skipTests("regexp", "TestOnePassCutoff")
		r.skipTests("image/png", "TestDimensionOverflow")
	}

	if wasip2 {
		// vendor/golang.org/x/sys/cpu panics with "unknown architecture" during init.
		r.skipPackage("crypto")
		r.skipPackage("go/token")
		r.skipPackage("internal/buildcfg")
		r.skipTests("archive/tar", "TestFileInfoHeaderSymlink")
		r.skipTests("debug/elf", "TestNoSectionOverlaps")
	}
	if windows || wasip2 {
		r.skipTests("math/rand", "TestDefaultRace")
	}
	if wasi {
		r.skipTests("testing/quick", "TestMutuallyRecursive")
	}
	if browser {
		// The Node runner does not provide the filesystem fixtures.
		r.skipTests("image/gif",
			"TestWriter",
			"TestSubImage",
			"TestEncodeAllGo1Dot4",
			"TestEncodeAllGo1Dot5",
			"TestEncodeAllGo1Dot5GlobalColorModel",
			"TestEncodeWrappedImage",
		)
		r.skipTests("image/jpeg",
			"TestDecodeProgressive",
			"TestDecodeEOF",
			"TestTruncatedSOSDataDoesntPanic",
			"TestIssue56724",
			"TestBadRestartMarker",
			"TestDecodeFlexSubsampling",
			"TestWriter",
		)
		r.skipTests("image/png",
			"TestReader",
			"TestReaderError",
			"TestPalettedDecodeConfig",
			"TestInterlaced",
			"TestPaletted8OutOfRangePixel",
			"TestWriter",
			"TestDimensionOverflow",
		)
		r.skipTests("regexp", "TestRE2Exhaustive", "TestRE2Search")
	}

	// Hosted coverage
	if !hosted {
		r.skipPackage("encoding/json")
		r.skipPackage("internal/synctest")
		r.skipPackage("testing/synctest")
	}
	if !hosted && !wasi {
		r.skipPackage("io/fs")
		r.skipPackage("io/ioutil")
		r.skipPackage("testing/fstest")
		r.skipPackage("mime")
	}
	if wasip2 {
		r.skipTests("io/ioutil", "TestReadOnlyWriteFile")
		r.skipTests("testing/fstest", "TestSymlink")
	}

	// ARM64 DIT tests need Go assembly for internal/runtime/sys.DITEnabled.
	if target.GOARCH == "arm64" {
		r.skipPackage("crypto/subtle")
	}
	// The atomic suite exits without a diagnostic on macOS.
	if !linux && !windows {
		r.skipPackage("sync/atomic")
	}

	// These suites exercise a filesystem or read fixtures from disk.
	if baremetal || (wasm && !wasi) {
		r.skipPackage("compress/flate")
		r.skipPackage("compress/lzw")
		r.skipPackage("compress/zlib")
		r.skipPackage("crypto/ecdsa")
		r.skipPackage("debug/gosym")
		r.skipPackage("debug/macho")
		r.skipPackage("go/doc")
		r.skipPackage("go/doc/comment")
		r.skipPackage("go/format")
		r.skipPackage("html/template")
		r.skipPackage("image")
		r.skipPackage("internal/diff")
		r.skipPackage("os")
		r.skipPackage("testing")
		r.skipPackage("text/template")
	}
	// Go 1.27's DES boundary tests need mprotect.
	if baremetal {
		r.skipPackage("crypto/des")
		// Both parser test binaries exhaust the QEMU heap.
		r.skipPackage("encoding/pem")
		r.skipPackage("regexp/syntax")
	}

	// Go 1.27 hash boundary tests need mmap and mprotect on targets reporting
	// GOOS=linux, including WASIp2 and QEMU. WASIp3 skips them too.
	// See tinygo-org/tinygo#5593.
	if baremetal || wasip2 || wasip3 {
		r.skipPackage("crypto/hmac")
		r.skipPackage("crypto/md5")
		r.skipPackage("crypto/sha1")
		r.skipPackage("crypto/sha256")
		r.skipPackage("crypto/sha512")
	}

	// Suite modes and fixtures
	// These suites take over a minute on WASI.
	if opts.mode == modeFast {
		r.skipPackage("compress/bzip2")
		r.skipPackage("crypto/dsa")
		r.skipPackage("index/suffixarray")
	}
	if opts.mode == modeSlow {
		r.onlyPackages("compress/bzip2", "crypto/dsa", "index/suffixarray")
	}
	if opts.mode != modeFull || opts.bench {
		r.skipPackage("internal/synctest")
		r.skipPackage("testing/synctest")
	}
	if opts.bench || (opts.mode != modeFull && !wasi) {
		r.skipPackage("io/fs")
	}
	if opts.mode == modeFull && !opts.bench && hosted && !wasi {
		r.includePackage("./testdata/escapeallocs")
		r.includePackage("./testdata/stackbuffer")
	}
	if hosted && !opts.bench {
		r.includePackage("machine")
	}

	// Windows runs only the JSON synctest marshal test, in the full suite.
	if windows {
		if opts.mode == modeFull && !opts.bench {
			r.runTest("encoding/json", `^TestSynctestMarshal$`)
		} else {
			r.skipPackage("encoding/json")
		}
	}

	if hosted && !opts.bench && (opts.mode == modeFull || opts.mode == modeFast) {
		r.parallel("archive/zip", 1)
	}
	if !opts.bench {
		r.short("archive/zip")
		if wasi {
			r.short("compress/flate")
		}
		r.short("crypto/dsa")
		r.short("crypto/mldsa")
		r.short("crypto/rsa")
		r.short("encoding/xml")
		if wasm {
			r.short("bytes")
			r.short("crypto/internal/fips140/edwards25519/field")
			r.short("crypto/internal/fips140/mldsa")
			r.short("crypto/subtle")
			r.short("math/rand")
			r.short("math/rand/v2")
			r.short("regexp")
			r.short("strings")
		}
		if baremetal {
			r.short("slices")
			r.short("sort")
			r.short("strings")
		}
	}
	if hosted && !opts.bench {
		r.short("debug/elf")
		r.short("index/suffixarray")
	}

	if linux {
		r.stackSizeMB("encoding/asn1", 20)
	}
	r.stackSizeMB("crypto/mldsa", 1)
	r.stackSizeMB("encoding/gob", 1)
	if !windows {
		r.stackSizeMB("encoding/json", 20)
	}
	r.stackSizeMB("encoding/json/jsontext", 20)
	r.stackSizeMB("encoding/json/v2", 20)
	r.stackSizeMB("encoding/xml", 16)
	r.stackSizeMB("fmt", 1)
	r.stackSizeMB("go/build/constraint", 1)
	r.stackSizeMB("go/parser", 256)
	r.stackSizeMB("go/printer", 1)
	if linux || darwin || windows {
		r.stackSizeMB("html/template", 20)
	}
	if windows {
		r.stackSizeMB("io/fs", 8)
	} else {
		r.stackSizeMB("io/fs", 6)
	}
	if wasi {
		// The deep glob test exhausts the Wasm stack.
		r.skipTests("io/fs", "TestCVE202230630")
	}
	r.stackSizeMB("path/filepath", 4)
	r.stackSizeMB("regexp", 1)
	r.stackSizeMB("testing/quick", 1)
	if linux || darwin {
		r.stackSizeMB("text/template", 20)
	}

	// TinyGo exceeds the upstream allocation budgets for these operations.
	r.skipTests("bufio", "TestReadStringAllocs")
	r.skipTests("bytes", "TestNewBufferShallow")
	r.skipTests("crypto/ed25519", "TestAllocations")
	r.skipTests("crypto/rand",
		"TestAllocations",
		"TestDefaultReader",
		"TestPrimeNondeterministic",
		"TestReadError",
	)
	if browser {
		// targets/wasm_exec.js passes the full buffer to crypto.getRandomValues,
		// which rejects reads larger than 65,536 bytes.
		r.skipTests("crypto/rand", "TestLargeRead", "TestRead")
	}
	r.skipTests("crypto/rsa", "TestAllocations")
	r.skipTests("crypto/sha256", "TestAllocations", "TestAllocatonsWithTypeAsserts")
	r.skipTests("crypto/sha3", "TestAllocations")
	r.skipTests("crypto/sha512", "TestAllocations")
	r.skipTests("database/sql", "TestGrabConnAllocs")
	r.skipTests("encoding/gob", "TestCountDecodeMallocs")
	r.skipTests("encoding/json/jsontext", "TestTokenStringAllocations")
	r.skipTests("fmt", "TestCountMallocs")
	r.skipTests("math/big", "TestNewIntAllocs")
	r.skipTests("mime", "TestLookupMallocs")
	if (opts.mode == modeFull && !(hosted && !wasi)) || opts.mode == modeFast || wasm {
		r.skipTests("net/netip", "TestAddrStringAllocs")
		r.skipTest("net/netip", `^TestNoAllocs$/^(Addr.IsGlobalUnicast|Addr.IsInterfaceLocalMulticast|Addr.IsLinkLocalMulticast|Addr.IsLinkLocalUnicast|Addr.IsPrivate)$|^TestNoAllocs$/^Addr\.Zone$/^6zone$`)
	}
	r.skipTests("reflect",
		// Allocation budgets.
		"TestAllocations",
		"TestMapIterSet",
		"TestTypeAssertAllocs",
		// Upstream reflect tests that depend on gc internals or unsupported reflect features.
		"TestArrayOfDirectIface",
		"TestCallReturnsEmpty",
		"TestExported",
		"TestFuncLayout",
		"TestGCBits",
		"TestGroupSizeZero",
		"TestInternalIsZero",
		"TestIsRegularMemory",
		"TestIssue80332",
		"TestIssue80332Others",
		"TestMapOfKeyUpdate",
		"TestMethodCallValueCodePtr",
		"TestOffsetLock",
		"TestStructOfDirectIface", // TinyGo stores small values inline in interfaces
		"TestStructOfTooLarge",    // TinyGo stores type sizes in uint32
		"TestTypeFieldReadOnly",
		"TestTypelinksSorted",
		"TestTypeOfTypeOf",
		"TestValuePointerAndUnsafePointer",
	)
	if baremetal {
		// Test the small pow10 table here. Other targets test the upstream table.
		r.tag("internal/strconv", "tinygo.pow10")
	}
	r.skipTests("slices", "TestGrow", "TestInsert", "TestConcat")
	r.skipTests("sort", "TestSearchWrappersDontAlloc")
	r.skipTests("strconv", "TestCountMallocs")
	if baremetal && !qemu {
		// Needs the small stack buffers, which are only used with large stacks.
		r.skipTests("strconv", "TestAllocationsFromBytes")
	}
	r.skipTests("strings",
		"TestBuilderAllocs",
		"TestBuilderGrow",
		"TestBuilderGrowSizeclasses",
		"TestIndexRune",
		"TestReplace",
	)
	r.skipTests("sync",
		"TestCondCopy",
		"TestIssue76126",
		"TestMutexFairness",
		"TestRWMutex",
		"TestSemaphore",
	)
	// These tests check the per-P stripes of the gc Counter.
	r.skipTests("sync",
		"TestAllocCounters",
		"TestAllocCountersGrow",
		"TestStripeGrow",
		"TestStripeShardsOnDistinctCacheLines",
	)
	// Go 1.28 adds this test. It needs the gc scheduler to hand off the P to the writer.
	r.skipTests("sync", "TestRWMutexWriterHandoff")
	if hasTag("scheduler.tasks") {
		// Go 1.28 adds this test. Its reader spins without yielding, so it never ends.
		r.skipTests("sync", "TestCounterValueConcurrentWithAdd")
	}
	if baremetal || windows || wasip2 {
		r.skipTests("sync", "TestMutexMisuse")
	}
	r.skipTests("testing",
		"TestTBHelper",
		"TestTBHelperParallel",
		"TestHelperRange",
	)
	r.skipTests("unicode/utf16", "TestAllocationsDecode")

	r.skipTests("internal/zstd", "TestAlloc")
	if !linux {
		// On bare metal, TestLarge also matches TestLargeXXHash.
		r.skipTests("internal/zstd", "TestLarge")
	}
	if baremetal {
		r.skipTests("internal/zstd", "TestFileSamples")
	} else if browser {
		r.skipTests("internal/zstd", "TestFileSamples", "TestLargeXXHash")
	}

	// TestPureGoTag calls go/build, which rejects runtime.Compiler == "tinygo".
	// TestDisallowedAssemblyInstructions walks GOROOT/src/crypto on disk.
	r.skipTests("crypto", "TestPureGoTag")
	if baremetal || browser || (hostOS == "windows" && wasi) {
		r.skipTests("crypto", "TestDisallowedAssemblyInstructions")
	}
	// The ML-DSA allocation check times out.
	r.skipTests("crypto/mldsa", "TestAllocations")
	// The ASN.1 nesting tests can exhaust fixed stacks. Linux uses a 20 MB stack.
	if !linux {
		r.skipTests("encoding/asn1", "TestUnmarshalNestingLimitSlice", "TestUnmarshalNestingLimitStruct")
	}
	// TestHTTPDecoding cannot reach its local HTTP server.
	if !windows {
		r.skipTests("encoding/json", "TestHTTPDecoding")
	}
	// The warning for late flag definitions needs the caller's file and line.
	r.skipTests("flag", "TestDefineAfterSet")
	if qemu {
		r.skipTests("flag", "TestExitCode")
	}
	// These tests trace programs that the go command builds, not TinyGo programs.
	r.skipTests("internal/trace",
		"TestTraceAnnotations", "TestTraceAnnotationsStress", "TestTraceCPUProfile",
		"TestTraceCgoCallback", "TestTraceFutileWakeup", "TestTraceGCStress",
		"TestTraceGOMAXPROCS", "TestTraceIterPull", "TestTraceManyStartStop",
		"TestTraceStacks", "TestTraceStress", "TestTraceStressStartStop", "TestTraceWaitOnPipe",
	)
	// Boehm does not reclaim unreachable timers and tickers in this test.
	r.skipTests("time", "TestTimerGC")
	// Wycheproof tests download their test vectors from proxy.golang.org.
	for _, pkg := range []string{
		"crypto/cipher", "crypto/dsa", "crypto/ecdh", "crypto/ecdsa", "crypto/ed25519",
		"crypto/hkdf", "crypto/hmac", "crypto/internal/cryptotest", "crypto/internal/fips140test",
		"crypto/mldsa", "crypto/mlkem", "crypto/pbkdf2", "crypto/rsa",
	} {
		r.skipTest(pkg, "Wycheproof")
	}

	// These tests start subprocesses. macOS startProcess is a stub.
	if darwin {
		r.skipTests("flag", "TestExitCode")
		r.skipTests("math/rand", "TestDefaultRace")
		r.skipTests("sync", "TestMutexMisuse")
		// Timer and goroutine stress tests can exhaust macOS threads.
		r.skipTests("internal/singleflight", "TestDoAndForgetUnsharedRace")
		r.skipTests("time", "TestStopResult", "TestResetResult", "TestLongAdjustTimers")
		r.skipTest("time", `^TestZeroTimer$/^impl=(func|cache)$`)
	}
	// This test can exhaust Boehm's mark stack or Darwin's thread limit.
	if hasTag("gc.boehm") || darwin {
		r.skipTests("internal/synctest", "TestWaitGroupManyBubbles")
	}
	blockGC := hasTag("gc.precise") || hasTag("gc.conservative")
	// The block GCs stop with out of memory instead of failing these huge allocations.
	if hosted && blockGC {
		r.skipTests("crypto/sha3", "TestCSHAKELargeS")
		r.skipTests("image/png", "TestDimensionOverflow")
	}
	// Bubble ownership checks start subprocesses.
	if !linux {
		r.skipTests("internal/synctest",
			"TestChannelMovedOutOfBubble",
			"TestTimerFromInsideBubble",
			"TestWaitGroupMovedIntoBubble",
			"TestWaitGroupMovedOutOfBubble",
			"TestWaitGroupMovedBetweenBubblesWithNonZeroCount",
		)
	}
	// The skip output check starts a subprocess.
	if !linux {
		r.skipTests("testing/synctest", "TestSkip")
	}
	// These cases check caller locations.
	r.skipTests("testing/synctest",
		"TestFatal",
		"TestError",
		"TestVerboseError",
		"TestVerboseSkip",
		"TestHelper",
	)
	// The HTTP case needs Transport.DialContext and ExpectContinueTimeout.
	r.skipTests("testing/synctest", "TestHTTPTransport100Continue")

	if !hosted {
		// Go 1.28 adds this test. TinyGo aligns int64 to 4 bytes on wasm and 32-bit RISC-V.
		r.skipTests("internal/goarch", "TestInt64Align")
	}
	if browser || baremetal {
		// Go 1.28 reads GOROOT/lib/fips140 in this test. These targets have no host file system.
		r.skipTests("internal/buildcfg", "TestIsFIPSVersion")
	}
	// The wasm call stack runs out before encoding/json/v2 detects the cycle at depth 1000.
	if wasi {
		r.skipTests("html/template", "TestJSValEscaperCycles")
	}
	// Template depth checks run with larger stacks on Linux and macOS.
	if !linux && !darwin {
		r.skipTests("html/template", "TestMaxExecDepth")
		r.skipTests("text/template", "TestMaxExecDepth")
	}
	// The Windows host volume mounted as the WASI root lacks /dev/null.
	if hostOS == "windows" && (wasip1 || wasip2 || wasip3) {
		r.skipTests("html/template", "TestEmptyTemplateHTML")
	}
	// Go 1.28 reads GOROOT in this test. GOROOT can be on a volume that is not mounted.
	if hostOS == "windows" && wasip1 {
		r.skipTests("internal/buildcfg", "TestIsFIPSVersion")
	}
	// The merged bigmod directory links testdata to GOROOT on another volume.
	if hostOS == "windows" && wasip1 {
		r.skipPackage("crypto/internal/fips140/bigmod")
	}
	if windows {
		// TestBSSHasZeros invokes gcc through os/exec, unimplemented on Windows.
		r.skipTests("debug/pe", "TestBSSHasZeros")
		// TestWalkDir needs File.Chdir, a stub in src/os/file_windows.go.
		r.skipTests("io/fs", "TestWalkDir")
	}

	return r
}
