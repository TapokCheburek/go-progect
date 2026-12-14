# CashApp API в PowerShell

Запустите стенд по [инструкции в README](README.md#локальный-запуск).
Откройте PowerShell 7.3+ в корне проекта и выполняйте команды в одном окне.
После входа для запроса достаточно одной строки, например
`curl.exe -i -X GET "$api/budgets" @headers`.

Для проверки с нуля используйте отдельный аккаунт. Примеры записывают данные,
а повторная отправка расхода создаёт ещё одну транзакцию.

## 1. Выберите адрес Gateway

**Локально** используйте порт из `GATEWAY_PORT`. По умолчанию это `8080`.

```powershell
$gateway = 'http://localhost:8080'
```

**Через Cloudflare** вместо локального адреса возьмите текущий HTTPS-адрес
из логов [запущенного туннеля](README.md#временный-https-адрес-для-google-таблиц).

```powershell
$match = docker compose logs --no-color tunnel |
    Select-String 'https://[a-z0-9-]+\.trycloudflare\.com' |
    Select-Object -Last 1
if (-not $match) { throw 'Проверьте запуск туннеля и повторите команду.' }
$gateway = $match.Matches[0].Value
$gateway
```

После перезапуска туннеля проверьте адрес заново. В Google Таблицах при
входе укажите значение `$gateway` без `/api`. Для команд ниже путь добавится
на следующем шаге.

## 2. Проверьте подключение

```powershell
$api = "$gateway/api"
$json = 'Content-Type: application/json'
curl.exe -i -X GET "$gateway/ping"
```

Ожидается `200` и `"pong"`. Флаг `-i` показывает статус и заголовки ответа.
Перед входом убедитесь, что адрес принадлежит вашему Gateway.

## 3. Введите данные аккаунта

В поле имени пользователя укажите email. Для нового аккаунта придумайте
пароль длиной от 8 до 72 байт. В UTF-8 одна кириллическая буква занимает два байта.

```powershell
$credentials = Get-Credential -Message 'Введите email и пароль CashApp'
$body = @{
    email = $credentials.UserName
    password = $credentials.GetNetworkCredential().Password
} | ConvertTo-Json -Compress
```

### Регистрация только для нового аккаунта

Если аккаунт уже есть, пропустите этот блок и перейдите ко входу.

```powershell
$body | curl.exe -i -X POST "$api/auth/register" -H $json -d '@-'
```

При успешной регистрации сервер вернёт `201`, идентификатор и email.
Если получили `409`, этот email уже зарегистрирован.

## 4. Войдите и сохраните JWT

```powershell
$headers = $null
$login = $body | curl.exe -fsS -X POST "$api/auth/login" -H $json -d '@-' | ConvertFrom-Json
Remove-Variable credentials, body
if (-not $login.access_token) { throw 'Не удалось войти. Проверьте email и пароль.' }
$headers = '-H', $json, '-H', "Authorization: Bearer $($login.access_token)"
$login.expires_in
Remove-Variable login
```

В командах регистрации и входа `-d '@-'` читает JSON из конвейера PowerShell.
При входе опускаем `-i`, чтобы `ConvertFrom-Json` получил только тело ответа.

PowerShell хранит оба заголовка в массиве `$headers`. В команде `@headers`
подставляет их как аргументы `-H`. Вручную копировать JWT не нужно.
Не публикуйте `$headers`. По умолчанию токен действует `900` секунд
(15 минут). Когда он истечёт, повторите шаги 3 и 4 без регистрации.

## 5. Создайте бюджет и получите список бюджетов

```powershell
curl.exe -i -X POST "$api/budgets" @headers -d '{"category":"Обеды","limit":5000}'
curl.exe -i -X GET "$api/budgets" @headers
```

Повторный POST для категории «Обеды» обновляет её лимит. Список бюджетов
возвращается как объект, где ключом служит название категории.

## 6. Добавьте расход и проверьте список транзакций

```powershell
$tx = '{"amount":350,"category":"Обеды","description":"Бизнес-ланч","date":"2026-12-14"}'
curl.exe -i -X POST "$api/transactions" @headers -d $tx
curl.exe -i -X GET "$api/transactions" @headers
```

В ответе на POST будет созданная транзакция с полем `id`. В списке
найдите запись с тем же `id`. Категория должна совпадать с категорией бюджета.

## 7. Отправьте несколько расходов за один запрос

```powershell
$batch = '[
    {"amount":200,"category":"Обеды","date":"2026-12-14"},
    {"amount":300,"category":"Обеды","date":"2026-12-14"}
]'
curl.exe -i -X POST "$api/transactions/bulk?workers=4" @headers -d $batch
```

Ожидаемый результат для нового аккаунта после предыдущих шагов

```json
{"accepted":2,"rejected":0,"errors":[]}
```

При частичном отказе сервер тоже возвращает `200`. Проверьте `rejected`
и `errors`. Поле `index` указывает позицию в исходном массиве, начиная с нуля.
Повторно отправляйте только исправленные отклонённые записи. Параметр
`workers` можно опустить, по умолчанию Ledger использует до четырёх воркеров.

## 8. Получите отчёт за период

```powershell
curl.exe -i -X GET "$api/reports/summary?from=2026-12-01&to=2026-12-31" @headers
```

Обе даты входят в период. Для нового аккаунта сумма по категории «Обеды»
составит **850** (350 + 200 + 300). Если запрашивали тот же период до записи
расходов, подождите до 30 секунд и обновите отчёт. Ledger кеширует результат.

## 9. Скачайте транзакции в CSV

Здесь опустите `-i`, чтобы HTTP-заголовки не попали в CSV. Укажите свободное
имя файла, чтобы сохранить предыдущие выгрузки.

```powershell
curl.exe -fsS -X GET "$api/transactions/export.csv" @headers -o transactions.csv
Import-Csv -Path ./transactions.csv -Encoding utf8
```

Файл содержит расходы текущего пользователя за всё время. Порядок совпадает
с `GET /api/transactions`. Даже для пустого списка сервер возвращает строку
заголовков `id,date,category,amount,description`. В Excel при импорте
выберите UTF-8 и запятую в качестве разделителя.

## Справочник маршрутов

| Метод | Путь | JWT | Успех |
| --- | --- | --- | --- |
| GET | `/ping` | Нет | 200 |
| POST | `/api/auth/register` | Нет | 201 |
| POST | `/api/auth/login` | Нет | 200 |
| POST | `/api/budgets` | Да | 201 |
| GET | `/api/budgets` | Да | 200 |
| POST | `/api/transactions` | Да | 201 |
| GET | `/api/transactions` | Да | 200 |
| GET | `/api/transactions/export.csv` | Да | 200, CSV |
| POST | `/api/transactions/bulk?workers=4` | Да | 200 |
| GET | `/api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` | Да | 200 |

## Если запрос не прошёл

Gateway возвращает ошибку в JSON с полем `error`, в том числе при запросе
CSV. Например, при превышении бюджета сервер вернёт `409` и
`{"error":"budget exceeded"}`. Ошибки отдельных строк bulk остаются в массиве
`errors` успешного ответа со сводкой.

| Код | Что проверить |
| --- | --- |
| 400 | Формат JSON, даты, заполненность категории, положительную сумму или лимит. |
| 401 | При входе проверьте email и пароль. Для защищённого маршрута проверьте `@headers` и срок JWT. |
| 404 | Проверьте путь и префикс `/api`. |
| 405 | Проверьте метод запроса по справочнику. |
| 409 | При регистрации адрес занят. Для транзакции отсутствует бюджет категории или превышен его лимит. |
| 500 | Посмотрите логи сервисов командой `docker compose logs --tail 50 gateway auth ledger`. |
| 504 | Время ожидания истекло. Перед повторной отправкой расхода проверьте список транзакций, чтобы избежать дублей. |
