# Sets up Go for building: source tools/env.sh. Uses an installed Go, or the one in $IGOR_GO.
[ -n "${IGOR_GO:-}" ] && export PATH="$IGOR_GO/bin:$PATH"
command -v go >/dev/null || { echo "Go 1.27 or newer is needed: https://go.dev/dl/"; return 1 2>/dev/null || exit 1; }
export CGO_ENABLED=0 GOARM=7
