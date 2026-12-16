# Система аналитики личных трат

Gateway принимает HTTP-запросы на порту `8080`. Запросы регистрации и входа
он передаёт по [gRPC в Auth](proto/auth/v1/auth.proto). Auth хранит хеши
паролей bcrypt в PostgreSQL и выдаёт JWT при успешном входе.

Для бюджетов, транзакций, пакетного импорта и отчётов Gateway проверяет
JWT и передаёт его [в Ledger по gRPC](proto/ledger/v1/ledger.proto).
Ledger повторно проверяет подпись, срок действия, издателя и аудиторию.
Владельца определяет поле `sub` токена. Лимиты, расходы, отчёты и ключи Redis
раздельны для каждого пользователя.

Результаты работы - https://docs.google.com/spreadsheets/d/1Xc4D_YIPiE9w8Y9_nl2bp5WCEKpEpgEpZo8Y4gz0vAo/edit?usp=sharing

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

[Пошаговая инструкция по API для PowerShell](README_API.md) охватывает все
десять маршрутов. В ней можно выбрать локальный Gateway или Cloudflare,
создать бюджет, записать расходы, сверить итог в отчёте и скачать CSV.

Открыты `POST /api/auth/register` и `POST /api/auth/login`. Для регистрации
нужны email и пароль длиной 8–72 байта. Регистрация возвращает `201` с
полями `id` и `email`, повторный адрес даёт `409`, неверные данные при входе
дают `401`. При успешном входе Auth возвращает `access_token`, `token_type`
и `expires_in` в секундах. Когда токен истечёт, повторите вход.

### Проверка основных маршрутов с curl

Если у вас уже есть аккаунт, выполните [шаги 1–4](README_API.md) и пропустите
регистрацию. После входа запрашивайте бюджеты одной строкой
`curl.exe -i -X GET "$api/budgets" @headers`.

Для проверки с нуля выполняйте блоки по порядку в одном окне PowerShell 7.3+
из корня проекта. Первый блок каждый раз создаёт нового тестового пользователя.

```powershell
$api = 'http://localhost:8080/api'
$json = 'Content-Type: application/json'
$body = @{
    email = "demo-$([guid]::NewGuid())@example.test"
    password = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(16))
} | ConvertTo-Json -Compress
$user = $body | curl.exe -fsS -X POST "$api/auth/register" -H $json -d '@-' | ConvertFrom-Json
$login = $body | curl.exe -fsS -X POST "$api/auth/login" -H $json -d '@-' | ConvertFrom-Json
$headers = '-H', $json, '-H', "Authorization: Bearer $($login.access_token)"
```

В каждой команде `@headers` подставляет оба заголовка из массива `$headers`
(`Content-Type` и `Authorization`). Флаг `-i` показывает HTTP-статус и заголовки ответа.

Создайте бюджет и измените его лимит. Оба POST возвращают `201`. В списке
останется одна категория `Food` с лимитом 1000. Лимит относится ко всем
расходам пользователя в категории независимо от периода отчёта.

```powershell
curl.exe -i -X POST "$api/budgets" @headers -d '{"category":"Food","limit":800}'
curl.exe -i -X POST "$api/budgets" @headers -d '{"category":"Food","limit":1000}'
curl.exe -i -X GET "$api/budgets" @headers
```

Первый расход вернёт `201` и объект с ID. Второй превысит лимит и вернёт
`409`. GET должен показать только первую запись. Без бюджета категории
Ledger также отклоняет расход с кодом `409`.

```powershell
$tx = '{"category":"Food","amount":250,"description":"Lunch","date":"2026-12-14"}'
$overLimit = '{"category":"Food","amount":900,"date":"2026-12-14"}'
curl.exe -i -X POST "$api/transactions" @headers -d $tx
curl.exe -i -X POST "$api/transactions" @headers -d $overLimit
curl.exe -i -X GET "$api/transactions" @headers
```

