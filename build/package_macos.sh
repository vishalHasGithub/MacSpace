#!/bin/sh
set -eu

VERSION="1.0.2"
APP_NAME="MacSpace"
OUT_DIR="build/bin"
APP_DIR="${OUT_DIR}/${APP_NAME}.app"
ICONSET_DIR="build/darwin/appicon.iconset"
BASE_PNG="build/darwin/appicon-1024.png"

mkdir -p "${OUT_DIR}" "${ICONSET_DIR}"

echo "1) Generating app icon (pure Go + Wails v3 icon generator)..."
go run build/generate_icon.go "${BASE_PNG}"
rm -rf "${ICONSET_DIR}"
WAILS_BIN="/Users/vishal/go/bin/wails3"
if command -v wails3 >/dev/null 2>&1; then
  WAILS_BIN="wails3"
fi
"${WAILS_BIN}" generate icons -input "${BASE_PNG}" -macfilename "build/darwin/appicon.icns" -windowsfilename "${OUT_DIR}/tmp-icon.ico"
rm -f "${OUT_DIR}/tmp-icon.ico"

echo "2) Building ${APP_NAME} binary (arm64, macOS 13+)..."
rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
CGO_ENABLED=1 \
CGO_CFLAGS="-mmacosx-version-min=13.0" \
CGO_LDFLAGS="-mmacosx-version-min=13.0" \
MACOSX_DEPLOYMENT_TARGET=13.0 \
GOARCH=arm64 \
GOOS=darwin \
go build -tags production -trimpath -ldflags "-s -w" -o "${APP_DIR}/Contents/MacOS/${APP_NAME}" .

cp build/darwin/Info.plist "${APP_DIR}/Contents/Info.plist"
cp build/darwin/appicon.icns "${APP_DIR}/Contents/Resources/appicon.icns"

echo "3) Applying free local ad-hoc signature..."
codesign --force --deep --sign - "${APP_DIR}"

echo "4) Creating DMG installer via built-in hdiutil..."
DMG_PATH="${OUT_DIR}/${APP_NAME}-${VERSION}-arm64.dmg"
rm -f "${DMG_PATH}"
STAGE_DIR="$(mktemp -d)"
trap 'rm -rf "${STAGE_DIR}"' EXIT
cp -R "${APP_DIR}" "${STAGE_DIR}/${APP_NAME}.app"
ln -s /Applications "${STAGE_DIR}/Applications"
if command -v diskutil >/dev/null 2>&1 && diskutil image create from --help >/dev/null 2>&1; then
  diskutil image create from --volumeName "${APP_NAME}" --format UDZO "${STAGE_DIR}" "${DMG_PATH}" >/dev/null
else
  hdiutil create -volname "${APP_NAME}" -srcfolder "${STAGE_DIR}" -ov -format UDZO "${DMG_PATH}" >/dev/null
fi

echo "5) Generating SHA-256 checksum..."
(cd "${OUT_DIR}" && shasum -a 256 "${APP_NAME}-${VERSION}-arm64.dmg" > SHA256SUMS.txt)

echo "Done:"
ls -lh "${APP_DIR}/Contents/MacOS/${APP_NAME}" "${DMG_PATH}" "${OUT_DIR}/SHA256SUMS.txt"
cat "${OUT_DIR}/SHA256SUMS.txt"
