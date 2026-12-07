<p align="center">
  <img src="logo.svg" alt="Логотип joon" width="120" height="120">
</p>

<h1 align="center">Список задач (To-Do List) — Go + Svelte 5</h1>

Тестовое задание: полнофункциональный To-Do со строгой слоистой архитектурой,
конкурентно-безопасным SQLite, сквозной типобезопасностью Go ↔ TypeScript и
современным лёгким интерфейсом.

> **CI/CD** в `.github/workflows/ci.yml`: lint, `go test -race`, проверка контракта,
> сборка SPA/бинаря и **автодеплой на Azure VM** при пуше в `main`/`master`.

---

## Возможности

- Вход через **Telegram Login Widget**; задачи **изолированы по пользователю**
  (`user_id`), сессия — в HttpOnly-cookie.
- **«Подключить уведомления»**: deep-link к боту, одноразовый токен и привязка
  Telegram-чата (`chat_id`) через webhook `/start`.
- **Дедлайн задачи** (дата/время) и **напоминание в Telegram**, когда срок наступает.
- **Редактирование срока** после создания и переключатель **«Уведомить в Telegram»**
  (иконка самолётика, по умолчанию включён и виден только при подключённых уведомлениях).
- Добавление задач (Enter / кнопка), тримминг и валидация на бэкенде и фронтенде.
- Отметка выполнения с **оптимистичным обновлением** и откатом при ошибке.
- Удаление задач с оптимистичным удалением и откатом.
- Сохранение после перезагрузки страницы (SQLite, WAL).
- Фильтры «Все / Активные / Выполненные» и счётчики — мгновенно, из кэша.
- Уведомления (toasts) при ошибках сети/сервера.
- Адаптивный UI, светлая/тёмная тема: автоматически по `prefers-color-scheme` и
  **ручной переключатель** (солнце/луна) с сохранением выбора в `localStorage`.

---

## Технологический стек

| Слой | Технологии |
|------|-----------|
| Backend | Go, `net/http` (ServeMux, метод-роутинг), `log/slog`, `context` |
| Архитектура | Strict Clean Architecture + CQRS (Commands/Queries), Composition Root |
| Хранилище | SQLite (`modernc.org/sqlite`, pure-Go), WAL, раздельные writer/reader пулы, optimistic locking, `goose`-миграции |
| Контракт | **OpenAPI 3.1** → `oapi-codegen` (strict-server) + `openapi-typescript`/`openapi-fetch` |
| Frontend | **Svelte 5 (runes)**, TypeScript strict, Vite, **TanStack Query**, Tailwind CSS v4 |
| Аутентификация | **Telegram Login Widget** (проверка HMAC-SHA256 по bot token), серверные сессии, HttpOnly/Secure cookie, изоляция задач по `user_id` |
| Наблюдаемость | `slog` + `request_id`, OpenTelemetry (`otelhttp`), Prometheus `/metrics`, `/healthz`, `/readyz` |
| Безопасность | CSP, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, таймауты, `MaxBytesReader` |

---

## Архитектура

Правило зависимостей: внутренние слои не знают о внешних.

```
        inbound adapter                  core                         outbound adapter
   ┌────────────────────┐   ┌────────────────────────────┐   ┌────────────────────────┐
   │ adapter/inbound/   │──▶│ usecase (CQRS)             │──▶│ adapter/outbound/      │
   │ http (strict srv,  │   │ Command/Query handlers     │   │ sqlite (reader/writer) │
   │ middleware, dto)   │   │ ports: TaskRepository      │   │ реализует порт         │
   └────────────────────┘   └────────────────────────────┘   └────────────────────────┘
                  │                     ▲  ▲
                  │          ┌──────────┘  └───────────┐
                  │   ┌──────┴───────┐        ┌────────┴────────┐
                  └──▶│   domain     │        │  platform       │
                      │ Task,Title,  │        │ config,logging, │
                      │ errors,ports │        │ telemetry,system│
                      └──────────────┘        └─────────────────┘
```

