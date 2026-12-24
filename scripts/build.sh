#!/usr/bin/env bash
# Build Anime RSS for fnOS x86 (linux/amd64) and produce an .fpk with fnpack.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APPNAME="animerss"
if [ -z "${FNPACK:-}" ] && [ -x "$ROOT/.tools/fnpack" ]; then
  FNPACK="$ROOT/.tools/fnpack"
fi
FNPACK="${FNPACK:-fnpack}"

echo "==> go test"
(cd "$ROOT/server" && go test ${TEST_OVERLAY:+-overlay="$TEST_OVERLAY"} ./...)

echo "==> build backend (linux/amd64)"
mkdir -p "$ROOT/package/app/bin" "$ROOT/package/app/www"
(cd "$ROOT/server" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$ROOT/package/app/bin/animerss-server" ./cmd/animerss-server)

echo "==> build frontend"
(cd "$ROOT/web" && npm ci --no-audit --no-fund && npm run build)

echo "==> verify assets"
[ -f "$ROOT/package/app/www/index.html" ] || { echo "missing frontend"; exit 1; }
[ -x "$ROOT/package/app/bin/animerss-server" ] || { echo "missing server"; exit 1; }
if [ "${SKIP_MIHOMO:-0}" != "1" ]; then
  "$ROOT/scripts/fetch-mihomo.sh"
fi
cp -f "$ROOT/LICENSE" "$ROOT/package/LICENSE"
cp -f "$ROOT/THIRD_PARTY_NOTICES.md" "$ROOT/package/THIRD_PARTY_NOTICES.md"
mkdir -p "$ROOT/package/licenses" "$ROOT/package/app/licenses"
cp -f "$ROOT/licenses/GPL-3.0.txt" "$ROOT/package/licenses/GPL-3.0.txt"
cp -f "$ROOT/licenses/GPL-3.0.txt" "$ROOT/package/app/licenses/GPL-3.0.txt"
cp -f "$ROOT/THIRD_PARTY_NOTICES.md" "$ROOT/package/app/THIRD_PARTY_NOTICES.md"
cp -f "$ROOT/LICENSE" "$ROOT/package/app/LICENSE"
find "$ROOT/package" -name '.DS_Store' -delete
chmod +x "$ROOT/package/app/bin/animerss-server" "$ROOT/package/cmd/"* 2>/dev/null || true

if ! command -v "$FNPACK" >/dev/null 2>&1; then
  echo "fnpack not found. Install official fnpack 1.2.3, or set FNPACK=/path/to/fnpack." >&2
  exit 1
fi
echo "==> fnpack build"
if [ "${FNPACK_NOSIGN:-0}" = "1" ]; then
  (cd "$ROOT/package" && "$FNPACK" build --nosign)
else
  (cd "$ROOT/package" && "$FNPACK" build)
fi
echo "done: $ROOT/package/${APPNAME}.fpk"
