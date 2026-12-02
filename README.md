# Домашнее задание №12 по Go

**Группа:** BHEMBD-25

**Студент:** Арсений Паниклов

Тема: «Продвинутая инфраструктура. Kubernetes и мониторинг».

Gateway принимает HTTP, а отдельный процесс Ledger обслуживает операции
с данными по gRPC. PostgreSQL и Redis подключены только к Ledger.

## Возможности

- регистрация и вход с выдачей JWT;
- защищённый HTTP API для транзакций, бюджетов и отчётов;
- PostgreSQL и миграции схемы;
- контроль превышения бюджета;
- Redis-кэш отчётов (TTL 30 секунд) и списка бюджетов (TTL 20 секунд);
- отдельный процесс Ledger с gRPC API и Gateway-клиентом;
- импорт и экспорт транзакций в CSV;
- пакетный импорт транзакций через настраиваемый пул воркеров;
- конкурентный расчёт отчёта по категориям;
- единые JSON-ошибки и таймауты запросов;
- Docker Compose для PostgreSQL, Redis, Ledger и Gateway;
- OpenAPI-описание и пример Google Apps Script.

## Структура

```text
gateway/                    HTTP API, JWT middleware и gRPC-клиент
ledger/                     gRPC-сервер, бизнес-логика и доступ к данным
  internal/domain/          сущности и контракты
  internal/service/         бюджеты, транзакции, отчёты и кэш
  internal/repository/      PostgreSQL и Redis
  migrations/               схема БД
proto/ledger/v1/ledger.proto контракт между сервисами
openapi.yaml                спецификация HTTP API
google-apps-script.js       интеграция с Google Таблицами
docker-compose.yml          локальное окружение
```

Направление зависимостей в стенде: `HTTP Gateway → gRPC Ledger → Service → Domain`. PostgreSQL и Redis
подключаются в слое приложения, поэтому бизнес-логика не зависит от деталей
хранения.

## Быстрый запуск

В Bash, WSL или другом окружении с GNU Make:

```sh
cp .env.example .env
# Задайте JWT_SECRET в .env.
make compose-up
curl -fsS http://127.0.0.1:8080/ping
curl -fsS http://127.0.0.1:8080/ready
```

При запуске Ledger применяет миграции Goose. Для отдельного запуска миграций
с хоста используйте `docker compose up -d --wait db`, затем `make migrate-up`.
`make migrate-down` откатывает последнюю миграцию. Остановите Ledger перед
откатом, поскольку на старте он повторно применит миграции.

| Переменная | Назначение |
|---|---|
| `JWT_SECRET` | Обязательный секрет подписи JWT. Задайте длинную случайную строку. |
| `LEDGER_ADDR` | Адрес Ledger для Gateway. В Compose `ledger:50051`, вне Compose по умолчанию `localhost:50051`. |
| `LEDGER_PORT` | Порт gRPC, по умолчанию 50051. При изменении обновите `LEDGER_ADDR`. |
| `GATEWAY_PORT`, `HTTP_HOST_PORT` | Порт Gateway в контейнере и порт хоста, по умолчанию 8080. |
| `REQUEST_TIMEOUT` | Таймаут HTTP-запроса и вызова gRPC. В Compose 5s, локально по умолчанию 2s. |
| `DATABASE_URL` | DSN PostgreSQL для Ledger и Goose, запущенных на хосте. |
| `COMPOSE_DATABASE_URL` | DSN для Ledger внутри Compose, где PostgreSQL доступен на `db:5432`. |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DB_HOST_PORT` | Настройки контейнера БД и его порта на хосте. Согласуйте с обоими DSN. |
| `REDIS_ADDR`, `REDIS_DB` | Redis для Ledger. В Compose `redis:6379` и база 0. |

`/ping` показывает, что HTTP-процесс отвечает. `/ready` вызывает
gRPC Health Check и возвращает 503, если Ledger или PostgreSQL недоступны.
При SIGTERM Gateway завершает текущие HTTP-запросы, а Ledger завершает
активные RPC. Каждому процессу отводится до 10 секунд.

`make build` собирает оба бинарника в `bin/`. `make test` запускает тесты
обоих модулей. `make logs` показывает логи, `make compose-down` убирает
контейнеры стенда. Порты хоста привязаны к loopback. Связь Gateway с Ledger
в локальной сети Compose использует gRPC без TLS.

### Генерация protobuf

Установите `protoc` и добавьте его вместе с каталогом Go bin в PATH.
Сгенерированные файлы хранятся в каждом модуле.

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0
make proto
```

