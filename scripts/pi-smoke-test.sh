#!/usr/bin/env bash
# Portus API smoke test — run this ON THE PI, against the live daemon.
#
# It exercises every read endpoint plus the safe, idempotent writes, asserting
# each returns the HTTP status we expect. It talks to the real system (real
# NetworkManager, real tailscale, real drives), so this is the test that
# actually matters — the kind we can't meaningfully run on a Mac.
#
# Usage (on the Pi):
#     ./pi-smoke-test.sh                       # localhost:8080, prompts for the admin password
#     ADMIN_PASSWORD=secret ./pi-smoke-test.sh # non-interactive
#     HOST=http://localhost:8080 ./pi-smoke-test.sh
#
# Copy it over first, e.g.:  scp scripts/pi-smoke-test.sh admin@router.local:
#
# It performs NO destructive actions: no shutdown/reboot, no forget-connection,
# no AP stop, no tailscale up/down, no real backup run. Those are called out at
# the end as manual checks.

set -u

HOST="${HOST:-http://localhost:8080}"
COOKIES="$(mktemp)"
trap 'rm -f "$COOKIES"' EXIT

pass=0
fail=0

# check METHOD PATH EXPECTED_STATUS [json-body]
check() {
  local method="$1" path="$2" want="$3" body="${4:-}"
  local args=(-s -o /dev/null -w '%{http_code}' -b "$COOKIES" -c "$COOKIES" -X "$method")
  if [ -n "$body" ]; then
    args+=(-H 'Content-Type: application/json' -d "$body")
  fi
  local got
  got="$(curl "${args[@]}" "$HOST$path")"
  if [ "$got" = "$want" ]; then
    printf '  \033[32mok\033[0m   %-6s %-40s %s\n' "$method" "$path" "$got"
    pass=$((pass + 1))
  else
    printf '  \033[31mFAIL\033[0m %-6s %-40s got %s, want %s\n' "$method" "$path" "$got" "$want"
    fail=$((fail + 1))
  fi
}

echo "Portus smoke test → $HOST"
echo

# --- always-available ---------------------------------------------------------
echo "public:"
check GET /api/health 200
check GET /api/setup/status 200
check GET /api/wifi/interfaces 200

# --- log in -------------------------------------------------------------------
if [ -z "${ADMIN_PASSWORD:-}" ]; then
  read -rsp "admin password: " ADMIN_PASSWORD
  echo
fi
echo
echo "auth:"
login_code="$(curl -s -o /dev/null -w '%{http_code}' -c "$COOKIES" \
  -H 'Content-Type: application/json' \
  -d "{\"password\":\"$ADMIN_PASSWORD\"}" "$HOST/api/auth/login")"
if [ "$login_code" != "200" ]; then
  echo "  login failed (HTTP $login_code) — is setup complete and the password correct?"
  exit 1
fi
echo "  logged in, session stored"
check GET /api/auth/session 200

# --- status / network ---------------------------------------------------------
echo
echo "status:"
check GET /api/status 200
check GET /api/network/status 200
check GET /api/devices 200
check GET /api/hotspot/status 200

# --- wifi ---------------------------------------------------------------------
echo
echo "wifi:"
check GET /api/wifi/status 200
check GET /api/wifi/scan 200
check GET /api/wifi/connections 200
check GET /api/wifi/ap/config 200

# --- tailscale ----------------------------------------------------------------
echo
echo "tailscale:"
check GET /api/tailscale/status 200

# --- updates ------------------------------------------------------------------
echo
echo "updates:"
check GET /api/updates 200
check GET /api/updates/app 200
check GET /api/updates/app/status 200
check GET /api/updates/system/status 200

# --- sync / storage -----------------------------------------------------------
echo
echo "sync/storage:"
check GET /api/sync/settings 200
check GET /api/sync/key 200
check GET /api/sync/jobs 200
check GET /api/sync/drives 200
check GET "/api/sync/browse?path=/" 200

# --- summary ------------------------------------------------------------------
echo
echo "-----------------------------------------------"
echo "  passed: $pass   failed: $fail"
echo
echo "Not covered here (destructive / stateful — check by hand):"
echo "  POST /api/system/shutdown|reboot        POST /api/wifi/ap/stop"
echo "  POST /api/tailscale/up|down|logout      DELETE /api/wifi/connections/{uuid}"
echo "  POST /api/sync/jobs  (runs a real rsync)"
echo "-----------------------------------------------"

[ "$fail" -eq 0 ]
