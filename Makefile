.DEFAULT_GOAL := help

OUT_DIR ?= release
release_targets := release-macos release-windows-x64 release-windows-arm64

ifneq ($(filter release $(release_targets) check-release-metadata,$(MAKECMDGOALS)),)
ifeq ($(origin BUILD_NUMBER),undefined)
BUILD_NUMBER := $(shell sh scripts/build-number.sh)
endif
endif

export VERSION BUILD_NUMBER OUT_DIR

.PHONY: help release $(release_targets) check-release-metadata check-macos
help:
	@printf '%s\n' \
		'Build all three GitHub Release ZIPs on macOS' \
		'  make release VERSION=1.5.4' \
		'' \
		'Build one ZIP with release-macos, release-windows-x64, or release-windows-arm64.' \
		'BUILD_NUMBER defaults to the UTC date and short Git commit hash (YYYYMMDD-HASH).' \
		'Set OUT_DIR to choose a destination. The default is release/.'

release: $(release_targets)

$(release_targets): release-%: check-release-metadata
	sh scripts/build-release.sh "$*" "$$VERSION" "$$BUILD_NUMBER" "$$OUT_DIR"

release-macos: check-macos

check-release-metadata:
	@printf '%s\n' "$$VERSION" | awk '/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$$/ { valid = 1 } END { exit !(NR == 1 && valid) }' || { \
		printf 'Set VERSION to a stable version such as 1.5.4.\n' >&2; exit 1; \
	}
	@printf '%s\n' "$$BUILD_NUMBER" | awk -F- '\
		/^[1-9][0-9]*$$/ || (NF == 2 && $$1 ~ /^[1-9][0-9]*$$/ && length($$1) == 8 && \
		$$2 ~ /^[0-9a-f]+$$/ && length($$2) >= 7 && length($$2) <= 40) { valid = 1 } \
		END { exit !(NR == 1 && valid) }' || { \
		printf 'Set BUILD_NUMBER to YYYYMMDD-HASH or a positive integer.\n' >&2; exit 1; \
	}
	@test -n "$$OUT_DIR" || { printf 'OUT_DIR must not be empty.\n' >&2; exit 1; }

check-macos:
	@test "$$(uname -s)" = Darwin || { \
		printf 'The macOS universal package requires macOS and the Xcode command line tools.\n' >&2; exit 1; \
	}
