#!/bin/sh
# Update the packages listed below each "# program flags" line in the golden file.
set -e

golden=testdata/example-imports.txt
export GOOS=linux GOARCH=amd64

updated=$(grep '^# ' $golden | while read -r _ program flags; do
	deps=$(${TINYGO:-tinygo} list $flags -deps "$program")
	echo "# $program${flags:+ $flags}"
	echo "$deps" | grep -vxF "$program" | LC_ALL=C sort
	echo
done)
echo "$updated" > $golden
