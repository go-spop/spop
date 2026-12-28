#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 The go-spop Maintainers
#
# SPDX-License-Identifier: MIT

# Replaces the fixtures in test/fixtures/haproxy with the frames that HAProxy sends now, and records its version beside
# them. Set SPOP_INTEROP_HAPROXY to only do so for some versions, such as "3.4,3.5".

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

SPOP_INTEROP_RECORD=1 go test . -count 1 -run '^TestRecordFixtures$' "$@"
