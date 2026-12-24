#!/usr/bin/env bash
# Download the pinned mihomo kernel and GeoIP database into package/app/bin.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/package/app/bin"
VERSION="${MIHOMO_VERSION:-v1.19.34}"
URL="${MIHOMO_URL:-https://github.com/MetaCubeX/mihomo/releases/download/${VERSION}/mihomo-linux-amd64-compatible-${VERSION}.gz}"
SHA="${MIHOMO_SHA256:-5b6644c487e5dffae86b0e0e9bb5cec445579a3a9d03977c09576fee2aeefc01}"
GEO_URL="${GEOIP_URL:-https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb}"
GEO_SHA="${GEOIP_SHA256:-f38b37e6616b11eb32142cc73303f277b6504491e15c7edf9afba0c7a72cd775}"
mkdir -p "$DEST"
sha256_check() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c -
  else
    shasum -a 256 -c -
  fi
}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [ ! -f "$DEST/mihomo" ]; then
  echo "Downloading mihomo ${VERSION}..."
  curl -fL --retry 3 "$URL" -o "$work/mihomo.gz"
  gzip -dc "$work/mihomo.gz" > "$work/mihomo"
  echo "$SHA  $work/mihomo" | sha256_check
  mv "$work/mihomo" "$DEST/mihomo"
fi
echo "$SHA  $DEST/mihomo" | sha256_check
chmod +x "$DEST/mihomo"
if [ ! -f "$DEST/geoip.metadb" ]; then
  echo "Downloading geoip.metadb..."
  curl -fL --retry 3 "$GEO_URL" -o "$work/geoip.metadb"
  echo "$GEO_SHA  $work/geoip.metadb" | sha256_check
  mv "$work/geoip.metadb" "$DEST/geoip.metadb"
fi
echo "$GEO_SHA  $DEST/geoip.metadb" | sha256_check
echo "mihomo: $VERSION (linux/amd64)"
echo "done: $DEST"
