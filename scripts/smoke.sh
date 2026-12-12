#!/usr/bin/env bash
# Smoke test for a running deployment (by default the one `./run up` starts).
#
# This is not a replacement for the Go tests. TestEndToEnd already covers the
# API behaviour in-process; this only checks that the real container starts,
# migrates, talks to Postgres and serves the main flows. Needs bash and curl.
#
# Usage: scripts/smoke.sh [base-url]    (default http://localhost:8080)
set -uo pipefail

URL="${1:-http://localhost:8080}"
passed=0
failed=0

# check NAME WANT_STATUS WANT_IN_BODY METHOD PATH [JSON]
# Leaves the response body in $BODY.
check() {
  local name=$1 want=$2 needle=$3 method=$4 path=$5 json=${6-}
  local args=(--silent --show-error --max-time 10 -w $'\n%{http_code}' -X "$method")
  [ -n "$json" ] && args+=(-H 'Content-Type: application/json' -d "$json")

  local out status
  out=$(curl "${args[@]}" "$URL$path" 2>&1)
  status=${out##*$'\n'}
  BODY=${out%$'\n'*}

  if [ "$status" = "$want" ] && [[ $BODY == *"$needle"* ]]; then
    passed=$((passed + 1))
    printf 'ok    %s\n' "$name"
  else
    failed=$((failed + 1))
    printf 'FAIL  %s: got %s, want %s with %s\n      %s\n' "$name" "$status" "$want" "$needle" "$BODY"
  fi
}

account_id() { sed -nE 's/.*"account_id":([0-9]+).*/\1/p' <<<"$BODY"; }

check "healthz" 200 '"status":"ok"' GET /healthz

# Fresh documents every run, so this works against a database with old data.
doc1="9$(date +%s)1"
doc2="9$(date +%s)2"

check "create first account" 201 "\"document_number\":\"$doc1\"" POST /accounts "{\"document_number\":\"$doc1\"}"
first=$(account_id)
check "create second account" 201 "\"document_number\":\"$doc2\"" POST /accounts "{\"document_number\":\"$doc2\"}"
second=$(account_id)

if [ -z "$first" ] || [ -z "$second" ]; then
  echo "could not create accounts, stopping" >&2
  exit 1
fi

check "get first account" 200 "\"account_id\":$first,\"document_number\":\"$doc1\"" GET "/accounts/$first"
check "duplicate document is rejected" 409 "already exists" POST /accounts "{\"document_number\":\"$doc1\"}"
check "unknown account is 404" 404 "account not found" GET /accounts/999999999

# Debit on one account, credit on the other: checks both the sign and that
# the transaction lands on the account it was sent for.
check "purchase is stored negative" 201 "\"account_id\":$first,\"operation_type_id\":1,\"amount\":-50.00" \
  POST /transactions "{\"account_id\":$first,\"operation_type_id\":1,\"amount\":50}"
check "credit voucher is stored positive" 201 "\"account_id\":$second,\"operation_type_id\":4,\"amount\":123.45" \
  POST /transactions "{\"account_id\":$second,\"operation_type_id\":4,\"amount\":123.45}"

check "transaction for unknown account is 422" 422 "does not match an existing account" \
  POST /transactions '{"account_id":999999999,"operation_type_id":4,"amount":10}'
check "malformed body is 400" 400 "malformed JSON" POST /accounts '{"document_number":'

echo
echo "$passed passed, $failed failed"
[ "$failed" -eq 0 ]
