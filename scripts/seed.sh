#!/usr/bin/env bash
set -euo pipefail

ENDPOINT="${AWS_ENDPOINT_URL:-http://localhost:4566}"
TABLE="${DYNAMODB_TABLE:-ai_usage_events}"
REGION="${AWS_REGION:-us-east-1}"
CONTAINER="${LOCALSTACK_CONTAINER:-ai-usage-governance-localstack-1}"
API_URL="${API_URL:-http://localhost:8080}"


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

gen_uuid() {
  if command -v uuidgen >/dev/null 2>&1; then
    uuidgen | tr '[:upper:]' '[:lower:]'
  elif [ -r /proc/sys/kernel/random/uuid ]; then
    cat /proc/sys/kernel/random/uuid
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c 'import uuid; print(uuid.uuid4())'
  elif command -v python >/dev/null 2>&1; then
    python -c 'import uuid; print(uuid.uuid4())'
  else
    printf '%08x-%04x-4%03x-%04x-%012x\n' "$RANDOM" "$RANDOM" "$((RANDOM & 0x0fff))" "$((8192 | (RANDOM & 0x3fff)))" "$RANDOM$RANDOM"
  fi
}

put_event() {
  local dev_id="$1"
  local ts="$2"
  local tool="$3"
  local quantity="$4"
  local cost_usd="$5"
  local event_id
  event_id="$(gen_uuid)"
  local sk="TS#${ts}#EVT#${event_id}"

  run_aws_ddb put-item \
    --table-name "$TABLE" \
    --item "{\"developer_id\":{\"S\":\"${dev_id}\"},\"event_sk\":{\"S\":\"${sk}\"},\"event_id\":{\"S\":\"${event_id}\"},\"timestamp\":{\"S\":\"${ts}\"},\"tool\":{\"S\":\"${tool}\"},\"quantity\":{\"N\":\"${quantity}\"},\"cost_usd\":{\"N\":\"${cost_usd}\"}}"
}

seed_developer() {
  local dev_id="$1"
  shift

  local expected_count=6
  if [ "$#" -ne "$expected_count" ]; then
    echo "Erro: ${dev_id} deve ter exatamente ${expected_count} eventos, recebeu $#." >&2
    exit 1
  fi

  local row
  for row in "$@"; do
    IFS='|' read -r ts tool quantity cost_usd <<< "$row"
    put_event "$dev_id" "$ts" "$tool" "$quantity" "$cost_usd"
  done
}


seed_developer() {
  local dev_id="$1"
  shift

  local expected_count=8
  if [ "$#" -ne "$expected_count" ]; then
    echo "Erro: ${dev_id} deve ter exatamente ${expected_count} eventos, recebeu $#." >&2
    exit 1
  fi

  local row
  for row in "$@"; do
    IFS='|' read -r ts tool quantity cost_usd <<< "$row"
    put_event "$dev_id" "$ts" "$tool" "$quantity" "$cost_usd"
  done
}

# 8 eventos por dev (4 em 2026-12 com soma em copilot/bedrock, e 4 em 2026-11)
seed_developer "dev-123" \
  "2026-12-05T10:15:00Z|copilot|1650|1.005" \
  "2026-12-09T11:00:00Z|copilot|1000|1.010" \
  "2026-12-12T14:30:00Z|bedrock|4500|1.027" \
  "2026-12-20T09:00:00Z|devin|2900|1.017" \
  "2026-11-08T11:00:00Z|copilot|1200|1.010" \
  "2026-11-15T10:30:00Z|bedrock|1500|1.015" \
  "2026-11-19T16:20:00Z|bedrock|3100|1.020" \
  "2026-11-27T18:10:00Z|devin|2100|1.020"

seed_developer "dev-456" \
  "2026-12-03T09:15:00Z|copilot|2400|1.020" \
  "2026-12-10T12:00:00Z|copilot|1100|1.012" \
  "2026-12-14T13:45:00Z|bedrock|5200|1.040" \
  "2026-12-22T17:05:00Z|devin|3800|1.030" \
  "2026-11-05T08:40:00Z|copilot|1800|1.010" \
  "2026-11-12T14:00:00Z|bedrock|1900|1.018" \
  "2026-11-16T15:30:00Z|bedrock|2700|1.020" \
  "2026-11-29T19:00:00Z|devin|4100|1.030"

seed_developer "dev-789" \
  "2026-12-07T10:00:00Z|copilot|950|1.010" \
  "2026-12-11T15:10:00Z|copilot|1300|1.014" \
  "2026-12-15T12:25:00Z|bedrock|3400|1.020" \
  "2026-12-21T14:50:00Z|devin|2600|1.020" \
  "2026-11-04T09:20:00Z|copilot|1500|1.010" \
  "2026-11-11T09:45:00Z|bedrock|1400|1.011" \
  "2026-11-18T11:45:00Z|bedrock|2950|1.020" \
  "2026-11-25T16:15:00Z|devin|3300|1.020"


echo "Seed concluído em ${TABLE} (6 eventos por usuário, com event_id)."

echo "==> Demonstrando eventos inválidos (esperado: HTTP 400 com errors)"
for label_and_payload in \
  "uuid_e_tool_invalidos|{\"event_id\":\"invalido\",\"developer_id\":\"dev-123\",\"tool\":\"cursor\",\"quantity\":0,\"cost_usd\":-1,\"timestamp\":\"2030-01-01T00:00:00Z\"}" \
  "campos_vazios_e_futuro|{\"event_id\":\"not-a-uuid\",\"developer_id\":\"\",\"tool\":\"bedrock\",\"quantity\":-5,\"cost_usd\":-0.1,\"timestamp\":\"2035-01-01T00:00:00Z\"}" \
  "tool_desconhecida|{\"event_id\":\"11111111-1111-4111-8111-111111111111\",\"developer_id\":\"dev-123\",\"tool\":\"openai\",\"quantity\":100,\"cost_usd\":0.5,\"timestamp\":\"2026-12-01T00:00:00Z\"}"
do
  label="${label_and_payload%%|*}"
  payload="${label_and_payload#*|}"

  body_file=$(mktemp)
  status=$(curl -sS -o "$body_file" -w "%{http_code}" -X POST "${API_URL}/events" \
    -H "Content-Type: application/json" \
    -d "$payload")

  echo "[$label] HTTP $status"
  cat "$body_file"
  echo ""
  rm -f "$body_file"
done

