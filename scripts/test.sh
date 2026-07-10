#!/usr/bin/env bash
# Runs the full test suite (race detector + coverage) inside a Linux container.
#
# Usage:  ./scripts/test.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
docker run --rm -v "${root}:/src" -w /src golang:1.26 go test -race -cover ./...
