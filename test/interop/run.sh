#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 The go-spop Maintainers
#
# SPDX-License-Identifier: MIT

# Runs the interoperability tests, one directory after the other. A failure doesn't keep the next ones from running.
#
# Usage:
#   run.sh             Run all of them.
#   run.sh <name>...   Run those of the named directories, such as "haproxy".

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

if [[ $# -eq 0 ]]; then
  for SCRIPT in */run.sh; do
    set -- "$@" "$(dirname "${SCRIPT}")"
  done
fi

FAILED=()

for NAME in "$@"; do
  echo "==> ${NAME}"
  "./${NAME}/run.sh" || FAILED+=("${NAME}")
done

if [[ ${#FAILED[@]} -ne 0 ]]; then
  echo "failed: ${FAILED[*]}" >&2
  exit 1
fi
