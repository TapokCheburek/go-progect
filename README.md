# Система аналитики личных трат

Gateway принимает HTTP-запросы на порту `8080`. Запросы регистрации и входа
он передаёт по [gRPC в Auth](proto/auth/v1/auth.proto). Auth хранит хеши
паролей bcrypt в PostgreSQL и выдаёт JWT при успешном входе.

Для бюджетов, транзакций, пакетного импорта и отчётов Gateway проверяет
JWT и передаёт его [в Ledger по gRPC](proto/ledger/v1/ledger.proto).
Ledger повторно проверяет подпись, срок действия, издателя и аудиторию.
Владельца определяет поле `sub` токена. Лимиты, расходы, отчёты и ключи Redis
раздельны для каждого пользователя. Передавать `user_id` в запросе не нужно.

## Локальный запуск

Понадобятся Docker с Compose v2, GNU Make и Goose v3. Работайте из корня
проекта. При первом запуске скопируйте `.env.example` в `.env` командой
`cp .env.example .env` или `Copy-Item .env.example .env` в PowerShell.
Сохраните существующий `.env`, если он уже есть, и добавьте недостающие поля.

Заполните `JWT_SECRET` в `.env` случайным ключом. Получить ключ можно командой
`openssl rand -hex 32` или в PowerShell 7.2+ командой
`[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))`.
Compose передаёт один ключ трём сервисам. При смене ключа войдите заново.
Не публикуйте `.env`, пароли и токены.

```sh
make migrate-up          # дождаться PostgreSQL и применить миграции
make compose-up          # запустить db, redis, auth, ledger и gateway

curl http://localhost:8080/ping
curl -i http://localhost:8080/api/transactions
```

В PowerShell используйте `curl.exe`. Открытый `GET /ping` вернёт `200 "pong"`.
Запрос транзакций без JWT вернёт `401` и `{"error":"unauthorized"}`.
Порты хоста привязаны к `127.0.0.1`. Стенд рассчитан на локальный запуск.

При переходе с версии без авторизации сначала остановите старые процессы
Gateway и Ledger. Миграция [Ledger](Ledger/migrations/00003_user_ownership.sql)
сохраняет прежние записи с пустым `user_id`. Они не видны пользователям,
пока владелец не установлен отдельно. [Auth](Auth/migrations) использует
схему `auth` и отдельную таблицу версий Goose `auth_goose_db_version`.

## Регистрация, вход и запрос с JWT

Открыты `POST /api/auth/register` и `POST /api/auth/login`. Для регистрации
нужны email и пароль длиной 8–72 байта. Регистрация возвращает `201` с
полями `id` и `email`, повторный адрес даёт `409`, неверные данные при входе
дают `401`. При успешном входе Auth возвращает `access_token`, `token_type`
и `expires_in` в секундах. Когда токен истечёт, повторите вход.

Пример для PowerShell 7. Замените данные на свои и выполните регистрацию один раз.

```powershell
$api = 'http://localhost:8080/api'
$body = @{ email = 'alice@example.com'; password = 'example-password' } | ConvertTo-Json
Invoke-RestMethod -Uri "$api/auth/register" -Method Post -ContentType 'application/json' -Body $body
$login = Invoke-RestMethod -Uri "$api/auth/login" -Method Post -ContentType 'application/json' -Body $body
$headers = @{ Authorization = "Bearer $($login.access_token)" }
Invoke-RestMethod -Uri "$api/budgets" -Headers $headers -Method Post -ContentType 'application/json' -Body '{"category":"Еда","limit":1000}'
Invoke-RestMethod -Uri "$api/budgets" -Headers $headers
```

Пример для Bash с `curl` и `jq`.

```bash
api=http://localhost:8080/api
body='{"email":"alice@example.com","password":"example-password"}'
curl -sS -H 'Content-Type: application/json' -d "$body" "$api/auth/register"
token=$(curl -fsS -H 'Content-Type: application/json' -d "$body" "$api/auth/login" | jq -er .access_token)
curl -fsS -H "Authorization: Bearer $token" "$api/transactions"
```

