#!/usr/bin/env bash
# Surface diff between the pinned hypermeow engine and upstream whatsmeow.
#
# The engine swap (go.mau.fi/whatsmeow -> github.com/polymorfa/hypermeow)
# trades upstream currency for meowcaller's VoIP hook. Every bump must
# re-audit what the fork is missing, because the failures this caught
# live were mostly silent: proto fields that do not exist (sticker audio),
# event fields that vanish from webhook payloads (IsBotForwarded & co),
# and Client methods whose signatures drifted (blocklist). Compile errors
# only cover the first class.
#
# Usage: scripts/check-engine-surface.sh [whatsmeow-dir] [hypermeow-dir]
# Defaults resolve both from the local module cache (any cached version;
# the newest whatsmeow and the go.mod-pinned hypermeow).
set -uo pipefail
cd "$(dirname "$0")/.."

modcache() { go env GOMODCACHE 2>/dev/null || echo "$HOME/go/pkg/mod"; }
MC="$(modcache)"

TULIR="${1:-$(ls -d "$MC"/go.mau.fi/whatsmeow@* 2>/dev/null | sort | tail -1)}"
PIN="$(grep -E '^\s*github.com/polymorfa/hypermeow ' go.mod | awk '{print $2}')"
HYPER="${2:-$MC/github.com/polymorfa/hypermeow@$PIN}"

for d in "$TULIR" "$HYPER"; do
	if [ ! -d "$d" ]; then
		echo "engine dir not found: $d" >&2
		echo "seed the module cache first (go mod download), or pass dirs explicitly" >&2
		exit 2
	fi
done

echo "whatsmeow : $TULIR"
echo "hypermeow : $HYPER ($PIN)"
echo

echo "== Client methods only in whatsmeow (missing in hypermeow) =="
diff \
	<(grep -rh "^func (cli \*Client) [A-Z]" "$TULIR"/*.go | grep -oE "\(cli \*Client\) [A-Za-z]+" | awk '{print $2}' | sort -u) \
	<(grep -rh "^func (cli \*Client) [A-Z]" "$HYPER"/*.go | grep -oE "\(cli \*Client\) [A-Za-z]+" | awk '{print $2}' | sort -u) \
	| grep '^<' || echo "(none)"

echo
echo "== Client method signature changes (same name, different signature) =="
join_names() {
	grep -rh "^func (cli \*Client) [A-Z]" "$1"/*.go | sed -E 's/ \{.*//' | sed -E 's/^func \(cli \*Client\) ([A-Za-z]+).*/\1/' | sort -u
}
# Compare full signature lines keyed by method name.
paste_names() {
	grep -rh "^func (cli \*Client) [A-Z]" "$1"/*.go | sed -E 's/ \{.*//' | sort -t')' -k2
}
diff <(paste_names "$TULIR") <(paste_names "$HYPER") | grep -E '^[<>] func' | grep -vE "Business|Catalog|Collection|Appeal|Identity|Merchant|InjectNode|Resolve|DeleteNewsletter" || true

echo
echo "== waE2E.Message fields only in whatsmeow =="
python3 - "$TULIR" "$HYPER" <<'PY'
import re, sys
def fields(path, typename):
    try:
        src = open(path).read()
    except FileNotFoundError:
        return set()
    m = re.search(r'type %s struct \{(.*?)\n\}' % typename, src, re.S)
    if not m:
        return set()
    return set(re.findall(r'^\t([A-Z][A-Za-z0-9_]+)\s', m.group(1), re.M))
tulik, hyper = sys.argv[1], sys.argv[2]
for name, tf, hf in [
    ("waE2E.Message", "proto/waE2E/WAWebProtobufsE2E.pb.go", "proto/waE2E/WAWebProtobufsE2E.pb.go"),
    ("waE2E.StickerMessage", "proto/waE2E/WAWebProtobufsE2E.pb.go", "proto/waE2E/WAWebProtobufsE2E.pb.go"),
    ("events.Message", "types/events/events.go", "types/events/events.go"),
    ("types.MessageInfo", "types/message.go", "types/message.go"),
]:
    t = fields(f"{tulik}/{tf}", name.split(".")[-1])
    h = fields(f"{hyper}/{hf}", name.split(".")[-1])
    missing = sorted(t - h)
    print(f"{name}: {', '.join(missing) if missing else '(complete)'}")
PY
