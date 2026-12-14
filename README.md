# Система аналитики личных трат

Gateway принимает HTTP-запросы на порту `8080` и передаёт их в Ledger по gRPC.
Ledger проверяет бюджет, сохраняет расходы в PostgreSQL и кеширует результаты в Redis.
Контракт сервисов описан в [ledger.proto](proto/ledger/v1/ledger.proto).

## Локальный запуск

Понадобятся Docker с Compose v2, GNU Make и Goose v3. Запускайте команды
из корня проекта. Для первого запуска подходят значения из `.env.example`.

```sh
cp .env.example .env     # заполнить значения
make migrate-up          # дождаться PostgreSQL и применить миграции
make compose-up          # запустить db, redis, ledger и gateway

curl http://localhost:8080/ping
curl http://localhost:8080/api/transactions
```

В PowerShell можно использовать `Copy-Item .env.example .env` и `curl.exe`.
Копируйте шаблон только при первом запуске, чтобы сохранить свои настройки.
Ожидаются HTTP 200 и ответы `"pong"` и `[]` для пустой базы.

При изменении схемы повторите `make migrate-up` перед запуском приложений.
Версии миграций находятся в [Ledger/migrations](Ledger/migrations).
Проверить соединение между сервисами можно командой
`docker compose logs ledger gateway`. В логах Ledger указывает адрес
`0.0.0.0:50051`, а Gateway подтверждает подключение к `ledger:50051`.

## Команды

| Команда | Действие |
| --- | --- |
| `make build` | Собирает `bin/gateway` и `bin/ledger`. На Windows добавляется расширение `.exe`. |
| `make test` | Выполняет `go test ./...` в обоих модулях. Тестам Ledger нужна БД после миграций. |
| `make migrate-up` | При `USE_COMPOSE_DB=1` запускает PostgreSQL и ждёт готовности. Затем запускает Goose с `DATABASE_URL`. |
| `make migrate-down` | Откатывает одну миграцию в работающей БД. Откат может удалить таблицу с данными. |
| `make compose-up` | Собирает образы, запускает стенд в фоне и ждёт готовности контейнеров. |
| `make compose-down` | Останавливает и удаляет контейнеры стенда. Именованные тома сохраняются. |
| `make logs` | Показывает поток логов Gateway и PostgreSQL. Для выхода нажмите Ctrl+C. |
| `make proto` | Обновляет Go-код в `Ledger/ledger/v1` и `Gateway/ledger/v1` из одного контракта. |

## Настройки

Make и Compose читают корневой [шаблон настроек](.env.example) после его
копирования в `.env`. Переменные окружения имеют приоритет. Файл `.env`
исключён из Git. Указывайте значения в формате `ИМЯ=значение` без кавычек.

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `USE_COMPOSE_DB` | `1` | Запуск БД перед миграциями. Для уже работающей внешней БД задайте `0`. |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `postgres`, `postgres`, `cashapp` | Начальные настройки локального PostgreSQL при создании тома. |
| `DB_PORT` | `5432` | Порт PostgreSQL на хосте. |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable` | Подключение Goose и тестов с хоста. |
| `LEDGER_DATABASE_URL` | `postgres://postgres:postgres@db:5432/cashapp?sslmode=disable` | Compose передаёт эту строку контейнеру Ledger как `DATABASE_URL`. |
| `REDIS_PORT`, `REDIS_DB` | `6379`, `0` | Порт Redis на хосте и номер базы. Внутри Compose используется `redis:6379`. |
| `GRPC_PORT` | `50051` | Внутренний порт Ledger. На хост не публикуется. |
| `LEDGER_ADDR` | `ledger:50051` | Адрес Ledger для Gateway в Compose. При запуске обоих процессов на хосте используйте `localhost:50051`. |
| `GATEWAY_PORT` | `8080` | Внешний порт HTTP. Внутри контейнера Gateway слушает `8080`. |
| `REQUEST_TIMEOUT` | `2s` | Общий срок обработки HTTP-запроса. Gateway передаёт дедлайн через gRPC в Ledger и SQL. |
| `HTTP_READ_TIMEOUT`, `HTTP_WRITE_TIMEOUT` | `5s`, `10s` | Таймауты чтения запроса и записи ответа Gateway. |

Длительности задаются с единицами времени, например `500ms` или `2s`.
Для ответа с кодом 504 при таймауте задайте `HTTP_WRITE_TIMEOUT` больше
`REQUEST_TIMEOUT`. При смене базы проверьте, что обе строки подключения
ведут в одну и ту же базу. В контейнере адрес `localhost` относится к самому контейнеру.

## Сборка и генерация кода

Для сборки и тестов нужен Go 1.27.5 или совместимая более новая версия.
Сгенерированные файлы входят в репозиторий. После изменения `.proto`
понадобятся `protoc` с файлом `google/protobuf/empty.proto` и два плагина Go.

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.30.2
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
make proto
make build
make test
```

Убедитесь, что каталог `go env GOBIN` входит в `PATH`. Если `GOBIN` пуст,
Go устанавливает утилиты в `bin` внутри `go env GOPATH`.
Для запуска Go-процессов вне Compose используются [Ledger/.env.example](Ledger/.env.example)
и [Gateway/.env.example](Gateway/.env.example). Скопируйте их в `.env`
в соответствующих папках, запустите БД и Redis, примените миграции.
Запустите `go -C Ledger run ./cmd/ledger` и `go -C Gateway run .` в двух терминалах.
