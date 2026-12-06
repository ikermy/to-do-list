# План реализации: «Список задач» (To-Do List) — production-grade

> Тестовое задание. Бэкенд — Go. Фронтенд — **Вариант B: Svelte 5 (Runes) + TypeScript (strict) +
> TanStack Query**, контракт — **OpenAPI 3.1** со сквозной типобезопасностью (Go ↔ TS).
> Цель — показать технологии уровня Senior/Staff: строгую Clean Architecture, конкурентно-безопасный
> SQLite, наблюдаемость, безопасность, тестируемость и поставку через CI/CD.

Выбранный базовый вариант: **B — Modern Type-Safe SPA** (Go REST/OpenAPI + Svelte 5 + TS).
Hypermedia-вариант (templ + HTMX) сознательно не смешивается, чтобы не размывать архитектуру.

---

## 0. TL;DR — итоговый стек

| Слой | Технологии |
|------|-----------|
| Backend | Go 1.23+ (stdlib `net/http` ServeMux), `log/slog`, `context`, `signal.NotifyContext` |
| Архитектура | Strict Clean Architecture + CQRS (Commands/Queries) + Functional Options + Composition Root |
| Хранилище | SQLite (`modernc.org/sqlite`, pure-Go), WAL, **раздельные reader/writer пулы**, optimistic locking (`version`), goose-миграции |
| Контракт | **OpenAPI 3.1** → `oapi-codegen` (strict-server) на Go, `openapi-typescript` + `openapi-fetch` на фронте |
| Frontend | **Svelte 5 (Runes) + TypeScript strict + Vite**, **TanStack Query (Svelte)**, Tailwind CSS v4 |
| Наблюдаемость | `slog` + `request_id`/`trace_id` в `context`, OpenTelemetry (`otelhttp`), Prometheus `/metrics` |
| Безопасность | CSP с nonce, `X-Content-Type-Options`, `Referrer-Policy`, строгие таймауты, `http.MaxBytesReader` |
| Тесты | unit + property/fuzz + contract (OpenAPI) + integration (`-race -count=10`) + E2E Playwright |
| Поставка | GitHub Actions (lint → govulncheck → test → build → deploy), multi-stage distroless, `docker-compose`, Fly.io |

---

## 1. Требования и критерии приёмки

### Функциональные
| # | Функция | Критерий приёмки |
|---|---------|------------------|
| 1 | Добавление задач | Ввод + Enter/кнопка → задача в списке (optimistic update) |
| 2 | Отметка выполнения | Чекбокс/клик переключает статус, мгновенный отклик, при ошибке — rollback + тост |
| 3 | Удаление | Кнопка удаляет, оптимистично, с rollback при сбое |
| 4 | Сохранение после F5 | После перезагрузки задачи и статусы на месте (SQLite, persistent volume) |

### Нефункциональные (Senior/Staff bar)
- Строгое направление зависимостей, домен без внешних импортов, Value Objects с инвариантами.
- CQRS-разделение, тонкие хендлеры, вся логика в usecase.
- Конкурентно-безопасный SQLite без `SQLITE_BUSY`, optimistic locking при обновлении.
- Graceful shutdown с дренированием соединений и закрытием пулов.
- Наблюдаемость: структурные логи, request/trace id, OTel, метрики, `/healthz`, `/readyz`.
- Hardening: заголовки безопасности, CSP с nonce, таймауты, лимит тела.
- Сквозная типобезопасность Go↔TS из одного OpenAPI-контракта.
- Тесты: unit, fuzz, contract, integration с `-race`, E2E в контейнере.
- CI/CD с supply-chain проверками; живой демо-стенд; ADR + лог AI-assisted workflow.

---

## 2. Архитектура: Strict Clean Architecture

Правило зависимостей: **внутренние слои не знают о внешних**. Домен и usecase не импортируют
`net/http`, SQL, драйверы. Внешние адаптеры реализуют порты (интерфейсы), объявленные внутри.

```
        inbound adapter                  core                         outbound adapter
   ┌────────────────────┐   ┌────────────────────────────┐   ┌────────────────────────┐
   │  adapter/inbound/  │──▶│  usecase (CQRS)            │──▶│  adapter/outbound/     │
   │  http (handlers,   │   │  Command / Query handlers  │   │  sqlite (reader/writer)│
   │  middleware, dto)  │   │  ports: TaskRepository IF  │   │  реализует порт        │
   └────────────────────┘   └────────────────────────────┘   └────────────────────────┘
                  │                     ▲  ▲
                  │          ┌──────────┘  └───────────┐
                  │   ┌──────┴───────┐        ┌────────┴────────┐
                  └──▶│   domain     │        │  platform       │
                      │ Task,Title,  │        │ config,logging, │
                      │ errors, ports│        │ telemetry,lifecycle
                      └──────────────┘        └─────────────────┘
```

