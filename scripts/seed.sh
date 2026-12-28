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

echo "Seed concluído em ${TABLE}."
