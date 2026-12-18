#!/usr/bin/env bash
# Build and launch the Turing Machine Simulator.
# Usage: ./run.sh [flags]   e.g.  ./run.sh   or   ./run.sh -machine anbm -input aabb
set -euo pipefail
cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is not installed. Install it with 'brew install go' or from https://go.dev/dl/ and try again." >&2
  exit 1
fi

go build -o tmsim .
exec ./tmsim "$@"