Поток: `HTTP handler → Command/Query → TaskRepository (порт) → SQLite adapter`.
Хендлеры: bind+validate DTO → вызов usecase → map domain errors → HTTP. Логика только в usecase.

### 2.1 Domain (чистое ядро)
- Сущность `Task` с инвариантами; **Value Object `TaskTitle`** валидируется при конструировании
  (`NewTaskTitle(raw) (TaskTitle, error)`), внутри хранит нормализованное (trim) значение.
- Доменные ошибки — sentinel/typed через `errors.Is`/`errors.As`: `ErrTaskNotFound`,
  `ErrTaskTitleEmpty`, `ErrTaskTitleTooLong`, `ErrVersionConflict`.
- Порты объявлены в домене/usecase: `TaskRepository`, `Clock`, `IDGenerator` (для детерминированных тестов).

```go
// domain/title.go
type TaskTitle struct{ value string }
func NewTaskTitle(raw string) (TaskTitle, error) { /* trim, 1..MaxTitleLen, запрет управляющих */ }

// domain/task.go
type Task struct {
    ID        TaskID
    Title     TaskTitle
    Done      bool
    Version   uint64      // optimistic locking
    CreatedAt time.Time
    UpdatedAt time.Time
}

// usecase/ports.go
type TaskRepository interface {
    Create(ctx context.Context, t *domain.Task) error
    List(ctx context.Context, f ListFilter) ([]domain.Task, error)
    Get(ctx context.Context, id domain.TaskID) (domain.Task, error)
    Update(ctx context.Context, t *domain.Task) error // WHERE version = expected, иначе ErrVersionConflict
    Delete(ctx context.Context, id domain.TaskID) error
}
```

### 2.2 Usecase: CQRS (лёгкий, без брокеров)
Разделяем на **Commands** (изменяют состояние) и **Queries** (только чтение) — разные интерфейсы,
разные наборы зависимостей, проще тестировать и кэшировать позже.

```go
// command
type CreateTask struct{ repo TaskRepository; ids IDGenerator; clk Clock }
func (h *CreateTask) Handle(ctx, cmd CreateTaskCmd) (domain.Task, error)

type ToggleTask struct{ repo TaskRepository }
func (h *ToggleTask) Handle(ctx, cmd ToggleTaskCmd) (domain.Task, error) // + optimistic lock retry

type DeleteTask struct{ repo TaskRepository }

// query
type ListTasks struct{ repo TaskRepository }
func (h *ListTasks) Handle(ctx, q ListTasksQuery) ([]domain.Task, error)
```

- Functional Options для конструкторов при необходимости (таймауты, ретраи optimistic lock).
- Ретрай `ErrVersionConflict` (ограниченное число попыток с backoff) — в command-хендлере.

### 2.3 Composition Root (wiring)
Единственное место сборки графа зависимостей — `internal/app`. Явная, читаемая, без DI-магии:
`cfg → logger → telemetry → db pools → repo → commands/queries → http router → server`.
Это упрощает тесты и делает граф зависимостей очевидным на ревью.

---

## 3. Lifecycle & Graceful Shutdown

- `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` — корневой контекст.
- `http.Server` с `BaseContext`, запуск в горутине, ошибка → в канал/`errgroup`.
- На сигнал/ошибку: `srv.Shutdown(ctxWithTimeout)` → дренирование; затем закрытие writer/reader пулов БД;
  затем `telemetry.Shutdown(ctx)` (flush OTel/метрик).