Пакетный импорт возвращает `200` и сводку даже при частичном отказе.
Для этого массива ожидаются `accepted: 1`, `rejected: 2` и ошибки с индексами
1 и 2. Первая строка добавляет 100, вторая превышает остаток, у третьей
нулевая сумма. Внутри одной категории Ledger сохраняет порядок списаний.
Число воркеров по умолчанию равно четырём.

```powershell
$batch = '[
    {"category":"Food","amount":100,"date":"2026-12-14"},
    {"category":"Food","amount":800,"date":"2026-12-14"},
    {"category":"Food","amount":0,"date":"2026-12-14"}
]'
curl.exe -i -X POST "$api/transactions/bulk?workers=4" @headers -d $batch
```

### Отчёт и проверка кеша Redis

Обе границы периода включены. После предыдущих шагов оба запроса должны
вернуть `{"Food":350}`. Выполните их подряд за 30 секунд. У нового пользователя
сохранилось два расхода, поэтому в ключе будет `v2`. В примере используется
база Redis 0. При другом значении `REDIS_DB` замените номер после `-n`.

```powershell
$report = "$api/reports/summary?from=2026-12-01&to=2026-12-31"
$key = "user:$($user.id):report:summary:v2:2026-12-01:2026-12-31"
curl.exe -i -X GET $report @headers
curl.exe -i -X GET $report @headers
docker compose logs --since 1m ledger | Select-String 'cache=report'
docker compose exec -T redis redis-cli -n 0 TTL $key
```

При первом запросе нового пользователя в логах Ledger появится
`cache=report result=miss`. Ledger посчитает суммы в PostgreSQL и сохранит
JSON в Redis на 30 секунд. Повторный запрос даст `cache=report result=hit`.
Для списка бюджетов используйте фильтр `cache=budgets`.

| Результат чтения | Что произошло |
| --- | --- |
| `hit` | Значение найдено и успешно разобрано. |
| `miss` | Ключ отсутствует или истёк его TTL. |
| `redis_error` | Redis вернул ошибку или недоступен. |
| `decode_error` | В кеше повреждённый JSON, неверный тип данных или `null`. |
| `canceled` | Запрос отменён или истёк его таймаут при чтении кеша. |

Поле `total` показывает число чтений с таким результатом для этого типа кеша
с запуска текущей реплики Ledger. Для подсчёта по кластеру за период считайте
строки с нужными `cache` и `result` со всех реплик. Ledger записывает данные
в Redis только при `miss`. При `redis_error` или `decode_error` он возвращает
данные из PostgreSQL без попытки `SET`. При отмене запроса обработка прекращается.

Перед обновлением Ledger примените `make migrate-up`. Миграция
[00004](Ledger/migrations/00004_report_versions.sql) добавляет таблицу
`report_versions`. До первой новой траты версия пользователя равна нулю.
Каждая сохранённая трата, в том числе из пакетного импорта, увеличивает
версию в той же транзакции PostgreSQL. Отклонённые траты её не меняют.

Миграция [00005](Ledger/migrations/00005_budget_versions.sql) добавляет таблицу
`budget_versions`. Список бюджетов хранится 15 секунд по ключу
`user:<id>:budgets:all:v<версия>`. При создании или обновлении бюджета,
включая загрузку из JSON, PostgreSQL увеличивает версию списка в той же
транзакции. Версии бюджетов и отчётов независимы.

Каждый экземпляр Ledger читает версию по `user_id` перед обращением к Redis.
Запоздавший `SET` попадёт в ключ старой версии, который удалится по TTL.
Для проверки добавьте расход в декабре и сразу повторите
`curl.exe -i -X GET $report @headers`. Для проверки списка бюджетов
измените лимит категории и сразу запросите `GET /api/budgets`.

### Ошибки и выгрузка CSV

Для проверки валидации выполните два запроса. Оба возвращают `400`.

```powershell
curl.exe -i -X POST "$api/budgets" @headers -d '{"category":"Food","limit":0}'
curl.exe -i -X POST "$api/transactions" @headers -d '{'
```