Если `protoc` не находит стандартные .proto, укажите каталог заголовков
дистрибутива через `make proto PROTOC_FLAGS="-I /path/to/include"`.

## Регистрация и авторизация

```powershell
curl.exe -X POST http://localhost:8080/api/auth/register `
  -H "Content-Type: application/json" `
  -d '{"email":"student@example.com","password":"strong-password"}'

curl.exe -X POST http://localhost:8080/api/auth/login `
  -H "Content-Type: application/json" `
  -d '{"email":"student@example.com","password":"strong-password"}'
```

Скопируйте поле `token` из ответа:

```powershell
$token = '<JWT_TOKEN>'
```

## Основные запросы

Создание бюджета:

```powershell
curl.exe -X POST http://localhost:8080/api/budgets `
  -H "Authorization: Bearer $token" `
  -H "Content-Type: application/json" `
  -d '{"category":"еда","limit":15000}'
```

Добавление расхода:

```powershell
curl.exe -X POST http://localhost:8080/api/transactions `
  -H "Authorization: Bearer $token" `
  -H "Content-Type: application/json" `
  -d '{"amount":1250.50,"category":"еда","description":"продукты","date":"2026-11-14"}'
```

Отчёт:

```powershell
curl.exe "http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30" `
  -H "Authorization: Bearer $token"
```

Повторный запрос в течение 30 секунд возвращается из Redis. Ключ имеет вид
`report:summary:YYYY-MM-DD:YYYY-MM-DD`. Список бюджетов хранится под ключом
`budgets:all` и удаляется после изменения бюджета.

## CSV

Экспорт:

```powershell
curl.exe http://localhost:8080/api/transactions/export.csv `
  -H "Authorization: Bearer $token" -o transactions.csv
```

Импорт принимает `text/csv` со столбцами `amount,category,description,date`:

```powershell
curl.exe -X POST http://localhost:8080/api/transactions/import.csv `
  -H "Authorization: Bearer $token" `
  -H "Content-Type: text/csv" `
  --data-binary '@transactions.csv'
```

## Пакетный импорт

Эндпоинт `POST /api/transactions/bulk` принимает JSON-массив транзакций.
Число воркеров задаётся параметром `workers` от 1 до 64; значение по умолчанию
равно 4.

```powershell
curl.exe -X POST "http://localhost:8080/api/transactions/bulk?workers=4" `
  -H "Authorization: Bearer $token" `
  -H "Content-Type: application/json" `
  -d '[{"amount":1250.50,"category":"еда","description":"продукты","date":"2026-11-17"},{"amount":450,"category":"транспорт","description":"такси","date":"2026-11-17"}]'
```

Ответ всегда содержит сводку по обработанным элементам:

```json
{
  "accepted": 1,
  "rejected": 1,
  "errors": [
    {"index": 1, "error": "budget exceeded"}
  ]
}
```

Частичные ошибки возвращаются с кодом `200 OK`. При отмене запроса или
истечении таймаута Gateway возвращает `504 Gateway Timeout`. Если итог
импорта не получен по gRPC, счётчики в ответе не подтверждают число
сохранённых строк. Проверьте список транзакций перед повторной отправкой.

Ошибки gRPC преобразуются в HTTP: `InvalidArgument` → 400,
`FailedPrecondition` и `Aborted` → 409, `DeadlineExceeded` → 504,
внутренние ошибки и недоступность сервиса → 500.

## Google Таблицы

1. Создайте листы `Transactions` и `Report`.
2. В `Transactions` используйте столбцы: сумма, категория, описание, дата.
3. В `Report!B1` и `Report!B2` укажите начало и конец периода.
4. Откройте **Расширения → Apps Script** и вставьте содержимое
   `google-apps-script.js`.
5. Укажите публичный адрес Gateway в `API_BASE`.
6. Один раз выполните `login(email, password)`, затем используйте
   `addTransactionFromActiveRow()` и `loadMonthlyReport()`.

## Документация и проверка

OpenAPI: [openapi.yaml](openapi.yaml).

```powershell
go test ./ledger/... ./gateway/...
go test -race ./ledger/... ./gateway/...
go vet ./ledger/... ./gateway/...
go test -coverprofile=cover.out ./ledger/... ./gateway/...
```

Остановка:

```powershell
docker compose down
```