- **domain** — сущность `Task`, value object `TaskTitle` (валидируется при
  конструировании), типизированные ошибки (`errors.Is`/`As`), порты.
- **usecase** — CQRS: команды (`CreateTask`, `UpdateTask`, `DeleteTask`) и
  запрос (`ListTasks`). Вся бизнес-логика здесь, хендлеры тонкие.
- **adapter/inbound/http** — сгенерированный из OpenAPI strict-server,
  middleware (request_id, логирование, recover, security-headers, лимит тела,
  OTel, метрики), маппинг доменных ошибок в RFC 7807 `application/problem+json`.
- **adapter/outbound/sqlite** — реализация порта, раздельные пулы, миграции,
  optimistic locking.
- **platform** — конфиг, логи, телеметрия, часы/генератор ID.
- **internal/app** — Composition Root: явная сборка графа зависимостей,
  запуск сервера и graceful shutdown.

---

## HTTP API

Единый контракт — [`api/openapi.yaml`](api/openapi.yaml) (OpenAPI 3.1).

| Метод | Путь | Назначение | Успех |
|-------|------|-----------|-------|
| `GET` | `/api/v1/tasks?status=all\|active\|done` | Список задач | 200 |
| `POST` | `/api/v1/tasks` | Создать `{title, dueAt?, notifyTelegram?}` | 201 |
| `PATCH` | `/api/v1/tasks/{id}` | Toggle/rename `{title?, done?, version}` | 200 |
| `PATCH` | `/api/v1/tasks/{id}/schedule` | Срок и флаг `{dueAt, notifyTelegram, version}` | 200 |
| `DELETE` | `/api/v1/tasks/{id}` | Удалить | 204 |
| `GET` | `/api/v1/auth/telegram` | Callback Telegram Login Widget | 302 |
| `GET` | `/api/v1/auth/me` | Текущий статус входа | 200 |
| `POST` | `/api/v1/auth/logout` | Выход (удаление сессии) | 204 |
| `POST` | `/api/v1/notifications/connect` | Deep-link для подключения уведомлений | 200 |
| `DELETE` | `/api/v1/notifications/connect` | Отключить уведомления | 204 |
| `POST` | `/api/v1/telegram/webhook` | Webhook бота (secret header) | 200 |
| `GET` | `/healthz` | Liveness | 200 |
| `GET` | `/readyz` | Readiness (ping БД) | 200 / 503 |
| `GET` | `/metrics` | Prometheus-метрики | 200 |

`dueAt` — необязательный дедлайн в формате RFC 3339 (`2026-12-07T18:00:00Z`);
фронтенд берёт локальные дату/время и отправляет их в UTC. В расписании
`dueAt: null` очищает срок, а изменение срока заново взводит напоминание.
`notifyTelegram` — флаг конкретной задачи (по умолчанию `true`).

Ошибки — RFC 7807: `400` (валидация), `401` (нужен вход), `404` (не найдено),
`409` (конфликт версий), `413` (тело слишком большое), `500`.

```jsonc
// 409 Conflict
{ "type": "conflict", "title": "Conflict", "status": 409,
  "detail": "task was modified concurrently", "request_id": "..." }
```

---

## Аутентификация (Telegram Login Widget)

- Фронтенд рендерит официальный виджет (`TelegramLogin.svelte`) с
  `data-auth-url=/api/v1/auth/telegram`; username бота приходит из `/api/v1/auth/me`.
- Backend проверяет подпись **HMAC-SHA256** (`secret = SHA256(bot_token)`),
  свежесть `auth_date` (≤ 1 часа), делает upsert пользователя по `telegram_id`,
  создаёт серверную сессию и ставит cookie `session`
  (`HttpOnly`, `Secure` при HTTPS, `SameSite=Lax`), затем редиректит на `/`.
- Задачи фильтруются по `user_id`; чужой id → `404` (без утечки существования).
- Без `TELEGRAM_BOT_TOKEN` — **гостевой режим** (единый пользователь `guest`),
  виджет не показывается.
