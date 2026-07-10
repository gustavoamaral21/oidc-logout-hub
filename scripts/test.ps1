# Runs the full test suite (race detector + coverage) inside a Linux container,
# avoiding Windows Smart App Control / WDAC blocking unsigned test binaries.
#
# Usage:  pwsh ./scripts/test.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
docker run --rm -v "${root}:/src" -w /src golang:1.26 go test -race -cover ./...
