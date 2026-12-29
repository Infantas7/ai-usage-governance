# Governança de Consumo de IA

Aplicação full-stack para registrar, consultar e consolidar eventos de uso de ferramentas de IA por desenvolvedor, com backend em Go, persistência em DynamoDB (via LocalStack) e dashboard em Angular.

## Arquitetura e serviços

- **LocalStack (`localstack/localstack:3.8`):** emula o DynamoDB na porta `4566` (`us-east-1`) e executa `./infra/localstack/init-aws.sh` no startup para criar a tabela `ai_usage_events` automaticamente.
- **API Go (`./api`):** expõe endpoints REST na porta `8080`, aplica CORS para `http://localhost:4200` e possui `healthcheck` em `/health`.
- **Frontend Angular (`./frontend`):** dashboard na porta `4200` com consulta por desenvolvedor e mês (`YYYY-MM`), detalhamento por ferramenta e listagem de eventos.

## Documentação da API (OpenAPI)

A especificação do contrato REST está em `docs/openapi.yaml` (OpenAPI 3.1.0), alinhada aos handlers e serviços da API (`GET /health`, `POST /events`, `GET /developers/{developer_id}/events` e `GET /developers/{developer_id}/summary`).

### Visualizar localmente com Swagger UI

No Git Bash / Windows (com `MSYS_NO_PATHCONV=1` para evitar conversão de caminho no bind mount):

```bash
MSYS_NO_PATHCONV=1 docker run --rm -p 8081:8080 \
  -e SWAGGER_JSON=/docs/openapi.yaml \
  -v "$(pwd)/docs:/docs:ro" \
  swaggerapi/swagger-ui
```

Acesse `http://localhost:8081`. Como alternativa, você pode colar o conteúdo de `docs/openapi.yaml` no Swagger Editor ou validar com `@redocly/cli lint docs/openapi.yaml`.

## Como rodar

### 1. Subir a infraestrutura e a aplicação

```bash
docker compose up -d --build
```

- **LocalStack (`localstack/localstack:3.8`):** sobe na porta `4566` (`us-east-1`) e executa `./infra/localstack/init-aws.sh` no startup para criar a tabela `ai_usage_events` automaticamente (`developer_id` como `HASH` e `event_sk` como `RANGE`).
- **API Go (`./api`):** aguarda o `healthcheck` do LocalStack (`describe-table`) e sobe na porta `8080`, com CORS configurado para `http://localhost:4200` e `healthcheck` em `/health`.
- **Frontend Angular (`./frontend`):** aguarda o `healthcheck` da API e sobe na porta `4200`.

### 2. Popular os dados de exemplo (seed) via `start.sh`

A população inicial não é executada automaticamente no `docker compose up` (nem montada em `/etc/localstack/init/ready.d/`) para evitar duplicação de registros em reinícios, já que o `event_sk` utiliza UUID (`TS#<timestamp>#EVT#<event_id>`). Execute o fluxo de carga pelo `start.sh`:

```bash
./start.sh
```

- O script dispara a massa paritária (`dev-123`, `dev-456` e `dev-789`), incluindo múltiplos eventos da mesma ferramenta no mesmo mês para evidenciar somas no `/summary` e no dashboard.
- Caso precise repopular o ambiente do zero sem misturar UUIDs antigos, limpe/recrie a tabela ou o volume antes de rodar o `start.sh` (`docker compose down -v` e depois `docker compose up -d --build` + `./start.sh`).

### 3. Acessos e validação rápida

- **Dashboard (Angular):** `http://localhost:4200`
- **API (Go):** `http://localhost:8080`
- **LocalStack (DynamoDB):** `http://localhost:4566`
- **Swagger UI (quando iniciado na porta `8081`):** `http://localhost:8081`

```bash
curl -s "http://localhost:8080/developers/dev-123/events?month=2026-12"
```

## Variáveis de ambiente

