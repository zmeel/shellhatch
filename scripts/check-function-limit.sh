#!/bin/sh
# Proves that both linters accept a 20-line function and refuse a 21-line one.
# Without this, a changed linter setting could silently switch the rule off.
set -eu

cd "$(dirname "$0")/.."
# The normal checks skip these folders, so this can run at the same time.
go_probe=testdata/limitprobe
web_probe=web/limitprobe
output=$(mktemp -d)
trap 'rm -rf "$go_probe" "$web_probe" "$output"; rmdir testdata 2>/dev/null || true' EXIT INT TERM

# Prints a function with the given number of lines in total.
print_function() {
	opening=$1 statement=$2 total=$3
	echo "$opening"
	yes "$statement" | head -n $((total - 2))
	echo "}"
}

write_probes() {
	mkdir -p "$go_probe" "$web_probe"
	echo '{ "extends": "../tsconfig.json", "include": ["."] }' >"$web_probe/tsconfig.json"
	{
		echo "package limitprobe"
		print_function "func Allowed(count int) {" "	count++" 20
		print_function "func Refused(count int) {" "	count++" 21
	} >"$go_probe/probe.go"
	{
		print_function "export function allowed(count: number): void {" "  count++;" 20
		print_function "export function refused(count: number): void {" "  count++;" 21
	} >"$web_probe/probe.ts"
}

expect_only_refused() {
	language=$1 report=$2 rule=$3
	if [ "$(grep -c "$rule" "$report")" -ne 1 ] || ! grep "$rule" "$report" | grep -qi "refused"; then
		echo "The 20-line limit does not work for $language:" >&2
		cat "$report" >&2
		exit 1
	fi
	echo "20-line limit works for $language"
}

write_probes
# Both commands must fail here, so their exit status is ignored on purpose.
go tool -modfile=tools/go.mod golangci-lint run --allow-parallel-runners \
	--enable-only funlen "./$go_probe" >"$output/go" 2>&1 &
(cd web && npx eslint --no-ignore limitprobe/probe.ts) >"$output/web" 2>&1 &
wait
expect_only_refused Go "$output/go" "(funlen)"
expect_only_refused TypeScript "$output/web" "max-lines-per-function"
