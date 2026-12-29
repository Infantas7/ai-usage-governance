#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

COMPOSE_FILE="$ROOT_DIR/docker-compose.yml"
SEED_SCRIPT="$ROOT_DIR/scripts/seed.sh"

API_DIR="${API_DIR:-$ROOT_DIR/api}"
API_HEALTH_URL="${API_HEALTH_URL:-http://localhost:8080/health}"
START_API_LOCAL="${START_API_LOCAL:-auto}" # auto | true | false

FRONTEND_DIR="${FRONTEND_DIR:-$ROOT_DIR/frontend}"
FRONTEND_URL="${FRONTEND_URL:-http://localhost:4200}"
START_FRONTEND_LOCAL="${START_FRONTEND_LOCAL:-auto}" # auto | true | false

LOCALSTACK_SERVICE="${LOCALSTACK_SERVICE:-localstack}"
TABLE_NAME="${DYNAMODB_TABLE:-ai_usage_events}"
SEED_ONLY_IF_EMPTY="${SEED_ONLY_IF_EMPTY:-false}"

API_PID=""
FRONTEND_PID=""

cleanup() {
  for pid in "$API_PID" "$FRONTEND_PID"; do
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    fi
  done
}
trap cleanup EXIT INT TERM

compose() {
  docker compose -f "$COMPOSE_FILE" --project-directory "$ROOT_DIR" "$@"
}

has_compose_service() {
  compose config --services 2>/dev/null | grep -qx "$1"
}

wait_for_url() {
  local url="$1"
  local label="$2"
  local retries="${3:-40}"
  local delay="${4:-1}"

  for i in $(seq 1 "$retries"); do
    if curl -sf "$url" >/dev/null 2>&1; then
      return 0
    fi
    if [[ "$i" -eq "$retries" ]]; then
      echo "Falha: $label não respondeu em $url."
      return 1
    fi
    sleep "$delay"
  done
}

echo "==> 1/5 Subindo Docker Compose..."
compose up -d --build

echo "==> 2/5 Aguardando tabela $TABLE_NAME no LocalStack..."
for i in $(seq 1 40); do
  if compose exec -T \
    -e AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}" \
    -e AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}" \
    -e AWS_DEFAULT_REGION="${AWS_REGION:-us-east-1}" \
    "$LOCALSTACK_SERVICE" awslocal dynamodb describe-table --table-name "$TABLE_NAME" >/dev/null 2>&1; then
    break
  fi
  if [[ "$i" -eq 40 ]]; then
    echo "Falha: tabela $TABLE_NAME não ficou pronta a tempo."
    compose logs "$LOCALSTACK_SERVICE" | tail -n 40 || true
    exit 1
  fi
  sleep 2
done

echo "==> 3/5 Verificando API Go (porta 8080)..."
run_api_local=false
if [[ "$START_API_LOCAL" == "true" ]]; then
  run_api_local=true
elif [[ "$START_API_LOCAL" == "auto" ]] && ! has_compose_service "api"; then
  run_api_local=true
fi

if [[ "$run_api_local" == "true" ]]; then
  (
    cd "$API_DIR"
    AWS_ENDPOINT_URL="${AWS_ENDPOINT_URL:-http://localhost:4566}" \
    DYNAMODB_ENDPOINT="${DYNAMODB_ENDPOINT:-http://localhost:4566}" \
    AWS_REGION="${AWS_REGION:-us-east-1}" \
    DYNAMODB_TABLE="$TABLE_NAME" \
    go run .
  ) &
  API_PID=$!
fi

wait_for_url "$API_HEALTH_URL" "API Go" 45 1

echo "==> 4/5 Verificando frontend (http://localhost:4200)..."
run_frontend_local=false
if [[ "$START_FRONTEND_LOCAL" == "true" ]]; then
  run_frontend_local=true
elif [[ "$START_FRONTEND_LOCAL" == "auto" ]] && ! has_compose_service "frontend"; then
  run_frontend_local=true
fi

if [[ "$run_frontend_local" == "true" ]]; then
  (
    cd "$FRONTEND_DIR"
    npx ng serve --port 4200
  ) &
  FRONTEND_PID=$!
fi

wait_for_url "$FRONTEND_URL" "Frontend" 60 2

echo "==> 5/5 Populando DynamoDB via scripts/seed.sh..."
if [[ ! -x "$SEED_SCRIPT" ]]; then
  chmod +x "$SEED_SCRIPT"
fi

if [[ "$SEED_ONLY_IF_EMPTY" == "true" ]]; then
  COUNT="$(compose exec -T \
    -e AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}" \
    -e AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}" \
    -e AWS_DEFAULT_REGION="${AWS_REGION:-us-east-1}" \
    "$LOCALSTACK_SERVICE" awslocal dynamodb scan \
    --table-name "$TABLE_NAME" --select COUNT --query 'Count' --output text 2>/dev/null || echo 0)"
  if [[ "$COUNT" -eq 0 ]]; then
    "$SEED_SCRIPT"
  else
    echo "Tabela já possui $COUNT itens; seed ignorado."
  fi
else
  "$SEED_SCRIPT"
fi

echo "Ambiente pronto: Frontend em $FRONTEND_URL | API em $API_HEALTH_URL | Tabela $TABLE_NAME."

if [[ -n "$API_PID" || -n "$FRONTEND_PID" ]]; then
  echo "Processos locais ativos — Ctrl+C para encerrar."
  wait
fi
