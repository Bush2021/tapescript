#!/bin/bash
# Compiles the tests, for GOOS and GOARCH, and runs them, here or on a
# computer without Go: test.sh compile|run <folder of the compiled tests>
# With SHOTS set, it draws the pages in Chinese and English there.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p "$2"
tests="$(cd "$2" && pwd)"

compile() {
	go test -c -ldflags="-s -w" -o "$tests/" ./...
	local module path
	module="$(go list -m)"
	go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | while read -r path; do
		path=".${path#"$module"}"
		[ "$path" != . ] && echo "$(basename "$path") $path" || echo "$(basename "$module") ."
	done > "$tests/packages"
}

logs="$(mktemp -d)"
trap 'rm -rf "$logs"' EXIT
failed=0

try() { # <name> <package's folder> <command>
	local name="$1" began=$SECONDS
	if (cd "$2" && "${@:3}") > "$logs/$name" 2>&1; then
		echo "ok    $name  $((SECONDS - began)) s"
	else
		echo "FAIL  $name"
		cat "$logs/$name"
		return 1
	fi
}

draw() { # <language>
	mkdir -p "$SHOTS/$1"
	try "pages in $1" internal/app env MYGO_LOCALE="$1" TAPESCRIPT_MODELS="$logs/models" TAPESCRIPT_PREVIEW="$SHOTS/$1" \
		"$tests/app.test" -test.timeout 10m -test.run TestPreview
}

run() {
	chmod +x "$tests"/*.test
	local name folder
	# One after the other: some tests depend on the clock.
	while read -r name folder; do
		try "$name" "$folder" "$tests/$name.test" -test.timeout 10m || failed=1
	done < "$tests/packages"
	if [ -n "${SHOTS:-}" ]; then
		# The pictures list models by their files' names alone, so empty
		# files stand in for them.
		mkdir "$logs/models"
		: > "$logs/models/cohere-transcribe-2.0-nano-Q8_0.gguf"
		: > "$logs/models/Qwen3-ASR-0.6B-Q8_0.gguf"
		draw zh-Hans & local zh=$!
		draw en || failed=1
		wait $zh || failed=1
	fi
	exit $failed
}

"$1"