При ошибке Gateway возвращает `Content-Type: application/json; charset=utf-8`
и объект с полем `error`. Для запросов выше ответы будут
`{"error":"invalid limit"}` и `{"error":"invalid json"}`. При превышении
бюджета ответ имеет код `409` и тело `{"error":"budget exceeded"}`.
Одиночные POST принимают ровно один JSON-объект. При `504` проверьте список
транзакций перед повтором. Часть пакета могла сохраниться.

`GET /api/transactions/export.csv` возвращает все транзакции владельца JWT
в порядке убывания даты и ID. Для скачивания из PowerShell выполните
следующую команду в той же сессии. Если файл уже существует, выберите другое имя.

```powershell
curl.exe -fsS -X GET "$api/transactions/export.csv" @headers -o transactions.csv
Import-Csv -Path ./transactions.csv -Encoding utf8
```

При успехе сервер отдаёт `200` и `text/csv; charset=utf-8`. Первая строка
всегда содержит `id,date,category,amount,description`, даже если расходов нет.
Разделитель колонок — запятая, суммы записаны с двумя знаками после точки.
Если категория или описание начинается с `=`, `+`, `-` или `@`, при экспорте
добавляется апостроф, чтобы редактор таблиц считал значение текстом.
Без действующего JWT сервер возвращает `401` и `{"error":"unauthorized"}`.

### Вход из Bash с curl и jq

```bash
api=http://localhost:8080/api
body='{"email":"alice@example.com","password":"example-password"}'
curl -sS -H 'Content-Type: application/json' -d "$body" "$api/auth/register"
token=$(curl -fsS -H 'Content-Type: application/json' -d "$body" "$api/auth/login" | jq -er .access_token)
curl -fsS -H "Authorization: Bearer $token" "$api/transactions"
curl -fsS -H "Authorization: Bearer $token" "$api/transactions/export.csv" -o transactions.csv
```

Заголовок `Authorization: Bearer <access_token>` нужен для GET и POST
`/api/budgets` и `/api/transactions`, для `POST /api/transactions/bulk`,
`GET /api/transactions/export.csv`
и `GET /api/reports/summary?from=2026-12-01&to=2026-12-31`.

## Временный HTTPS-адрес для Google Таблиц

После `make compose-up` можно открыть Gateway через
[Cloudflare Quick Tunnel](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/).
Все приложения и данные остаются на компьютере. Контейнер `tunnel`
пересылает HTTPS-запросы к `http://gateway:8080` внутри сети Compose.
Профиль отключён по умолчанию.

```sh
docker compose up -d tunnel
docker compose logs --tail 50 tunnel
```

В логах найдите последний адрес вида `https://<поддомен>.trycloudflare.com`.
В PowerShell его можно вывести командой
`docker compose logs --no-color tunnel | Select-String 'https://[a-z0-9-]+\.trycloudflare\.com' | Select-Object -Last 1`.
Откройте этот адрес с путём `/ping` и проверьте, что вернулся `"pong"`.
В форме входа CashApp укажите адрес без `/ping` и без `/api`.

Пока туннель запущен, любой, кто знает ссылку, может вызвать `/ping`,
регистрацию и вход. Для работы с учётом требуется JWT.
Чтобы закрыть публичный доступ и оставить сервисы запущенными локально,
выполните `docker compose stop tunnel`. При повторном запуске проверьте
новый адрес в логах и обновите его в форме входа. Команда
`make compose-down` останавливает весь стенд вместе с туннелем.

## Google Таблицы

[Шаблон CashApp](GoogleSheets/CashApp.xlsx) содержит три листа. В Google Таблицах
[Code.gs](GoogleSheets/Code.gs) добавляет меню, устанавливает триггер и вызывает
HTTP API Gateway. [Login.html](GoogleSheets/Login.html) показывает форму входа.
Gateway передаёт запросы в Auth и Ledger по gRPC. Доступ к БД из таблицы не нужен.

