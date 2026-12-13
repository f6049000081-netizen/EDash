#!/bin/sh
# Builds the Play Store bundle with the release hardening on. Usage from app/ (Git Bash):
#   ./build-release.sh https://api.example.com
# Needs android/key.properties and the keystore it names (see README.md, "Release builds").
# Output: build/app/outputs/bundle/release/app-release.aab, plus build/symbols/ (keep it, never ship it:
# it turns obfuscated crash reports back into readable stack traces, and it's git-ignored).
set -e
url="$1"
case "$url" in
  https://*) ;;
  *) echo "usage: $0 https://api.example.com  (release builds talk to the API over HTTPS only)" >&2; exit 2 ;;
esac
if [ ! -f android/key.properties ]; then
  echo "android/key.properties is missing: release builds need the real signing key (README.md, Release builds)" >&2
  exit 2
fi
exec ./flutterw.sh "flutter pub get && flutter build appbundle --release --obfuscate --split-debug-info=build/symbols --dart-define=API_BASE_URL=$url"
