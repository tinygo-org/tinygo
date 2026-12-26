# Build the release tarball and the Debian package.

# GNU install. The BSD install on macOS has no -D and -t options.
ifeq ($(uname),Darwin)
    INSTALL ?= $(call errifempty,$(shell command -v ginstall 2> /dev/null),ginstall not found. Run "brew install coreutils")
else
    INSTALL ?= install
endif
INSTALL_PROGRAM = $(INSTALL) -D -p -m 755
INSTALL_DATA = $(INSTALL) -D -p -m 644

# Install the directory trees $(2), which are relative to $(1), below $(3).
# Skip hidden files, like the .git file of a submodule.
define install-trees
@echo installing $(3)
@cd $(1) && dirs=$$(find -H $(2) -name '.?*' -prune -o -type d -print) && \
for dir in $$dirs; do \
	find -H $$dir -maxdepth 1 -type f ! -name '.*' -perm -100 \
		-exec $(INSTALL_PROGRAM) -t $(abspath $(3))/$$dir {} + && \
	find -H $$dir -maxdepth 1 -type f ! -name '.*' ! -perm -100 \
		-exec $(INSTALL_DATA) -t $(abspath $(3))/$$dir {} + || exit 1; \
done
endef

RELEASE_DIR = build/release/tinygo
DEB_DIR = build/release-deb/usr/local

RELEASE_TREES = \
	lib/bdwgc \
	lib/CMSIS/CMSIS/Include \
	lib/macos-minimal-sdk \
	$(addprefix lib/mingw-w64/mingw-w64-crt/, \
		def-include gdtoa include math/x86 misc stdio) \
	$(addprefix lib/mingw-w64/mingw-w64-headers/, \
		crt defaults/include include) \
	$(addprefix lib/musl/arch/, \
		aarch64 arm generic i386 mips riscv64 x86_64) \
	lib/musl/include \
	$(addprefix lib/musl/src/, \
		conf ctype env errno exit fcntl include internal legacy linux \
		locale malloc math misc mman multibyte process sched select signal \
		stat stdio stdlib string thread time unistd) \
	lib/nrfx \
	$(addprefix lib/picolibc/libc/, \
		ctype include locale machine/aarch64/machine machine/aarch64/sys \
		machine/avr machine/riscv/machine machine/xtensa stdio stdlib string) \
	$(addprefix lib/picolibc/libm/, \
		bessel classification common comparison error_gamma exponential fma \
		hyperbolic include machine/aarch64 machine/riscv manipulation max_min \
		nearest_integer power remainder support trigonometric) \
	lib/wasi-libc/dlmalloc/src \
	$(addprefix lib/wasi-libc/libc-bottom-half/, \
		cloudlibc headers sources) \
	$(addprefix lib/wasi-libc/libc-top-half/, \
		headers sources) \
	$(addprefix lib/wasi-libc/libc-top-half/musl/, \
		arch/generic arch/wasm32 include) \
	$(addprefix lib/wasi-libc/libc-top-half/musl/src/, \
		conf dirent env errno exit fcntl fenv include internal legacy \
		locale math misc multibyte network stat stdio stdlib string thread \
		time unistd) \
	lib/wasi-libc/wasi/p2/wit \
	lib/wasi-libc/wasi/p3/wit \
	lib/xtensa/include \
	src \
	targets

build/release: tinygo gen-device $(if $(filter 1,$(USE_SYSTEM_BINARYEN)),,binaryen)
	$(INSTALL_PROGRAM) -t $(RELEASE_DIR)/bin build/tinygo$(EXE)
ifneq ($(USE_SYSTEM_BINARYEN),1)
	$(INSTALL_PROGRAM) -t $(RELEASE_DIR)/bin build/wasm-opt$(EXE)
endif
	$(call install-trees,.,$(RELEASE_TREES),$(RELEASE_DIR))
	$(call install-trees,$(LLVM_PROJECTDIR)/compiler-rt/lib/builtins,.,$(RELEASE_DIR)/lib/compiler-rt-builtins)
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/compiler-rt-builtins $(LLVM_PROJECTDIR)/compiler-rt/LICENSE.TXT
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/clang/include $(CLANG_SRC)/lib/Headers/*.h
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/CMSIS lib/CMSIS/README.md
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/musl lib/musl/COPYRIGHT
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/musl/crt lib/musl/crt/crt1.c
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/mingw-w64/mingw-w64-crt/crt lib/mingw-w64/mingw-w64-crt/crt/pseudo-reloc.c
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib/mingw-w64/mingw-w64-crt/lib-common \
		lib/mingw-w64/mingw-w64-crt/lib-common/api-ms-win-crt-* \
		lib/mingw-w64/mingw-w64-crt/lib-common/advapi32.def.in \
		lib/mingw-w64/mingw-w64-crt/lib-common/kernel32.def.in \
		lib/mingw-w64/mingw-w64-crt/lib-common/msvcrt.def.in
	$(INSTALL_DATA) -t $(RELEASE_DIR)/lib \
		lib/picolibc-stdio.c \
		lib/wasi-libc-lockfile-stub.c \
		lib/wasi-libc-wasip2-stub.c \
		lib/wasi-libc-wasip3-stub.c

release:
	tar -czf build/release.tar.gz -C build/release tinygo

DEB_ARCH ?= native
deb:
	$(call install-trees,$(RELEASE_DIR),.,$(DEB_DIR)/lib/tinygo)
	$(INSTALL) -d $(DEB_DIR)/bin
	ln -sf ../lib/tinygo/bin/tinygo $(DEB_DIR)/bin/tinygo
	fpm -f -s dir -t deb -n tinygo -a $(DEB_ARCH) -v $(shell grep "const version = " goenv/version.go | awk '{print $$NF}' | tr - '~') -m '@tinygo-org' --description='TinyGo is a Go compiler for small places.' --license='BSD 3-Clause' --url=https://tinygo.org/ --deb-changelog CHANGELOG.md -p build/release.deb -C ./build/release-deb

ifneq ($(RELEASEONLY), 1)
release: build/release
deb: build/release
endif
