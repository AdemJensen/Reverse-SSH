#!/bin/sh
set -eu

build_date=$(date -u +%Y%m%d)
commit=$(git rev-parse --short=7 HEAD)
printf '%s-%s\n' "$build_date" "$commit"
