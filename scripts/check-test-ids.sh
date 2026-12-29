#!/bin/sh
# Compares the threat model with the tests. Every V-number in the verification
# table needs a test that mentions it, unless the table calls it manual.
set -eu
cd "$(dirname "$0")/.."

promised=$(mktemp)
tested=$(mktemp)
trap 'rm -f "$promised" "$tested"' EXIT INT TERM

grep -E '^\| V-[0-9]{2} \|' docs/THREAT_MODEL.md | grep -v '| Manual' |
	grep -oE '^\| V-[0-9]{2}' | tr -d '| ' | sort -u >"$promised"
grep -rhoE 'V-[0-9]{2}' --include='*_test.go' --include='*.test.ts' --include='check-*.sh' \
	cmd internal test web/test web/browser scripts | sort -u >"$tested"

[ -s "$promised" ] || { echo "Found no verification table" >&2; exit 1; }
missing=$(comm -23 "$promised" "$tested")
unknown=$(comm -13 "$promised" "$tested")
if [ -n "$missing$unknown" ]; then
	echo "Without a test:" $missing >&2
	echo "Not in the threat model:" $unknown >&2
	exit 1
fi
echo "All $(wc -l <"$promised" | tr -d ' ') automatic checks of the threat model have a test"
