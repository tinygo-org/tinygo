#!/bin/sh
set -eu

revision=$1
dest=lib/compiler-rt-builtins
if [ -f "$dest/.revision" ] && [ "$(cat "$dest/.revision")" = "$revision" ]; then
    exit 0
fi

tmp=$(mktemp -d lib/.compiler-rt.XXXXXX)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp"
git -C "$tmp" remote add origin https://github.com/tinygo-org/llvm-project
git -C "$tmp" sparse-checkout set compiler-rt/lib/builtins
git -C "$tmp" fetch --quiet --depth=1 --filter=blob:none -- origin "$revision"
test "$(git -C "$tmp" rev-parse FETCH_HEAD)" = "$revision"
git -C "$tmp" checkout --quiet --detach FETCH_HEAD
mv "$tmp/compiler-rt/LICENSE.TXT" "$tmp/compiler-rt/lib/builtins/"
printf '%s\n' "$revision" > "$tmp/compiler-rt/lib/builtins/.revision"
rm -rf "$dest"
mv "$tmp/compiler-rt/lib/builtins" "$dest"
