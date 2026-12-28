#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 The go-spop Maintainers
#
# SPDX-License-Identifier: MIT

# Tests the agent with each version of HAProxy, in a container that Docker starts and removes.
#
# Usage:
#   run.sh [flags]   Run the tests, with any flags for go test. Set SPOP_INTEROP_HAPROXY to the versions to test with, such
#                    as "3.4,3.5".

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

go test . -count 1 -race "$@"
