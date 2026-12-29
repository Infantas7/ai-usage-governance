#!/usr/bin/env bash
set -euo pipefail

ENDPOINT="${AWS_ENDPOINT_URL:-http://localhost:4566}"
TABLE="${DYNAMODB_TABLE:-ai_usage_events}"
REGION="${AWS_REGION:-us-east-1}"
CONTAINER="${LOCALSTACK_CONTAINER:-ai-usage-governance-localstack-1}"

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="$REGION"

run_aws_ddb() {
  if command -v aws >/dev/null 2>&1; then
    aws dynamodb "$@" --endpoint-url "$ENDPOINT" --region "$REGION" >/dev/null
  else
    docker exec \
      -e AWS_ACCESS_KEY_ID="$AWS_ACCESS_KEY_ID" \
      -e AWS_SECRET_ACCESS_KEY="$AWS_SECRET_ACCESS_KEY" \
      -e AWS_DEFAULT_REGION="$REGION" \
      "$CONTAINER" awslocal dynamodb "$@" >/dev/null
  fi
}

put_event() {
  local dev_id="$1"
  local ts="$2"
  local tool="$3"
  local quantity="$4"
  local cost_usd="$5"
  local sk="TS#${ts}#${tool}"

  run_aws_ddb put-item \
    --table-name "$TABLE" \
    --item "{\"developer_id\":{\"S\":\"${dev_id}\"},\"event_sk\":{\"S\":\"${sk}\"},\"timestamp\":{\"S\":\"${ts}\"},\"tool\":{\"S\":\"${tool}\"},\"quantity\":{\"N\":\"${quantity}\"},\"cost_usd\":{\"N\":\"${cost_usd}\"}}"
}

put_event "dev-123" "2026-12-05T10:15:00Z" "copilot" 1650 "0.0045"
put_event "dev-123" "2026-12-12T14:30:00Z" "cursor" 4500 "0.0267"
put_event "dev-123" "2026-12-20T09:00:00Z" "devin" 2900 "0.0172"


put_event "dev-123" "2026-12-05T10:15:00Z" "copilot" 1650 "0.0045"
put_event "dev-123" "2026-12-12T14:30:00Z" "cursor"  4500 "0.0267"
put_event "dev-123" "2026-12-20T09:00:00Z" "devin"   2900 "0.0172"

put_event "dev-123" "2026-11-08T11:00:00Z" "copilot" 1200 "0.0100"
put_event "dev-123" "2026-11-19T16:20:00Z" "cursor"  3100 "0.0200"
put_event "dev-123" "2026-11-27T18:10:00Z" "devin"   2100 "0.0200"

put_event "dev-456" "2026-12-03T09:15:00Z" "copilot" 2400 "0.0200"
put_event "dev-456" "2026-12-14T13:45:00Z" "cursor"  5200 "0.0400"
put_event "dev-456" "2026-12-22T17:05:00Z" "devin"   3800 "0.0300"
put_event "dev-456" "2026-11-05T08:40:00Z" "copilot" 1800 "0.0100"
put_event "dev-456" "2026-11-16T15:30:00Z" "cursor"  2700 "0.0200"
put_event "dev-456" "2026-11-29T19:00:00Z" "devin"   4100 "0.0300"

put_event "dev-789" "2026-12-07T10:00:00Z" "copilot"  950 "0.0100"
put_event "dev-789" "2026-12-15T12:25:00Z" "cursor"  3400 "0.0200"
put_event "dev-789" "2026-12-21T14:50:00Z" "devin"   2600 "0.0200"
put_event "dev-789" "2026-11-04T09:20:00Z" "copilot" 1500 "0.0100"
put_event "dev-789" "2026-11-18T11:45:00Z" "cursor"  2950 "0.0200"
put_event "dev-789" "2026-11-25T16:15:00Z" "devin"   3300 "0.0200"

echo "Seed concluído em ${TABLE}."