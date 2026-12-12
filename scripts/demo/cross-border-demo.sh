#!/usr/bin/env bash
# EAG-03 demo: one ETB -> KES payment through every leg that exists today, on
# SANDBOX adapters (simulated schemes, TEST mode, no real money).
#
#   docker compose -f docker-compose.yml -f docker-compose.demo.yml up -d --build
#   scripts/demo/cross-border-demo.sh
#
# A payer in Ethiopia pays ETB; a merchant in Kenya is credited and paid out in KES.
# Legs: COLLECTION (sandbox_et) -> FX (locked quote) -> LEDGER (two currencies)
#       -> PAYOUT (sandbox_ke). SETTLEMENT between countries (netting/PAPSS) is
#       step 3.7 and not built yet: the payout is funded from the merchant's KES balance.
#
# Every value below can be overridden from the environment.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
. "$ROOT/scripts/lib/settlement-internal.sh"
GATEWAY="${GATEWAY_URL:-http://localhost:8080/api/v1}"
ADMIN_EMAIL="${DEMO_ADMIN_EMAIL:-superadmin@gateway.com}"
ADMIN_PASSWORD="${DEMO_ADMIN_PASSWORD:-password123}"
FX_RATE="${DEMO_FX_RATE:-0.8600}"                 # KES per 1 ETB, sample mid-market rate
FX_RATE_SOURCE="${DEMO_FX_RATE_SOURCE:-demo-sample}"
FX_SPREAD_BPS="${DEMO_FX_SPREAD_BPS:-180}"
AMOUNT="${DEMO_AMOUNT:-3000000}"                   # 30,000.00 ETB (about USD 200)
PAYER_PHONE="${DEMO_PAYER_PHONE:-251911223341}"    # sandbox: last digit 0 declines, 9 never completes
PAYOUT_PHONE="${DEMO_PAYOUT_PHONE:-254711223341}"
COLLECT_PROVIDER="${DEMO_COLLECT_PROVIDER:-sandbox_et}"
PAYOUT_PROVIDER="${DEMO_PAYOUT_PROVIDER:-sandbox_ke}"
BASELINE="${DEMO_BASELINE:-$ROOT/scripts/demo/baseline.sample.json}"
WAIT_SECONDS="${DEMO_WAIT_SECONDS:-600}"

B=$'\e[1m'; DIM=$'\e[2m'; G=$'\e[32m'; Y=$'\e[33m'; R=$'\e[31m'; C=$'\e[36m'; N=$'\e[0m'
step() { printf '\n%s== %s ==%s\n' "$B$C" "$1" "$N"; }
info() { printf '   %s\n' "$1"; }
ok()   { printf '   %s✔ %s%s\n' "$G" "$1" "$N"; }
die()  { printf '\n%s✘ %s%s\n' "$R" "$1" "$N" >&2; exit 1; }
money() { awk -v a="$1" -v c="$2" 'BEGIN { printf "%\047.2f %s", a/100, c }'; }
now_s() { date +%s; }

# api METHOD URL [JSON] [extra curl args...] -> body on stdout; fails loudly on HTTP >= 400
api() {
  local method=$1 url=$2 data=${3:-}; shift 3 || shift $#
  local out code body=()
  [ -n "$data" ] && body=(--data "$data")
  out=$(mktemp)
  code=$(curl -sS -o "$out" -w '%{http_code}' -X "$method" "$url" -H 'Content-Type: application/json' \
    "${body[@]}" "$@") || { rm -f "$out"; die "$method $url: connection failed (is the stack up?)"; }
  if [ "$code" -ge 400 ]; then
    printf '%s%s %s -> HTTP %s%s\n%s\n' "$R" "$method" "$url" "$code" "$N" "$(cat "$out")" >&2
    rm -f "$out"; exit 1
  fi
  cat "$out"; rm -f "$out"
}
sql() { docker compose -f "$ROOT/docker-compose.yml" exec -T postgres psql -U postgres -d payment_gateway -At -F '|' -c "$1" 2> >(grep -v 'is obsolete' >&2); }

for bin in curl jq docker awk; do command -v "$bin" >/dev/null || die "$bin is required"; done
[ -f "$BASELINE" ] || die "baseline file not found: $BASELINE"

printf '%s\n' "$B$Y┌────────────────────────────────────────────────────────────────────┐"
printf '%s\n' "│  SANDBOX DEMO: simulated providers, TEST mode, no real money moves  │"
printf '%s\n' "└────────────────────────────────────────────────────────────────────┘$N"
info "Corridor: Ethiopia (ETB) -> Kenya (KES). Collect via $COLLECT_PROVIDER, pay out via $PAYOUT_PROVIDER (both SANDBOX)."