- `errgroup.Group` (или ручной селект) для синхронизации горутин сервера и фоновых задач.
- Конфигурируемые таймауты дренирования (например, 10s), все этапы логируются через `slog`.

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
// ... start server ...
<-ctx.Done()                       // signal or server error
shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
defer cancel()
_ = srv.Shutdown(shutdownCtx)      // drain
_ = writerDB.Close(); _ = readerDB.Close()
_ = otelShutdown(shutdownCtx)
```

---

## 4. SQLite: конкурентность, транзакционность, миграции

### 4.1 Раздельные пулы (исключаем `SQLITE_BUSY`)
- **Writer pool:** DSN `file:app.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)`,
  `db.SetMaxOpenConns(1)` — сериализует записи, устраняя гонку блокировок.
- **Reader pool:** тот же файл, но read-only/больший пул (`SetMaxOpenConns(N)`) для параллельных чтений
  под WAL (WAL допускает параллельных читателей при одном писателе).
- `TaskRepository.ReadDB` / `WriteDB` — два `*sql.DB`; запись → writer, чтение → reader.
- Прагмы: `journal_mode=WAL`, `busy_timeout`, `foreign_keys=ON`, `synchronous=NORMAL`.

### 4.2 Optimistic Locking
```sql
UPDATE tasks
   SET title = ?, done = ?, updated_at = ?, version = version + 1
 WHERE id = ? AND version = ?;