- CSP разрешает `https://telegram.org` (скрипт) и `https://oauth.telegram.org` (iframe).
- **Подключение уведомлений:** `POST /api/v1/notifications/connect` выдаёт одноразовый
  deep-link `https://t.me/<bot>?start=<token>`; бот получает `/start <token>` на
  `POST /api/v1/telegram/webhook` (проверка `X-Telegram-Bot-Api-Secret-Token`),
  привязывает `chat_id` и подтверждает сообщением. Статус отдаётся в
  `/api/v1/auth/me` полем `notificationsConnected`.
- **Напоминания:** воркер раз в 30 секунд выбирает незавершённые задачи с
  наступившим `dueAt`, включённым флагом `notifyTelegram` и у пользователей с
  подключёнными уведомлениями, и отправляет сообщение ботом. Доставка
  идемпотентна (`reminder_sent_at`), при ошибке отправки повторяется на
  следующем проходе. Изменение срока сбрасывает отметку доставки.

---

## Структура проекта

```
joon/
├── api/openapi.yaml                 # единый контракт OpenAPI 3.1
├── api/oapi-codegen.yaml            # конфиг генерации Go-сервера
├── cmd/app/main.go                  # entrypoint
├── internal/
│   ├── app/app.go                   # Composition Root + graceful shutdown
│   ├── domain/                      # Task, TaskTitle, ошибки, порты (+ fuzz)
│   ├── usecase/
│   │   ├── command/                 # команды (изменение состояния)
│   │   └── query/                   # запросы (чтение)
│   ├── adapter/
│   │   ├── inbound/http/            # strict-server, middleware, метрики, роутер
│   │   │   └── api/server.gen.go    # сгенерировано oapi-codegen
│   │   └── outbound/sqlite/         # пулы, репозиторий, goose-миграции
│   └── platform/                    # config, logging, telemetry, system, lifecycle
├── web/                             # Svelte 5 + Vite + TS + Tailwind
│   ├── src/lib/api/                 # client.ts, generated schema.d.ts, queries
│   ├── src/lib/components/          # TaskComposer, TaskList, TaskItem, ...
│   └── dist/                        # собранный SPA (встраивается в бинарь)
├── Makefile
├── .golangci.yml
├── go.mod
└── README.md
```

---

## Запуск

### Требования
- Go (версия из `go.mod`)
- Node.js 20+ и npm

### Режим разработки

Локальные секреты берутся из `.env` (в `.gitignore`). Скопируйте шаблон и при
необходимости заполните токен бота:
```bash
cp .env.example .env    # Windows: copy .env.example .env
```

Бэкенд:
```bash
go run ./cmd/app          # http://localhost:8080
```
Фронтенд (Vite dev-сервер с прокси `/api` → `:8080`):
```bash
cd web
npm install
npm run dev               # http://localhost:5173
```

### Продакшн-как-один-бинарь

```bash
cd web && npm install && npm run build && cd ..
go build -o bin/app ./cmd/app
./bin/app                 # отдаёт и API, и собранный SPA из web/dist
```

> `web/dist` встраивается через `//go:embed`, поэтому один бинарник отдаёт и API,
> и фронтенд.

### Переменные окружения

| Переменная | Назначение | По умолчанию |
|-----------|-----------|--------------|
| `PORT` | порт HTTP | `8080` |
| `DB_PATH` | путь к SQLite | `./data/app.db` |
| `LOG_LEVEL` | `debug\|info\|warn\|error` | `info` |
| `LOG_FORMAT` | `json\|text` | `json` |
| `OTEL_ENABLED` | включить OTLP-трейсинг | `false` |
| `OTEL_SERVICE_NAME` | имя сервиса | `joon` |
| `SHUTDOWN_TIMEOUT` | дренирование при остановке | `10s` |
| `READ_POOL_SIZE` | размер reader-пула | `4` |
| `MAX_BODY_BYTES` | лимит тела запроса | `65536` |
| `TELEGRAM_BOT_TOKEN` | токен бота (из `.env`); включает Telegram-auth | — |
| `TELEGRAM_BOT_USERNAME` | username бота для виджета | — |
| `AUTH_REQUIRED` | требовать вход при заданном токене | `true` |
| `SESSION_TTL` | время жизни сессии | `720h` |
| `PUBLIC_BASE_URL` | публичный URL для регистрации Telegram webhook | — |
| `TELEGRAM_WEBHOOK_SECRET` | секрет webhook (по умолчанию — SHA256(bot token)) | — |
| `ENV_FILE` | путь к `.env` | `.env` |

