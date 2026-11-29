#!/usr/bin/env bash
set -euo pipefail

policy=(.github/workflows/pr.yml .github/workflows/pr-checks.sh)
build=(GNUmakefile make .gitmodules go.mod go.sum llvm-version.txt .github/actions/submodules)
compiler=("${build[@]}" ':(glob)*.go' builder cgo compileopts compiler goenv interp loader transform)

check() {
    local name=$1
    shift
    if git diff --quiet --no-renames HEAD^1 HEAD -- "${policy[@]}" "$@"; then
        echo "$name=false"
    elif [[ $? == 1 ]]; then
        echo "$name=true"
    else
        echo "Could not select $name checks" >&2
        return 1
    fi
}

check llvm "${compiler[@]}" .github/actions/setup-llvm .github/actions/gen-device \
    .github/workflows/linux.yml
check macos "${compiler[@]}" ':(glob)src/**/*darwin*' ':(glob)src/**/*unix*' \
    ':(glob)targets/*darwin*' lib/macos-minimal-sdk .github/actions/setup-llvm-macos \
    .github/actions/gen-device .github/workflows/build-macos.yml
check windows "${compiler[@]}" ':(glob)src/**/*windows*' ':(glob)targets/*windows*' \
    lib/mingw-w64 .github/actions/setup-windows-build .github/actions/gen-device \
    .github/workflows/windows.yml
check compat "${build[@]}" goenv compileopts/config.go Dockerfile Dockerfile.llvm \
    .github/actions/gen-device .github/workflows/compat.yml
check nix flake.nix flake.lock .gitmodules go.mod go.sum llvm-version.txt \
    .github/workflows/nix.yml