Заголовок `Authorization: Bearer <access_token>` нужен для GET и POST
`/api/budgets` и `/api/transactions`, для `POST /api/transactions/bulk`
и `GET /api/reports/summary?from=2026-12-01&to=2026-12-31`.

## Команды

| Команда | Действие |
| --- | --- |
| `make build` | Собирает `bin/auth`, `bin/gateway` и `bin/ledger`. На Windows добавляется расширение `.exe`. |
| `make test` | Выполняет `go test ./...` в трёх модулях. Тестам Ledger нужна БД после миграций. |
| `make migrate-up` | При `USE_COMPOSE_DB=1` запускает PostgreSQL и ждёт готовности. Применяет миграции Ledger и Auth через Goose с `DATABASE_URL`. |
| `make migrate-down` | Откатывает одну миграцию Ledger. При наличии личных записей откат к общей таблице заблокирован. |
| `make migrate-down SERVICE=Auth` | Откатывает миграцию Auth. Откат первой миграции удаляет таблицу пользователей. |
| `make compose-up` | Собирает образы, запускает стенд в фоне и ждёт готовности контейнеров. |
| `make compose-down` | Останавливает и удаляет контейнеры стенда. Именованные тома сохраняются. |
| `make logs` | Показывает логи Gateway, Auth, Ledger и PostgreSQL. Для выхода нажмите Ctrl+C. |
| `make proto` | Обновляет Go-код обоих gRPC-контрактов в сервисах и Gateway. |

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
| `AUTH_DATABASE_URL` | Та же БД на `db:5432` | Compose передаёт эту строку контейнеру Auth как `DATABASE_URL`. |
| `AUTH_GRPC_PORT`, `AUTH_ADDR` | `50052`, `auth:50052` | Внутренний порт Auth и его адрес для Gateway в Compose. |
| `JWT_SECRET` | Обязателен | Секрет подписи HS256, минимум 32 байта. |
| `JWT_ISSUER`, `JWT_AUDIENCE` | `auth`, `gateway` | Ожидаемые значения `iss` и `aud` при проверке JWT. |
| `JWT_TTL` | `15m` | Срок действия токена, задаётся для Auth. |
| `REDIS_PORT`, `REDIS_DB` | `6379`, `0` | Порт Redis на хосте и номер базы. Внутри Compose используется `redis:6379`. |
| `GRPC_PORT` | `50051` | Внутренний порт Ledger. На хост не публикуется. |
| `LEDGER_ADDR` | `ledger:50051` | Адрес Ledger для Gateway в Compose. При запуске обоих процессов на хосте используйте `localhost:50051`. |
| `GATEWAY_PORT` | `8080` | Внешний порт HTTP. Внутри контейнера Gateway слушает `8080`. |
| `REQUEST_TIMEOUT` | `2s` | Общий срок обработки HTTP-запроса. Gateway передаёт дедлайн через gRPC в Ledger и SQL. |
| `HTTP_READ_TIMEOUT`, `HTTP_WRITE_TIMEOUT` | `5s`, `10s` | Таймауты чтения запроса и записи ответа Gateway. |

Длительности задаются с единицами времени, например `500ms` или `2s`.
Для ответа с кодом 504 при таймауте задайте `HTTP_WRITE_TIMEOUT` больше
`REQUEST_TIMEOUT`. При смене базы проверьте, что все строки подключения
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
Для запуска Go-процессов вне Compose скопируйте [Auth/.env.example](Auth/.env.example),
[Ledger/.env.example](Ledger/.env.example) и [Gateway/.env.example](Gateway/.env.example)
в `.env` в соответствующих папках. Укажите одинаковые `JWT_SECRET`, `JWT_ISSUER`
и `JWT_AUDIENCE` в окружении трёх процессов. Адреса для Gateway на хосте
равны `localhost:50052` для Auth и `localhost:50051` для Ledger.
Запустите PostgreSQL и Redis командой `docker compose up -d db redis`,
выполните `make migrate-up`. В отдельных терминалах запустите
`go -C Auth run ./cmd/auth`, `go -C Ledger run ./cmd/ledger` и `go -C Gateway run .`.