# ── 1. Operator setup ─────────────────────────────────────────────────────────
step "1. Operator: FX rate and corridor"
TOKEN=$(curl -s -X POST "$GATEWAY/auth/login" -H 'Content-Type: application/json' \
  -d "$(jq -nc --arg e "$ADMIN_EMAIL" --arg p "$ADMIN_PASSWORD" '{email:$e,password:$p}')" | jq -r '.accessToken // empty')
if [ -z "$TOKEN" ]; then
  info "No admin yet: bootstrapping $ADMIN_EMAIL (first-run only)"
  api POST "$GATEWAY/auth/register-admin" "$(jq -nc --arg e "$ADMIN_EMAIL" --arg p "$ADMIN_PASSWORD" '{email:$e,password:$p}')" >/dev/null
  TOKEN=$(api POST "$GATEWAY/auth/login" "$(jq -nc --arg e "$ADMIN_EMAIL" --arg p "$ADMIN_PASSWORD" '{email:$e,password:$p}')" | jq -r '.accessToken')
fi
AUTH=(-H "Authorization: Bearer $TOKEN")

# fx-service wants two sources that agree; the demo plays both.
for s in "$FX_RATE_SOURCE" "$FX_RATE_SOURCE-2"; do
  api PUT "$GATEWAY/admin/fx/rates/ETB/KES" "$(jq -nc --arg r "$FX_RATE" --arg s "$s" '{rate:$r,source:$s}')" "${AUTH[@]}" >/dev/null
done
ok "Rate ETB->KES = $FX_RATE (sources: $FX_RATE_SOURCE and $FX_RATE_SOURCE-2)"

CORRIDOR=$(api PUT "$GATEWAY/admin/corridors" "$(jq -nc --arg c "$COLLECT_PROVIDER" --arg p "$PAYOUT_PROVIDER" \
  '{src_country:"ET",dst_country:"KE",src_currency:"ETB",dst_currency:"KES",collect_provider:$c,payout_provider:$p,enabled:true}')" "${AUTH[@]}")
CORRIDOR_ID=$(jq -r .id <<<"$CORRIDOR")
api PUT "$GATEWAY/admin/corridors/$CORRIDOR_ID/fx-spread" "$(jq -nc --argjson b "$FX_SPREAD_BPS" '{spreadBps:$b}')" "${AUTH[@]}" >/dev/null
ok "Corridor ET->KE enabled with a spread of $FX_SPREAD_BPS bps ($CORRIDOR_ID)"

# ── 2. Merchant onboarding ────────────────────────────────────────────────────
step "2. Merchant in Kenya: account, API key, payout destination"
RUN=$(date +%Y%m%d%H%M%S)
MERCHANT_ID=$(api POST "$GATEWAY/merchants" "$(jq -nc --arg r "$RUN" \
  '{legalName:("Nairobi Travel Ltd (demo " + $r + ")"),displayName:"Nairobi Travel",country:"KEN",defaultCurrency:"KES",ownerEmail:("owner+" + $r + "@demo.example")}')" "${AUTH[@]}" | jq -r .id)
[ -n "$MERCHANT_ID" ] && [ "$MERCHANT_ID" != null ] || die "merchant not created"
ok "Merchant $MERCHANT_ID"

API_KEY=$(api POST "$GATEWAY/merchants/$MERCHANT_ID/apikeys" '{"environment":"TEST","name":"EAG-03 demo"}' "${AUTH[@]}" | jq -r .rawKey)
[ -n "$API_KEY" ] && [ "$API_KEY" != null ] || die "API key not created"
ok "TEST API key ${API_KEY:0:12}…"
KEY=(-H "X-API-Key: $API_KEY")

api PUT "$GATEWAY/merchants/$MERCHANT_ID/payout-destinations/KES" "$(jq -nc --arg p "$PAYOUT_PROVIDER" --arg a "$PAYOUT_PHONE" \
  '{country:"KE",method:"MOBILE_MONEY",providerCode:$p,accountRef:$a,accountName:"Nairobi Travel Ltd"}')" "${AUTH[@]}" >/dev/null
ok "KES payouts go to $PAYOUT_PROVIDER mobile money ****${PAYOUT_PHONE: -4}"

