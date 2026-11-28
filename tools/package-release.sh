#!/usr/bin/env bash
# Turns the raw build outputs in $1 into the few files a person should download, in $2.
#   Windows : SyncAmp-Setup.exe            (the only Windows file: service + app + autostart)
#   macOS   : SyncAmp-macos.zip            (the app, with the service inside)
#   Linux   : syncamp-linux-<arch>.tar.gz  (amd64 also carries the optional desktop icon)
# The raw per-component executables stay in the build artifacts; they are deliberately NOT
# published, so nobody has to guess which of several .exe files to run.
set -euo pipefail
IN="${1:?input dir}"; OUT="${2:?output dir}"
rm -rf "$OUT"; mkdir -p "$OUT"

cp "$IN/SyncAmp-Setup.exe" "$OUT/"
if [ -f "$IN/SyncAmp-macos.zip" ]; then cp "$IN/SyncAmp-macos.zip" "$OUT/"; else echo "note: no macOS app in this build"; fi

T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
mkdir -p "$T/amd64" "$T/arm64"
cp "$IN/syncamp-linux-amd64"     "$T/amd64/syncamp"
cp "$IN/syncamp-app-linux-amd64" "$T/amd64/syncamp-app"
cp "$IN/syncamp-linux-arm64"     "$T/arm64/syncamp"
chmod 0755 "$T"/*/*
tar -C "$T/amd64" -czf "$OUT/syncamp-linux-amd64.tar.gz" syncamp syncamp-app
tar -C "$T/arm64" -czf "$OUT/syncamp-linux-arm64.tar.gz" syncamp

(cd "$OUT" && sha256sum -- * > SHA256SUMS)
ls -l "$OUT"