-- RowsAffected == 0 → ErrVersionConflict (домен)
```
- Каждый апдейт несёт ожидаемую `version`; конфликт → доменная ошибка → HTTP `409 Conflict`.
- Command-хендлер перечитывает и делает ограниченный ретрай (например, 3 попытки).

### 4.3 Идемпотентные миграции
- **goose** (или версионированный `embed`-раннер): `0001_init.sql`, `0002_add_version.sql`, ...
- Применение при старте, в транзакции, версионирование в `schema_version`; повторный запуск — no-op.
- Схема:
```sql
CREATE TABLE IF NOT EXISTS tasks (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    done       INTEGER NOT NULL DEFAULT 0,
    version    INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,   -- RFC3339 UTC
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks(created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_done ON tasks(done);
```

---

## 5. HTTP API (OpenAPI 3.1 — единый источник истины)

- Префикс API: **`/api/v1`**. Спека: `api/openapi.yaml` (OpenAPI **3.1**).
- Go-сервер генерируется `oapi-codegen` (`strict-server` + `models`) → типизированные хендлеры,
  автоматическая валидация, невозможность разойтись с контрактом.
- TS-клиент генерируется `openapi-typescript` + `openapi-fetch` → типы и клиент для фронта.

| Метод | Путь | Назначение | Успех | Ошибки |
|-------|------|-----------|-------|--------|
| `GET` | `/api/v1/tasks` | Список (фильтр `status=all|active|done`) | 200 | 400 |
| `POST` | `/api/v1/tasks` | Создать `{title}` | 201 | 400, 409 |
| `PATCH` | `/api/v1/tasks/{id}` | Toggle/rename (partial: `{title?, done?, version}`) | 200 | 400, 404, 409 |
| `DELETE` | `/api/v1/tasks/{id}` | Удалить | 204 | 404 |
| `GET` | `/healthz` | Liveness | 200 | — |
| `GET` | `/readyz` | Readiness (ping БД) | 200/503 | — |
| `GET` | `/metrics` | Prometheus | 200 | — |

**Единый формат ошибки (RFC 7807 problem+json):**
```json
{ "type": "validation", "title": "Invalid request", "status": 400, "detail": "title is required", "request_id": "..." }
```
- Маппинг доменных ошибок: `ErrTaskNotFound→404`, `ErrVersionConflict→409`, `ErrTaskTitle*→400`, прочее→500 (без утечки деталей, детали в логах).
- Валидация: `title` обязателен, trim, длина `1..500`, отказ управляющих символов; неизвестные поля — игнор/strict по спеке.

---

## 6. Наблюдаемость и безопасность

### 6.1 Observability
- `log/slog` (JSON в prod, text в dev); `request_id` генерируется middleware и кладётся в `context.Context`;
  проброс `trace_id` из OTel.
- OpenTelemetry: `otelhttp` для inbound/outbound (SQLite pgx-аналог не нужен — трассируем usecase-спаны),
  экспорт OTLP (опционально, выключаемо через env).
- Prometheus `/metrics`: счётчики/гистограммы HTTP, ошибки usecase, латентность.
- `/healthz` — жив, `/readyz` — `readerDB.PingContext` + проверка миграций.
- Логи со слоями: `layer=http|usecase|repo`, `request_id`, `duration_ms`, `status`.

### 6.2 Security hardening (middleware)
- **CSP** с nonce для inline-скриптов (Svelte инжектит модули, поэтому nonce/`script-src 'self'`).
- `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`,
  (опц.) `Strict-Transport-Security` на HTTPS-стенде.
- `http.Server` таймауты: `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`.
- `http.MaxBytesReader` на тело запроса (например, 64 KiB) → `413`.
- Recovery-middleware: паника → 500 + лог stack, без падения сервера.
- Строгий лимит на query/path, нормализация и валидация ID (UUID).

---

## 7. Frontend: Svelte 5 (Runes) + TS strict + TanStack Query

### 7.1 Структура и DX
- **Svelte 5 runes**: `$state`, `$derived`, `$effect`, `$props` — реактивность без сторов.
- **TypeScript strict** (`strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`).
- **Vite** — dev-сервер с proxy `/api` → Go, быстрый HMR, продакшн-бандл.
- **Tailwind CSS v4** (новый движок, `@import "tailwindcss"`) — аккуратный, лёгкий UI; dark-mode через `prefers-color-scheme` и класс.
- **TanStack Query (Svelte)** (`@tanstack/svelte-query`) — серверное состояние, кэш, инвалидация.

### 7.2 Сквозная типобезопасность
- `openapi-typescript` генерирует `web/src/lib/api/schema.d.ts` из `api/openapi.yaml`.
- `openapi-fetch` создаёт типизированный клиент: изменение контракта на бэкенде мгновенно ломает сборку TS.
- `npm run gen:api` в Makefile/CI — генерация из единой спеки (в CI проверяется отсутствие diff).

### 7.3 Оптимистичный UI (TanStack Query)
- `useQuery(['tasks', filter])` — список.
- `useMutation` для create/toggle/delete:
  - `onMutate`: `cancelQueries` + оптимистичное обновление кэша (мгновенный отклик чекбокса/удаления).
  - `onError`: **rollback** к снимку + toast-уведомление.
  - `onSettled`: `invalidateQueries(['tasks'])` — синхронизация с сервером.
- Фильтры «Все / Активные / Выполненные», счётчик активных, empty-state — реактивно через `$derived`.
- Микро-взаимодействия: Enter — добавление, Esc — очистка/отмена inline-edit, анимации переходов.

### 7.4 UI/UX
- Mobile-first, аккуратная карточка, поле ввода + кнопка, список с hover-состояниями.
- Выполненная задача: line-through + приглушённый цвет; плавные transition.
- Empty-state, skeleton/loading на первичной загрузке, toast при ошибках.
- Доступность: семантика, фокус-стили, `aria`-атрибуты у чекбоксов и кнопок.

---

## 8. Тестирование: продвинутый контур

| Уровень | Что | Инструменты |
|---------|-----|-------------|
| Unit (domain/usecase) | Value Objects, инварианты, команды/запросы, маппинг ошибок | `testing`, моки портов (Clock/ID/Repo) |
| **Fuzz / Property-based** | `FuzzNewTaskTitle` — Юникод, эмодзи, управляющие символы, граничные длины, без паник/инвариант-нарушений | `go test -fuzz` |
| Integration (repo) | Реальный SQL: CRUD, optimistic lock (`409`), миграции, WAL | temp SQLite, `t.TempDir()` |
| **Concurrency** | Гонки writer/reader, параллельные апдейты | `go test -race -count=10 ./...` |
| **Contract** | Соответствие реализации `openapi.yaml` (strict-server + проверка спеки) | `oapi-codegen`, скрипт валидации |
| Handler | Статусы, problem+json, middleware, headers безопасности, MaxBytes | `httptest` |
| **E2E (в контейнере)** | 4 сценария + **F5-персистентность** в SQLite | Playwright, docker-compose |

Цель покрытия: **≥ 80%** ядра (domain+usecase+transport). CI гоняет fuzz-корпус и `-race -count=10`.

---

## 9. Поставка: CI/CD, Docker, деплой

### 9.1 GitHub Actions (строгий пайплайн)
```yaml
# .github/workflows/ci.yml (обзор)
jobs:
  quality:
    - golangci-lint v2 (строгий .golangci.yml: errcheck, govet, staticcheck, revive, gosec, revive)
    - govulncheck ./...
    - go test ./... -race -count=1 -cover
    - go test -fuzz=FuzzNewTaskTitle -fuzztime=30s ./internal/domain
    - make gen:api && git diff --exit-code   # контракт Go↔TS не разошёлся
  e2e:
    - docker compose up -d --build
    - npx playwright test
  build:
    - docker build multi-stage (distroless) + push
  deploy:
    - деплой на Fly.io / Render / Railway (только main)
```

### 9.2 Docker / Compose
- **Multi-stage Dockerfile**: builder (Go + `npm ci && npm run build` → embed `web/dist`) → `gcr.io/distroless/static`.
- Один образ отдаёт и API, и собранный SPA (статика через `embed`), healthcheck на `/healthz`.
- `docker-compose.yml`: named volume для SQLite (`./data`), `healthcheck` проба `/healthz`, `readiness` `/readyz`.
- Fly.io: **persistent volume** под SQLite (`fly volumes create`), либо Render/Railway с диском.

### 9.3 Live Demo + README
- Автодеплой из `main`, бейдж CI-статуса и **ссылка на живой стенд** в шапке README.
- `Makefile`: `run`, `test`, `lint`, `fuzz`, `gen:api`, `web`, `build`, `compose`.

---

## 10. Структура проекта

```
joon/
├── cmd/app/main.go                     # thin entrypoint → internal/app.Run
├── internal/
│   ├── domain/                         # чистое ядро
│   │   ├── task.go                     # Task, инварианты
│   │   ├── title.go                    # Value Object TaskTitle + валидация
│   │   ├── errors.go                   # sentinel/typed errors (errors.Is/As)
│   │   ├── ports.go                    # репозиторий/Clock/IDGenerator интерфейсы
│   │   ├── title_test.go
│   │   └── fuzz_title_test.go          # FuzzNewTaskTitle
│   ├── usecase/
│   │   ├── command/                     # CreateTask, ToggleTask, DeleteTask, RenameTask
│   │   ├── query/                       # ListTasks
│   │   └── *_test.go                    # unit с моками портов
│   ├── adapter/
│   │   ├── inbound/http/
│   │   │   ├── server.go               # oapi-codegen strict server impl
│   │   │   ├── middleware/             # request_id, logging, recover, security, otel, maxbytes
│   │   │   └── problem.go              # RFC7807 маппинг доменных ошибок
│   │   └── outbound/sqlite/
│   │       ├── repo.go                 # реализация порта (reader/writer)
│   │       ├── pools.go                # writer(1)/reader(N), WAL pragmas
│   │       ├── migrations/             # goose SQL, embed
│   │       └── repo_test.go            # integration + concurrency
│   ├── platform/
│   │   ├── config/                     # env-конфиг, валидация, дефолты
│   │   ├── logging/                    # slog JSON, уровни, context request_id
│   │   ├── telemetry/                  # otel setup/shutdown, prometheus registry
│   │   └── lifecycle/                  # signal.NotifyContext, graceful shutdown
│   └── app/app.go                      # Composition Root (wiring)
├── api/openapi.yaml                    # OpenAPI 3.1 — единый контракт
├── web/                                # Svelte 5 + Vite + TS strict + Tailwind v4
│   ├── src/
│   │   ├── lib/api/                    # schema.d.ts (gen), client.ts (openapi-fetch), queries.ts
│   │   ├── lib/components/             # TaskList, TaskItem, TaskComposer, Filters, Toast
│   │   ├── routes/+page.svelte
│   │   └── app.css
│   ├── package.json
│   └── vite.config.ts                  # proxy /api → :8080
├── test/e2e/playwright/                # E2E: CRUD + F5 persistence
├── deploy/
│   ├── Dockerfile                      # multi-stage → distroless
│   └── docker-compose.yml              # named volume, health/ready
├── docs/adr/                           # ADR-0001..N
├── .github/workflows/ci.yml
├── .golangci.yml
├── .gitignore
├── go.mod
├── Makefile
└── README.md
```

---

## 11. Переменные окружения и запуск

| Переменная | Назначение | По умолчанию |
|-----------|-----------|--------------|
| `PORT` | порт HTTP | `8080` |
| `DB_PATH` | путь к SQLite | `./data/app.db` |
| `LOG_LEVEL` | `debug|info|warn|error` | `info` |
| `LOG_FORMAT` | `json|text` | `json` |
| `OTEL_ENABLED` | включить OTel | `false` |
| `SHUTDOWN_TIMEOUT` | дренирование | `10s` |
| `READ_POOL_SIZE` | размер reader-пула | `4` |
| `CSP_NONCE` | режим CSP | `on` |

```bash
# локально
go run ./cmd/app                        # API: http://localhost:8080
cd web && npm ci && npm run dev         # UI:  http://localhost:5173 (proxy /api)

# всё в контейнерах
docker compose -f deploy/docker-compose.yml up --build
```

---

## 12. ADR (Architecture Decision Records) — обязательные к написанию

| ADR | Решение | Обоснование |
|-----|---------|-------------|
| ADR-0001 | Strict Clean Architecture + CQRS | Слабая связность, тестируемость, ясные границы |
| ADR-0002 | SQLite `modernc.org/sqlite` + reader/writer пулы | Pure-Go (без CGO), WAL-параллелизм, отсутствие `SQLITE_BUSY` |
| ADR-0003 | Optimistic locking (`version`) | Корректность при конкурентных апдейтах, `409` вместо lost update |
| ADR-0004 | OpenAPI 3.1 как единый контракт + генерация Go/TS | Сквозная типобезопасность, нет дрейфа контракта |
| ADR-0005 | Svelte 5 + TanStack Query, variant B | Лёгкий SPA, оптимистичный UI с rollback |
| ADR-0006 | distroless + embed статики | Один артефакт, минимальная поверхность атаки |

---

## 13. AI-assisted workflow (прозрачность в README)

Раздел README, где честно описано:
- Какие AI-инструменты применялись (генерация бойлерплейта, тестов, UI-компонентов, OpenAPI-спеки).
- Что ревьюилось вручную и как верифицировалось (тесты, линтеры, E2E, `-race`, govulncheck).
- Где AI сгенерировал код под доработку, а где — итоговые решения архитектора.

---

## 14. Пошаговый roadmap

| Этап | Работа | Оценка |
|------|--------|--------|
| 0 | `git init`, `.gitignore`, `go mod`, Makefile, `.golangci.yml`, скелет README | 0.5 ч |
| 1 | domain: `Task`, `TaskTitle`, ошибки, порты + unit/fuzz | 1.5 ч |
| 2 | usecase CQRS (commands/queries) + моки + unit | 1.5 ч |
| 3 | SQLite adapter: writer/reader пулы, goose-миграции, optimistic lock + integration/race | 2 ч |
| 4 | OpenAPI 3.1 + `oapi-codegen` strict-server + middleware (request_id, security, maxbytes, recover) | 2 ч |
| 5 | platform: config, slog, telemetry(OTel/Prometheus), lifecycle(graceful) + `/healthz`,`/readyz`,`/metrics` | 1.5 ч |
| 6 | Frontend: Vite+Svelte5+TS strict+Tailwind, OpenAPI-клиент, TanStack Query, optimistic UI | 3 ч |
| 7 | E2E Playwright (CRUD + F5 persistence), docker-compose | 1.5 ч |
| 8 | CI (lint/govulncheck/test/fuzz/race/gen-diff/e2e/build), distroless, деплой+live demo | 2 ч |
| 9 | README, ADRs, AI-workflow log, скриншот, финальное ревью | 1.5 ч |

Итого: ~17 ч чистой работы.

---

## 15. Definition of Done

- [ ] Все 4 функции работают; UI оптимистичный с rollback и тостами.
- [ ] Данные сохраняются после F5 (SQLite, persistent volume).
- [ ] Домен без внешних импортов; Value Objects валидируют инварианты.
- [ ] CQRS-разделение, тонкие хендлеры, Composition Root.
- [ ] Graceful shutdown (SIGINT/SIGTERM, дренирование, закрытие пулов, flush телеметрии).
- [ ] SQLite: раздельные пулы, WAL, optimistic locking, goose-миграции; нет `SQLITE_BUSY`.
- [ ] OpenAPI 3.1 — единый контракт; генерация Go (`oapi-codegen`) и TS (`openapi-typescript`); CI проверяет отсутствие дрейфа.
- [ ] Наблюдаемость: slog + request_id/trace_id, OTel, `/metrics`, `/healthz`, `/readyz`.
- [ ] Security headers + CSP nonce + таймауты + `MaxBytesReader`.
- [ ] Тесты: unit, fuzz, contract, integration, `-race -count=10`, E2E (включая F5).
- [ ] CI: golangci-lint v2, govulncheck, build distroless; живой демо-стенд + бейдж.
- [ ] ADR + AI-assisted workflow log в README; запуск в 1–2 команды.

---

## 16. Почему это выделяет работу (Senior/Staff сигналы)

- **Strict Clean Architecture + CQRS** — явные границы, домен как ядро.
- **Конкурентно-корректный SQLite** (reader/writer пулы, WAL, optimistic lock) — понимание реальных проблем БД.
- **Сквозная типобезопасность** через единый OpenAPI-контракт с генерацией на обе стороны — инженерная дисциплина.
- **Observability + hardening из коробки** — не «работает на моей машине», а готово к эксплуатации.
- **Supply-chain безопасность** (govulncheck, distroless) и **живой стенд** — доводит до продакшн-уровня.
- **Property/fuzz + E2E в контейнере** — доказанная надёжность, а не только happy-path.
