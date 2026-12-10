#!/bin/sh
set -eu

out="${1:-./release}"
version="${2:-}"
build_number="${3:-}"
mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$(dirname "$0")/.."

version=${version:-$(plutil -extract CFBundleShortVersionString raw -o - scripts/Info.plist)}
if [ -z "$build_number" ]; then
  if [ -e .git ]; then
    build_number=$(sh scripts/build-number.sh)
  else
    build_number=$(plutil -extract CFBundleVersion raw -o - scripts/Info.plist)
  fi
fi

bundle_version=$build_number
# CFBundleVersion accepts numeric components. Keep the full build ID separately.
case "$build_number" in
  [0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-*)
    build_date=${build_number%%-*}
    year=${build_date%????}
    month_day=${build_date#????}
    month=${month_day%??}
    day=${month_day#??}
    bundle_version="$year.${month#0}.${day#0}"
    ;;
esac
ldflags="-s -w -X reversessh/internal/appinfo.version=$version -X reversessh/internal/appinfo.build=$build_number"

staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT
app="$out/Reverse SSH.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

for arch in arm64 amd64; do
  MACOSX_DEPLOYMENT_TARGET=13.0 GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 \
    go build -trimpath -ldflags="$ldflags" -o "$staging/ReverseSSH-$arch" .
done

lipo -create "$staging/ReverseSSH-arm64" "$staging/ReverseSSH-amd64" -output "$app/Contents/MacOS/ReverseSSH"
cp scripts/Info.plist "$app/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$bundle_version" "$app/Contents/Info.plist"
plutil -insert ReverseSSHBuild -string "$build_number" "$app/Contents/Info.plist"
swift -module-cache-path "$staging/swift-modules" scripts/icon.swift "$app/Contents/Resources/AppIcon.icns"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
