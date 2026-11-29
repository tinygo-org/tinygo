#!/bin/sh
# Print the tag of the prebuilt LLVM Docker image for this source tree.
# The hash holds only the files that change the LLVM build. Dockerfile replaces
# the other make files with COPY ., so a stale copy in the image has no effect.
set -e
cd "$(dirname "$0")/.."
base=
if [ "$#" -ne 0 ]; then
    if [ "$#" -ne 2 ] || [ "$1" != --changed ] || [ -z "$2" ]; then
        echo "Usage: $0 [--changed BASE]" >&2
        exit 2
    fi
    base=$2
fi
set -- llvm-version.txt Dockerfile.llvm GNUmakefile make/config.mk make/llvm.mk
if [ -n "$base" ]; then
    if git diff --quiet --no-renames "$base" HEAD -- "$@" tools/llvm-image-tag.sh; then
        echo false
    elif [ "$?" -eq 1 ]; then
        echo true
    else
        exit 1
    fi
    exit
fi
rev=$(cut -c1-12 llvm-version.txt)
hash=$(cat "$@" | git hash-object --stdin | cut -c1-12)
echo "$rev-$hash"
