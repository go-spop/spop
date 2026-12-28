#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 The go-spop Maintainers
#
# SPDX-License-Identifier: MIT

# Tests the client with an agent made with haproxy-spoe-rs, a library in Rust, which takes cargo to build.
#
# Usage:
#   run.sh [flags]   Run the tests, with any flags for go test.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

go test . -count 1 -race "$@"