`.env` подхватывается при старте и **не переопределяет** уже заданные env-переменные;
`.env` в `.gitignore`, в репозиторий кладётся только `.env.example`. Загрузка токена
реализована; сам вход через **Telegram Login Widget** спроектирован во внутреннем
дизайн-документе (вне репозитория). Пустой `TELEGRAM_BOT_TOKEN` — гостевой режим.

---

## Тесты и качество

```bash
go test ./...                       # unit + integration
go test -race -count=1 ./...        # race detector (SQLite concurrency)
go test -run=^$ -fuzz=FuzzNewTaskTitle -fuzztime=15s ./internal/domain
go vet ./...                        # статический анализ
cd web && npm run check             # svelte-check (TypeScript strict)
```

Покрыто:
- **domain** — валидация `TaskTitle`, граничные случаи + Go fuzz.
- **usecase** — команды/запросы на fake-репозитории (включая 409-конфликт).
- **sqlite** — CRUD, фильтры, optimistic locking, параллельные вставки (`-race`).
- **http** — полный жизненный цикл API, валидация, `413`, заголовки безопасности,
  `/healthz`, `/readyz`, `/metrics`.

Перегенерация контракта после правок `api/openapi.yaml`:
```bash
make gen     # oapi-codegen (Go) + openapi-typescript (TS)
```

### CI (GitHub Actions)

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) на push/PR прогоняет:
- **backend:** `go vet`, `golangci-lint`, `go test -race`, проверку что
  `server.gen.go` соответствует `api/openapi.yaml` (`git diff --exit-code`);
- **frontend:** `npm ci`, `svelte-check`, `vite build`, проверку `schema.d.ts`;
- **build:** сборку SPA и `go build ./cmd/app`;
- **deploy (CD):** на пуш в `main`/`master` — сборку Docker-образа, передачу по SSH на
  Azure VM, `docker load` и перезапуск контейнера с healthcheck (`/healthz`).

То же локально: `make ci` (без деплоя).

### Чистая упаковка архива (важно для ревью)

`.gitignore` исключает `node_modules/`, `bin/`, `.idea/`, `data/`, БД, логи — в Git
попадают только исходники (`git ls-files`). Поэтому **не архивируйте рабочую
папку**: в zip попадут `.git/`, `node_modules/` и бинарники. Собирайте архив из Git:

```bash
git add -A && git commit -m "..."
make archive      # → joon-clean.zip из HEAD (без node_modules/.git/bin/data)
```

`web/dist` хранится в репозитории намеренно: он встраивается через `//go:embed`,
поэтому свежий клон собирается командой `go build ./cmd/app` без предварительной
сборки фронта. Пересобирается он в `make build`, CI и Dockerfile.

### Деплой на Azure VM (CD)

Пуш в `main`/`master` запускает job `deploy`: собирает образ из `deploy/Dockerfile`,
передаёт его по SSH на VM, делает `docker load` и перезапускает приложение. Схема:

- приложение слушает только `127.0.0.1:8080`;
- **Caddy** (контейнер с `--network host`) слушает `80/443`, автоматически получает и
  продлевает сертификат **Let's Encrypt** для `APP_DOMAIN` и проксирует на приложение
  (HTTP→HTTPS редирект, HSTS — из коробки);
- `PUBLIC_BASE_URL=https://<APP_DOMAIN>` попадает в env контейнера, поэтому при старте
  приложение автоматически регистрирует Telegram webhook (`setWebhook`);
- БД — named volume `joon-data`, сертификаты — volume `caddy_data`; оба переживают деплой;
- публичный адрес: **https://todo.indonesiacentral.cloudapp.azure.com/**.

