#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

if [ -f ".env" ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

if [ ! -d "frontend/node_modules" ]; then
  npm --prefix frontend ci
fi

npm --prefix frontend run build

APP_VER="${APP_VERSION:-$(cat VERSION 2>/dev/null | tr -d '[:space:]' || echo "1.0.0")}"
LDFLAGS="-X main.appVersion=${APP_VER}"
if [ -n "${TG_API_ID:-}" ] && [ -n "${TG_API_HASH:-}" ]; then
  LDFLAGS="${LDFLAGS} -X main.defaultAPIID=${TG_API_ID} -X main.defaultAPIHash=${TG_API_HASH}"
fi

OUT="${OUT:-tgcleaner}"
go build -ldflags "$LDFLAGS" -o "$OUT" .

echo "Built $OUT"

if [ "$(uname -s)" = "Darwin" ]; then
  APP_BUNDLE="${APP_BUNDLE:-TG Cleaner.app}"
  rm -rf "$APP_BUNDLE"
  mkdir -p "$APP_BUNDLE/Contents/MacOS" "$APP_BUNDLE/Contents/Resources"
  cp "$OUT" "$APP_BUNDLE/Contents/MacOS/tgcleaner"
  cp "build/Info.plist" "$APP_BUNDLE/Contents/Info.plist"
  if [ -f "build/AppIcon.icns" ]; then
    cp "build/AppIcon.icns" "$APP_BUNDLE/Contents/Resources/AppIcon.icns"
  fi

  SIGN_ID="${CODESIGN_IDENTITY:--}"
  if [ "$SIGN_ID" = "-" ]; then
    codesign --force --sign - "$OUT"
    codesign --force --deep --sign - "$APP_BUNDLE"
    echo "Signed $APP_BUNDLE (ad-hoc local signature)"
  else
    codesign --force --options runtime --timestamp --sign "$SIGN_ID" "$OUT"
    codesign --force --deep --options runtime --timestamp --sign "$SIGN_ID" "$APP_BUNDLE"
    echo "Signed $APP_BUNDLE with identity: $SIGN_ID"
    if [ -n "${NOTARY_PROFILE:-}" ]; then
      ditto -c -k --keepParent "$APP_BUNDLE" "${APP_BUNDLE}.zip"
      xcrun notarytool submit "${APP_BUNDLE}.zip" --keychain-profile "$NOTARY_PROFILE" --wait
      xcrun stapler staple "$APP_BUNDLE"
      rm -f "${APP_BUNDLE}.zip"
      echo "Notarized and stapled $APP_BUNDLE"
    fi
  fi

  codesign --verify --deep --strict "$APP_BUNDLE"
  echo "Verified signature for $APP_BUNDLE"
fi