api PUT "$GATEWAY/admin/corridors/$CORRIDOR_ID/merchants/$MERCHANT_ID" '{"enabled":true}' "${AUTH[@]}" >/dev/null
ok "Merchant enabled on ET->KE"

# ── 3. Quote and pay ──────────────────────────────────────────────────────────
step "3. Payer in Ethiopia pays $(money "$AMOUNT" ETB)"
QUOTE=$(api POST "$GATEWAY/quotes" "$(jq -nc --argjson a "$AMOUNT" '{amount:$a,currency:"ETB",payerCountry:"ET",settlementCurrency:"KES"}')" "${KEY[@]}")
QUOTE_ID=$(jq -r .quoteId <<<"$QUOTE")
ok "Quote: rate $(jq -r .fxRate <<<"$QUOTE"), fee $(money "$(jq -r .fee <<<"$QUOTE")" ETB) -> merchant gets $(money "$(jq -r .merchantAmount <<<"$QUOTE")" KES), held until $(jq -r .expiresAt <<<"$QUOTE")"

T0=$(now_s)
PAYMENT=$(api POST "$GATEWAY/payments" "$(jq -nc --argjson a "$AMOUNT" --arg ph "$PAYER_PHONE" --arg q "$QUOTE_ID" --arg r "demo-$RUN" \
  '{merchantReference:$r,amount:$a,currency:"ETB",payerCountry:"ET",payerPhone:$ph,settlementCurrency:"KES",quoteId:$q}')" \
  "${KEY[@]}" -H "Idempotency-Key: demo-$RUN")
PAYMENT_ID=$(jq -r .id <<<"$PAYMENT")
ok "Payment $PAYMENT_ID: $(jq -r .status <<<"$PAYMENT"); converts to $(money "$(jq -r .settlementAmount <<<"$PAYMENT")" KES) at $(jq -r .fxRate <<<"$PAYMENT") (before the platform fee)"
info "${DIM}The payer approves on their phone; the gateway confirms with the scheme (SANDBOX)…$N"

wait_for() { # wait_for LABEL COMMAND EXPECTED... ; prints the final value
  local label=$1 cmd=$2; shift 2
  local start; start=$(now_s)
  while :; do
    local v; v=$(eval "$cmd" 2>/dev/null || true)
    for want in "$@"; do [ "$v" = "$want" ] && { printf '\r%60s\r' '' >&2; echo "$v"; return; }; done
    [ $(( $(now_s) - start )) -ge "$WAIT_SECONDS" ] && { printf '\n' >&2; die "$label still '$v' after ${WAIT_SECONDS}s"; }
    printf '\r   %s… %s (%ss)' "$label" "${v:-?}" "$(( $(now_s) - start ))" >&2
    sleep 5
  done
}
STATUS=$(wait_for "payment" "curl -s '$GATEWAY/checkout/payments/$PAYMENT_ID' | jq -r .status" SUCCEEDED FAILED)
[ "$STATUS" = SUCCEEDED ] || die "payment $STATUS"
T_AVAILABLE=$(now_s)
ok "Collected: SUCCEEDED after $(( T_AVAILABLE - T0 ))s"

# ── 4. What happened, leg by leg ──────────────────────────────────────────────
step "4. Legs recorded for the payment (operator view)"
printf '   %-11s %-10s %-11s %18s %16s %9s  %s\n' LEG STATUS PROVIDER AMOUNT COST SECONDS REFERENCE
while IFS='|' read -r leg st prov amt cur cost ccur secs ref; do
  printf '   %-11s %-10s %-11s %18s %16s %9s  %s\n' "$leg" "$st" "${prov:--}" "$(money "$amt" "$cur")" \
    "$( [ -n "$ccur" ] && money "$cost" "$ccur" || echo -)" "${secs:--}" "${ref:0:28}"