Домен задаётся переменной репозитория `APP_DOMAIN` (Settings → Variables and secrets →
Actions → Variables). Если не задана — используется `todo.indonesiacentral.cloudapp.azure.com`.
Скрипт — [`deploy/remote-deploy.sh`](deploy/remote-deploy.sh).

Требуемые GitHub Secrets (Settings → Secrets and variables → Actions):

| Secret | Значение |
|--------|----------|
| `TELEGRAM_BOT_TOKEN` | токен бота (добавлен) |
| `TELEGRAM_BOT_USERNAME` | username бота (добавлен) |
| `AZURE_SSH_KEY` | **содержимое** `_TZ/joon_key.pem` (приватный ключ VM) |
| `AZURE_HOST` | публичный IP ресурса `joon-ip` (Azure Portal → `joon-ip`) |
| `AZURE_USER` | опционально; по умолчанию `azureuser` |

`AZURE_SSH_KEY` и `AZURE_HOST` обязательны. Ключ и `_TZ/` **не** попадают в Git
(`.gitignore`) и в Docker-образ (`.dockerignore`). Пример через `gh`:

```bash
gh secret set AZURE_SSH_KEY < "_TZ/joon_key.pem"
gh secret set AZURE_HOST --body "<PUBLIC_IP>"
# gh secret set AZURE_USER --body "azureuser"   # необязательно
```

---

## Ключевые решения (ADR, кратко)

1. **Strict Clean Architecture + CQRS.** Домен изолирован, зависимости направлены
   внутрь, чтение и запись разделены — проще тестировать и развивать.
2. **SQLite `modernc.org/sqlite` (pure-Go).** Без CGO (важно для Windows/Docker),
   WAL для параллельных чтений.
3. **Раздельные writer/reader пулы.** Writer с `SetMaxOpenConns(1)` сериализует
   записи и исключает `SQLITE_BUSY`, reader-пул обслуживает параллельные чтения.
4. **Optimistic locking (`version`).** Корректность при конкурентных изменениях:
   устаревший апдейт возвращает `409`, а не затирает данные.
5. **OpenAPI 3.1 как единственный источник истины.** Go-сервер и TS-клиент
   генерируются из одной спеки — контракт не «дрейфует».
6. **Svelte 5 + TanStack Query.** Лёгкий бандл (~37 KB gzip JS), реактивность на
   runes, оптимистичные мутации с rollback и инвалидацией кэша.
7. **Наблюдаемость и hardening из коробки.** `slog` + request_id, OTel, метрики,
   health/readiness, CSP и security-headers, таймауты, лимит тела.

---

## AI-assisted workflow (прозрачность)

Проект собирался с помощью AI-ассистента:
- AI использовался для генерации бойлерплейта, слоёв Clean Architecture, тестов,
  OpenAPI-спеки и UI-компонентов.
- Архитектурные решения (границы слоёв, пулы SQLite, optimistic locking, выбор
  стека) задавались и ревьюились человеком; итоговая верификация — тестами,
  `-race`, fuzz, `go vet`, `svelte-check` и живым smoke-тестом API.

---

## Ограничения

- Вход только через **Telegram**; других провайдеров (email/OAuth) нет.
- CSRF-защита опирается на `SameSite=Lax` + `HttpOnly`/`Secure` cookie; отдельного
  CSRF-токена нет.
- Нет rate limiting на auth-эндпоинты.
- Напоминание по каждому сроку отправляется **один раз**; повторные и
  периодические напоминания (snooze, «каждый день») пока не поддерживаются.
  Повторное уведомление можно получить, изменив срок задачи.
- Гостевой режим (без токена) — один общий список без логина и напоминаний.

---

## Troubleshooting (Windows)

Если `go build` падает с ошибками вида `package ... is not in std`, проверьте,
что `GOROOT` указывает на каталог установки Go (например, `C:\Program Files\Go`),
а не на папку с проектами. `D:\Go` в этой системе — рабочая директория, а не
установка Go.