### LocalStack
- `SERVICES=dynamodb`
- `DEFAULT_REGION=us-east-1` / `AWS_DEFAULT_REGION=us-east-1`
- `AWS_ACCESS_KEY_ID=test` / `AWS_SECRET_ACCESS_KEY=test`

### API Go
- `PORT=8080`
- `CORS_ORIGIN=http://localhost:4200`
- `AWS_REGION=us-east-1`
- `AWS_ACCESS_KEY_ID=test`
- `AWS_SECRET_ACCESS_KEY=test`
- `DYNAMODB_ENDPOINT=http://localstack:4566`
- `DYNAMODB_TABLE=ai_usage_events`

## Exemplos de uso da API

### Listar eventos de um desenvolvedor por mês (ordenados do mais novo para o mais antigo)

```bash
curl -s "http://localhost:8080/developers/dev-123/events?month=2026-12"
```

### Casos de validação esperados

- `200 OK`: consulta válida com `month=YYYY-MM` (ou sem filtro).
- `400 Bad Request`: parâmetros inválidos (ex.: `month=abc` ou `limit=0`).
- `404 Not Found`: desenvolvedor sem eventos para o recorte solicitado.
- `409 Conflict`: tentativa de registrar `event_id` duplicado (idempotência via transação atômica).

## Modelagem DynamoDB

- **Tabela:** `ai_usage_events`
- **Partition Key (`HASH`):** `developer_id` (`S`) — ex.: `dev-123`, `dev-456`, `dev-789`
- **Sort Key (`RANGE`):** `event_sk` (`S`) — formato `TS#<timestamp>#EVT#<event_id>`
- **Atributos principais:** `event_id` (UUID), `timestamp` (ISO-8601 UTC), `tool`, `quantity` (`N`), `cost_usd` (`N`)

## CI/CD e Testes

O workflow do GitHub Actions na `master` executa os jobs `api`, `frontend` e `docker` (incluindo `gofmt -l .`, `go test -race -v ./...`, testes unitários do Angular e builds multi-stage).

### Backend (Go)

```bash
cd api && go test -race -v ./...
```

Inclui testes unitários em `internal/service` (validação acumulada na criação de eventos e agregação de resumo por ferramenta/última atividade).

### Frontend (Angular)

```bash
cd frontend && npm test -- --watch=false
```

## Decisões tomadas

- **Ordenação decrescente no serviço:** `UsageService.ListEvents` ordena por `Timestamp` decrescente (com desempate por `EventID`) antes de aplicar `limit`, evitando dependência da ordem padrão ascendente do DynamoDB.
- **Identidade explícita no seed:** `scripts/seed.sh` gera UUID por evento, grava `event_id` e usa `#EVT#<uuid>` em `event_sk` para evitar colisão e perda de ID na leitura.
- **Massa paritária com agregação:** mesma quantidade de eventos por desenvolvedor, com múltiplos registros da mesma ferramenta no mesmo mês para evidenciar somas no resumo.
- **Observabilidade:** logs de requisição e erro na API para rastrear status, parâmetros inválidos e falhas de repositório.

## O que ficou faltando

- Cobertura automatizada adicional para `ListEvents` (filtro mensal, ordenação e `ErrNotFound`) e specs de componentes/serviços no Angular, se ainda não estiverem no repositório.
- Lint automatizado de `docs/openapi.yaml` no pipeline de CI.
- Paginação cursor-based em produção, autenticação/autorização, rate limiting e testes E2E.
- Padronização visual de casas decimais entre a tabela de ferramentas e a lista de eventos no dashboard (se desejado).

## Uso de IA

A IA foi utilizada como apoio técnico para diagnosticar a ausência de `event_id` no scan do LocalStack, revisar a ordenação decrescente em `service/usage.go`, estruturar o seed com paridade e somas mensais, alinhar a especificação `docs/openapi.yaml` ao código, organizar o `README.md` e revisar o checklist de requisitos não-funcionais. Todas as alterações de código, rebuilds, consultas `curl`, testes e telas do dashboard foram executados e validados manualmente no ambiente local.