done < <(sql "SELECT leg, status, provider_code, amount, currency, cost_amount, cost_currency,
                     round(extract(epoch FROM completed_at - started_at))::int, external_ref
              FROM payment_legs WHERE payment_id = '$PAYMENT_ID' ORDER BY started_at, leg")

step "5. Ledger: one entry per currency, each balanced, joined through FX_POSITION"
sql "SELECT e.reference_type, e.currency, l.direction, a.account_group, l.amount
       FROM journal_entries e JOIN journal_lines l ON l.journal_entry_id = e.id JOIN accounts a ON a.id = l.account_id
      WHERE e.reference_id = '$PAYMENT_ID' ORDER BY e.reference_type, l.direction DESC, a.account_group" |
while IFS='|' read -r ref cur dir grp amt; do
  printf '   %-12s %-3s %-6s %-22s %18s\n' "$ref" "$cur" "$dir" "$grp" "$(money "$amt" "$cur")"
done
sql "SELECT e.reference_type || ' ' || e.currency || ': debits ' || sum(CASE WHEN l.direction='DEBIT' THEN l.amount ELSE 0 END)
            || ' = credits ' || sum(CASE WHEN l.direction='CREDIT' THEN l.amount ELSE 0 END)
       FROM journal_entries e JOIN journal_lines l ON l.journal_entry_id = e.id
      WHERE e.reference_id = '$PAYMENT_ID' GROUP BY e.reference_type, e.currency" | sed 's/^/   ✔ /'

BALANCE=$(api GET "$GATEWAY/wallet/balance?currency=KES" "" "${KEY[@]}" | jq -r '[.available[]? | select(.currency=="KES") | .amount] | add // 0')
ok "Merchant's available KES balance: $(money "$BALANCE" KES)"

step "6. Webhook the merchant receives"
sql "SELECT payload FROM payment_outbox_events WHERE payload->>'paymentId' = '$PAYMENT_ID'
      ORDER BY created_at DESC LIMIT 1" | jq '{paymentId, status, amount, currency, environment, settlementCurrency, settlementAmount, fxRate}' | sed 's/^/   /'

# ── 5. Payout ─────────────────────────────────────────────────────────────────
step "7. Payout of this payment to the merchant's mobile money (SANDBOX)"
# settlement-service pays every settled payment out by itself; nothing is triggered here.
PSTATUS=$(wait_for "payout" "sql \"SELECT settlement_status FROM payments WHERE id = '$PAYMENT_ID'\"" PAID_OUT FAILED)
T_PAID=$(now_s)
[ "$PSTATUS" = PAID_OUT ] || die "payout $PSTATUS"
PAYOUT=$(api GET "$GATEWAY/payouts?limit=20" "" "${KEY[@]}" | jq -c --arg p "$PAYMENT_ID" '.data[] | select(.paymentId == $p)')
PAID_AMOUNT=$(jq -r .amount <<<"$PAYOUT")
jq -r '"   ✔ Paid out: \(.status), \(.destination.provider) \(.destination.account), reference \(.providerReference // "-")"' <<<"$PAYOUT"

# ── 6. KPIs vs baseline ───────────────────────────────────────────────────────
step "8. Time and cost vs the current route"
SETTLED=$PAID_AMOUNT  # what the merchant was actually credited and paid out (KES)
# All-in cost: share of the payer's money (at the mid-market rate) that did not reach the merchant.
COST_PCT=$(awk -v a="$AMOUNT" -v r="$FX_RATE" -v s="$SETTLED" 'BEGIN { printf "%.2f", (1 - s / (a * r)) * 100 }')
AVAIL_MIN=$(awk -v s="$(( T_AVAILABLE - T0 ))" 'BEGIN { printf "%.1f", s/60 }')
PAID_MIN=$(awk -v s="$(( T_PAID - T0 ))" 'BEGIN { printf "%.1f", s/60 }')
BASE_MIN=$(jq -r .settlementTimeMinutes "$BASELINE"); BASE_PCT=$(jq -r .totalCostPct "$BASELINE")
printf '   %-34s %16s %16s\n' "" "This payment" "Baseline"
printf '   %-34s %16s %16s\n' "Payer paid -> merchant credited" "$AVAIL_MIN min" "-"
printf '   %-34s %16s %16s\n' "Payer paid -> merchant paid out" "$PAID_MIN min" "$BASE_MIN min"
printf '   %-34s %15s%% %15s%%\n' "All-in cost (fee + FX spread)" "$COST_PCT" "$BASE_PCT"
printf '   %s%s%s\n' "$Y" "Baseline: $(jq -r '.label' "$BASELINE")" "$N"
printf '   %s%s%s\n' "$Y" "Times are SANDBOX times: they reflect the gateway's status polling (every minute, after 2 min), not a real scheme." "$N"
printf '   %s%s%s\n' "$DIM" "Settlement between the countries is simulated in TEST (no netting or PAPSS yet, 3.7). Not shown yet: provider and payout costs in the cost figure (3.8); dashboard KPIs (3.11)." "$N"
printf '\n%s✔ Demo complete: payment %s%s\n' "$B$G" "$PAYMENT_ID" "$N"