### Подключение

1. Запустите стенд и зарегистрируйте пользователя CashApp по инструкции выше.
   Подготовьте публичный HTTPS-адрес **только для Gateway**, например
   `https://api.example.com`. Для локального запуска можно использовать
   HTTPS-прокси или туннель к `http://127.0.0.1:8080`. Проверьте, что
   `GET https://ваш-домен/ping` отдаёт `"pong"` без переадресации и страницы входа.
   [UrlFetchApp](https://developers.google.com/apps-script/reference/url-fetch/url-fetch-app)
   выполняет запросы с серверов Google, где `localhost` не ведёт на ваш компьютер.
2. Загрузите [CashApp.xlsx](GoogleSheets/CashApp.xlsx) на Google Диск, откройте
   через Google Таблицы и выберите **Файл → Сохранить как Google Таблицы**.
   Работайте в полученной личной таблице. Файл Excel содержит только разметку.
3. Откройте **Расширения → Apps Script**. Замените содержимое `Code.gs`
   кодом из [Code.gs](GoogleSheets/Code.gs). Нажмите **+ → HTML**, назовите файл
   `Login` и вставьте [Login.html](GoogleSheets/Login.html). Сохраните проект
   и перезагрузите вкладку таблицы. Развёртывать веб-приложение не нужно.
4. Откройте **CashApp → Войти**. Перед открытием формы скрипт проверит разрешения
   Google. Для работы нужны доступ к текущей таблице, проверка email владельца,
   показ формы, запуск триггера и запросы к внешнему API. Введите проверенный адрес
   Gateway без `/api`, email и пароль **CashApp**. После входа появятся флажки.
   [Устанавливаемый триггер](https://developers.google.com/apps-script/guides/triggers/installable)
   `cashAppEdit` создаётся один раз. Вручную запускать эту функцию не нужно.

Если появляется ошибка `SpreadsheetApp.getActiveSpreadsheet`, закройте форму и
снова выберите **CashApp → Войти**. Проверьте в отдельном окне Google, разрешён
ли доступ к текущей таблице (`spreadsheets.currentonly`). Доступ ко всем
таблицам на Диске не требуется.

Используйте отдельную личную копию чистого шаблона для каждого пользователя.
Общий доступ к таблице не открывайте. Триггер работает от имени создателя,
а записанные на листах данные остаются видимыми после выхода.
Адрес, email и токен хранятся в [свойствах пользователя](https://developers.google.com/apps-script/guides/properties).
Скрипт не сохраняет пароль. `JWT_SECRET` нужен только серверным компонентам.
Пункт **CashApp → Выйти** удаляет токен и триггер.

### Как проверить

| Лист | Действие | Результат |
| --- | --- | --- |
| Бюджеты | В B7 введите `Обеды`, в C7 введите `500` и отметьте D7 | Скрипт вызывает `POST /api/budgets`. В E7 появится «Сохранено». Можно изменить лимит и повторить отправку. |
| Транзакции | В B7 укажите `2026-12-10`, в C7 — `Обеды`, в D7 — `125`, в E7 — `Суп`. Отметьте F7 | Скрипт вызывает `POST /api/transactions`. В G7 появится ID, в H7 — статус. Для следующего расхода заполните новую строку. |
| Отчёт | В B6 и C6 укажите `2026-12-10`. Отметьте D6 или выберите **CashApp → Обновить отчёт** | Скрипт запрашивает `GET /api/reports/summary?from=2026-12-10&to=2026-12-10`. На новом аккаунте в B9 и C9 появятся `Обеды` и `125`. |

Заполняйте строки с 7-й, отмечайте флажки по одному. Суммы вводите числом,
даты выбирайте в календаре или указывайте в формате `ГГГГ-ММ-ДД`.
Обе границы отчёта включены. После сохранения расхода можно сразу обновить отчёт.
При ошибке обновления старые суммы сохраняются, причину смотрите в E6.

Если истёк JWT, снова войдите и отметьте флажок. Если нет бюджета или исчерпан
лимит, задайте бюджет либо исправьте сумму. Сохранённую транзакцию скрипт
повторно не отправит, пока в G есть ID. Если связь прервалась и результат
неизвестен, сначала проверьте `GET /api/transactions`. Только убедившись, что
расход не записан, очистите предупреждение в H и повторите отправку.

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

## Тесты и покрытие

После миграций запустите `make test`. Табличные тесты в
[Ledger](Ledger/ledger_test.go) проверяют валидацию доменных моделей
и лимиты, а [HTTP-тесты Gateway](Gateway/internal/API/handlers_test.go)
запускают обработчики с тестовым gRPC-сервером. В Auth отдельных тестов пока нет.

[Тест кеша Ledger](Ledger/internal/app/cache_test.go) входит в `make test`.
Для него нужен запущенный Docker. Testcontainers поднимает отдельные PostgreSQL
и Redis, применяет миграции Goose и удаляет контейнеры после проверки.
Запустить только этот тест из корня проекта можно без Docker Compose.

```powershell
go -C Ledger test -v -count=1 -run '^TestCache$' ./internal/app
```

Тест проверяет промах и попадание в кеш отчёта, истечение TTL, изоляцию
пользователей и инвалидацию между двумя экземплярами Ledger. Он воспроизводит
запоздалую запись старого списка бюджетов и проверяет отсутствие `SET` после
ошибки чтения. При остановке Redis и при `CLIENT PAUSE` отчёт должен вернуться
из PostgreSQL в течение двух секунд.

При каждом push и pull request [GitHub Actions](.github/workflows/ci.yml)
собирает три сервиса, применяет миграции к тестовой БД, запускает `go vet`
и тесты с `-race`. В разделе Actions откройте успешный запуск и скачайте
артефакт `coverage` с файлами `cover.out` и `cover.html`.

Для общего отчёта из корня проекта создайте временный Go workspace.
В PowerShell 7.3+ используйте блок ниже. При нестандартных настройках задайте
в окружении `DATABASE_URL` и `REDIS_ADDR` с адресами на хосте. Прямой запуск
`go test` не загружает корневой `.env`. По умолчанию используются
`localhost:5432` и `localhost:6379`.

```powershell
$tmp = [IO.Directory]::CreateTempSubdirectory()
$previous = $env:GOWORK
try {
    go -C $tmp.FullName work init "$PWD/Auth" "$PWD/Gateway" "$PWD/Ledger"
    if ($LASTEXITCODE) { throw 'go work init' }
    $env:GOWORK = Join-Path $tmp.FullName 'go.work'
    go test -count=1 -covermode=atomic '-coverpkg=./Auth/...,./Gateway/...,./Ledger/...' '-coverprofile=cover.out' ./Auth/... ./Gateway/... ./Ledger/...
    if ($LASTEXITCODE) { throw 'go test' }
    go tool cover '-func=cover.out' | Select-Object -Last 1
    if ($LASTEXITCODE) { throw 'go tool cover -func' }
    go tool cover '-html=cover.out' -o cover.html
    if ($LASTEXITCODE) { throw 'go tool cover -html' }
} finally {
    $env:GOWORK = $previous
}
```

`-coverpkg` учитывает вызовы других пакетов, включая домен Ledger. Профиль
включает сгенерированный код gRPC. Файлы `cover.out` и `cover.html` остаются
в корне проекта и исключены из Git.

Для проверки самого пула воркеров запустите Ledger на хосте командой
`go -C Ledger run -race ./cmd/ledger` с настройками из следующего раздела.
Нужны `CGO_ENABLED=1` и совместимый C-компилятор. Запустите Auth и Gateway
на хосте, направьте Gateway на `localhost:50051` и повторите пример bulk
с новым пользователем. В журнале Ledger проверьте отсутствие `WARNING: DATA RACE`.
Обычные HTTP-тесты с подменой Ledger не выполняют код воркеров.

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
