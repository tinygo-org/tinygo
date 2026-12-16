#!/bin/sh

# Build a firmware image for memci, with the compiler of the current checkout.
#
# usage: memci-build.sh <device family> <tinygo build arguments>
#
# memci runs this in the checkout under test ($GITHUB_WORKSPACE) and in a bare
# worktree of the base commit, which has no submodules, LLVM or device files.

set -eu

family="$1"
shift

git submodule update --init --depth=1 --jobs=4

if [ ! -e llvm-build ]; then
    if cmp -s llvm-version.txt "$GITHUB_WORKSPACE/llvm-version.txt"; then
        ln -s "$GITHUB_WORKSPACE/llvm-build" llvm-build
        ln -s "$GITHUB_WORKSPACE/llvm-project" llvm-project
    else
        # The change under test updates LLVM.
        sudo apt-get update
        sudo apt-get install --no-install-recommends --yes ninja-build
        make llvm-source
        make llvm-build ASSERT=1
    fi
fi

make "gen-device-$family"
make tinygo

# Cached C libraries are not keyed on their sources, so the two checkouts must
# not share a cache. Keep it outside the checkout, because memci names source
# files relative to that.
export XDG_CACHE_HOME="$RUNNER_TEMP/memci-cache/$(basename "$PWD")"
mkdir -p build/memci
./build/tinygo build "$@"
