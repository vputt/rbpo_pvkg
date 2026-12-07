# Сервис «Найденные вещи»

Серверное приложение для учёта найденных вещей и обработки обращений за их получением.

## Документация проекта

Вся проектная документация формируется по мере прохождения этапов:

- [Паспорт проекта (PROJECT.md)](https://github.com/vputt/rbpo_pvkg/blob/main/PROJECT.md) - границы продукта, пользователи, сценарии и архитектура.
- [Требования безопасности (SECURITY_REQUIREMENTS.md)](https://github.com/vputt/rbpo_pvkg/blob/main/SECURITY_REQUIREMENTS.md) - защитные свойства и критерии приёмки.
- [Модель угроз (THREAT-MODEL.md)](https://github.com/vputt/rbpo_pvkg/blob/main/THREAT-MODEL.md) - потоки данных, границы доверия, угрозы и приоритеты.
- [Проектные решения безопасности (DESIGN-CASE.md)](https://github.com/vputt/rbpo_pvkg/blob/main/DESIGN-CASE.md) - выбранные способы защиты и планы проверок.
- [Обзор концепции безопасности (SECURITY-OVERVIEW.md)](SECURITY-OVERVIEW.md) - сценарии, граница доверия и связи угроз, требований и решений на одной странице.
- [Вклад участников (CONTRIBUTIONS.md)](https://github.com/vputt/rbpo_pvkg/blob/main/CONTRIBUTIONS.md) - конкретные результаты M1 и M2.
- [Декларация использования ИИ (AI_USAGE.md)](https://github.com/vputt/rbpo_pvkg/blob/main/AI_USAGE.md)
- [Реестр находок и решений (FINDINGS.md)](FINDINGS.md) - разбор сигналов анализаторов, принятые решения и состояние исправлений.

## Запуск

Нужен Go 1.26 или новее. Окружения участников:

| Участник | Окружение |
| --- | --- |
| M1 | Go 1.27.0, macOS 15.6 (darwin/arm64) |
| M2 | Go 1.26.4, Windows (amd64) |

HTTP API использует стандартный пакет net/http, подключение к PostgreSQL - `pgx/v5`, миграции - `golang-migrate`.

### Стенд Docker Compose

Основной способ локального запуска поднимает PostgreSQL, применяет миграции, создаёт учебные записи и запускает приложение одной командой. Нужны Docker Desktop и Docker Compose.

Один раз создать локальный файл настроек и заполнить в нём `POSTGRES_PASSWORD`, `PVKG_SEED_USER_PASSWORD` и `PVKG_SEED_STAFF_PASSWORD`. Пароли учебных записей должны различаться и содержать не менее 12 байт.

macOS и Linux (zsh, bash):

```sh
cp .env.example .env
```

Windows (PowerShell):

```powershell
Copy-Item .env.example .env
```

Перед запуском передать сборке текущий хеш и поднять стенд.

macOS и Linux (zsh, bash):

```sh
export PVKG_COMMIT=$(git rev-parse --short HEAD)
export PVKG_VERSION=dev
docker compose up --build
```

Windows (PowerShell):

```powershell
$env:PVKG_COMMIT = git rev-parse --short HEAD
$env:PVKG_VERSION = "dev"
docker compose up --build
```

Хеш и версию сервер печатает при запуске, поэтому по журналу стенда видно, какая версия поднята.

После готовности стенда:

macOS и Linux (zsh, bash):

```sh
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
curl -s -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"login":"demo-user","password":"пароль из .env"}'
```

Windows (PowerShell):

```powershell
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod http://localhost:8080/ready
Invoke-RestMethod -Method Post http://localhost:8080/api/auth/login -ContentType "application/json" -Body '{"login":"demo-user","password":"пароль из .env"}'
```

Повторный запуск использует тот же том PostgreSQL. Остановить контейнеры можно через Ctrl+C или `docker compose down`. Удалить контейнеры вместе с данными:

```powershell
docker compose down -v
```

Образ собирается отдельно командой:

```powershell
docker build --build-arg VERSION=dev --build-arg COMMIT=$(git rev-parse --short HEAD) -t pvkg:dev .
```

В образ входят статические бинарники сервера и создания учебных записей. Процессы работают от непривилегированного пользователя `pvkg`; версия и хеш коммита выводятся при запуске сервера.

Runtime-образ использует `alpine:3.24.4`. Сборка и проверка состава образа описаны в [результатах Trivy](docs/checks/image/README.md).

### Переменные окружения

Настройки читаются только из окружения; их значений в коде нет. Пример полного набора - [.env.example](.env.example). Локальный файл `.env` в репозиторий не попадает (см. [.gitignore](.gitignore)). Docker Compose читает `.env` при запуске, а при ручном запуске переменные нужно экспортировать в окружение.

| Переменная | Обязательна | По умолчанию | Назначение |
| --- | --- | --- | --- |
| `PVKG_ADDR` | нет | `localhost:8080` | адрес, на котором слушает HTTP API; в контейнере `0.0.0.0:8080` |
| `PVKG_DB_DSN` | **да** | - | строка подключения к PostgreSQL |
| `PVKG_SESSION_TTL` | нет | `8h` | срок жизни серверной сессии (D-01) |
| `PVKG_LOGIN_MAX_FAILS` | нет | `5` | неудачных попыток входа до блокировки (SR-09) |
| `PVKG_LOGIN_LOCK_FOR` | нет | `15m` | срок блокировки после превышения порога (SR-09) |

Длительности записываются как `8h`, `30m`, `15m30s`. Переменная, заданная пустой строкой, считается незаданной и получает значение по умолчанию.

Без `PVKG_DB_DSN` сервер не запускается и сообщает, какой переменной не хватает:

```
настройки приложения: не задана обязательная переменная окружения PVKG_DB_DSN - строка подключения к PostgreSQL; пример набора настроек в .env.example
```

Сервер создаёт пул подключений из `PVKG_DB_DSN`. Недоступность базы не мешает запуску процесса: её состояние показывает `GET /ready`.

### Ручной запуск PostgreSQL и миграций

Для запуска приложения без Compose базу можно поднять отдельным контейнером:

```powershell
docker run --name pvkg-postgres -e POSTGRES_USER=pvkg -e POSTGRES_PASSWORD=pvkg_local_password -e POSTGRES_DB=pvkg -p 55432:5432 -d postgres:17-alpine
docker exec pvkg-postgres pg_isready -U pvkg -d pvkg
```

Применение миграций из корня репозитория:

```powershell
docker run --rm --add-host=host.docker.internal:host-gateway -v "${PWD}/migrations:/migrations:ro" migrate/migrate:v4.20.1 -path=/migrations -database "postgres://pvkg:pvkg_local_password@host.docker.internal:55432/pvkg?sslmode=disable" up
```

Для интеграционных тестов один раз создать отдельную базу:

```powershell
docker exec pvkg-postgres createdb -U pvkg pvkg_test
$env:PVKG_TEST_DSN = "postgres://pvkg:pvkg_local_password@localhost:55432/pvkg_test?sslmode=disable"
go test -tags=integration ./...
```

Интеграционный тест откатывает и повторно применяет миграции в `pvkg_test`, поэтому `PVKG_TEST_DSN` нельзя направлять на рабочую базу.

#### Своя установка PostgreSQL, без Docker

Если PostgreSQL установлена локально, Docker для запуска и тестов не нужен. Миграции применяет `golang-migrate`: он уже есть среди зависимостей проекта, поэтому отдельно устанавливать его не требуется. Утилиты `createdb` и `psql` должны быть в `PATH` - в Postgres.app они лежат в `/Applications/Postgres.app/Contents/Versions/latest/bin`:

```sh
createdb pvkg
go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate \
  -path=migrations \
  -database "postgres://$USER@localhost:5432/pvkg?sslmode=disable" up
```

Ожидаемый вывод - одна строка вида `1/u initial_schema (11ms)`; в базе появляются таблицы `users`, `sessions`, `items`, `claims`, `issuances` и служебная `schema_migrations`.

Отдельная база для интеграционных тестов и их запуск:

```sh
createdb pvkg_test
export PVKG_TEST_DSN="postgres://$USER@localhost:5432/pvkg_test?sslmode=disable"
go test -count=1 -tags=integration ./...
```

Тесты сами откатывают и применяют миграции в этой базе, поэтому отдельно готовить её схему не нужно.

### Учебные записи

Пользователи не регистрируются через API: учебные записи создаёт команда `cmd/seed-users`. Пароль она хеширует `bcrypt` со стоимостью 12 (решение D-04), поэтому в таблицу `users` попадает только хеш.

| Логин по умолчанию | Роль | Переменная логина | Переменная пароля |
| --- | --- | --- | --- |
| `demo-user` | `user` - Пользователь | `PVKG_SEED_USER_LOGIN` | `PVKG_SEED_USER_PASSWORD` |
| `demo-staff` | `staff` - Сотрудник | `PVKG_SEED_STAFF_LOGIN` | `PVKG_SEED_STAFF_PASSWORD` |

Пароли задаются только через окружение: значений по умолчанию у них нет, а в `.env.example` оставлены пустые поля. Команда требует пароль не короче 12 байт и разные пароли у двух записей; `bcrypt` учитывает только первые 72 байта.

Нужны `PVKG_DB_DSN` и применённые миграции.

macOS и Linux (zsh, bash):

```sh
export PVKG_SEED_USER_PASSWORD='...'
export PVKG_SEED_STAFF_PASSWORD='...'
go run ./cmd/seed-users
```

Windows (PowerShell):

```powershell
$env:PVKG_SEED_USER_PASSWORD = "..."
$env:PVKG_SEED_STAFF_PASSWORD = "..."
go run ./cmd/seed-users
```

Вывод - по строке на запись:

```text
создана запись demo-user, роль user, id 1
создана запись demo-staff, роль staff, id 2
```

Повторный запуск безопасен и пароль существующей записи не меняет:

```text
запись demo-user уже существует, пароль не изменён
```

Чтобы выдать записи новый пароль, удалите её из таблицы `users` и запустите команду снова.

### Ручной запуск сервера

macOS и Linux (zsh, bash):

```sh
cp .env.example .env        # один раз, затем подставить локальные значения
set -a; source .env; set +a
go run ./cmd/server
```

`PVKG_DB_DSN` в `.env.example` указывает на базу стенда (`localhost:55432`, пользователь `pvkg`). При запуске вне стенда его нужно заменить на свою строку подключения, иначе процесс поднимется, но `/ready` ответит `503`, а вход - `500`.

Windows (PowerShell):

```powershell
$env:PVKG_ADDR = "localhost:8080"
$env:PVKG_DB_DSN = "postgres://pvkg:pvkg_local_password@localhost:55432/pvkg?sslmode=disable"
go run ./cmd/server
```

Сервер слушает адрес из `PVKG_ADDR`. Остановка - Ctrl+C.

В другом терминале:

```sh
curl -i http://localhost:8080/health
```

```powershell
Invoke-RestMethod http://localhost:8080/health
```

Ожидаемый ответ - HTTP 200 и `{"status":"ok"}`.

Проверка готовности приложения и базы:

```powershell
Invoke-RestMethod http://localhost:8080/ready
```

При доступной базе ответ - HTTP 200 и `{"status":"ready"}`. При недоступной базе `/ready` возвращает HTTP 503 и `{"status":"unavailable"}`, а `/health` продолжает отвечать HTTP 200. Ответ готовности не содержит строку подключения и ошибку драйвера.

### Вход и токен сессии

Вход обменивает логин и пароль учебной записи на токен сессии.

macOS и Linux:

```sh
curl -s -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"login":"demo-user","password":"..."}'
```

Windows (PowerShell):

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/api/auth/login -ContentType "application/json" -Body '{"login":"demo-user","password":"..."}'
```

Ответ - HTTP 200, токен и срок его действия:

```json
{"token":"IQ8Wd...","expires_at":"2026-11-25T06:02:46.548922+03:00"}
```

Токен - 32 случайных байта в записи base64url, 43 символа. В базе его нет: в `sessions` попадают только SHA-256 токена, `user_id` и `expires_at`, равный времени входа плюс `PVKG_SESSION_TTL` (по умолчанию 8 часов). Срок отсчитывает сервер базы данных, а не приложение.

Клиент передаёт токен заголовком `Authorization: Bearer <токен>`. Проверка сессии реализована: сервер считает SHA-256 переданного токена, находит неистёкшую сессию и одним запросом берёт идентификатор пользователя и **актуальную роль** из базы, поэтому смена роли в базе действует уже на следующем запросе. Отсутствующий, неразбираемый, неизвестный и истёкший токен дают `401` с телом `{"error":{"code":"unauthorized","message":"требуется действующий токен сессии"}}`. Поля `user_id` и `role`, переданные в запросе, личность не меняют. Этой проверкой закрыты маршруты находок и обращений.

Отказы:

| Случай | Код | Тело ответа |
| --- | --- | --- |
| неверный пароль | `401` | `{"error":{"code":"invalid_credentials","message":"неверный логин или пароль"}}` |
| неизвестный логин | `401` | то же тело, что и при неверном пароле |
| неизвестное поле в теле или неразбираемый JSON | `400` | `{"error":{"code":"invalid_request","message":"тело запроса не разобрано: ожидаются только поля login и password"}}` |
| запись заблокирована после неудачных попыток | `429` | `{"error":{"code":"too_many_attempts","message":"слишком много неудачных попыток входа, попробуйте позже"}}` |

Неизвестный логин и неверный пароль отвечают одинаково и занимают одинаковое время: для неизвестного логина сервер сравнивает пароль с заготовленным хешем-заглушкой, иначе быстрый ответ сам сообщал бы, что такой записи нет.

После `PVKG_LOGIN_MAX_FAILS` неудачных попыток подряд (по умолчанию 5) запись блокируется на `PVKG_LOGIN_LOCK_FOR` (по умолчанию 15 минут). Пока блокировка действует, вход отвечает `429` **до** проверки пароля - в том числе на верный пароль, и токен не выдаётся. Попытки во время блокировки её не продлевают. Когда срок истекает, счётчик обнуляется и у записи снова полный набор попыток; удачный вход тоже обнуляет счётчик. На учебном стенде блокировку можно снять досрочно:

```sql
UPDATE users SET failed_login_count = 0, locked_until = NULL WHERE login = 'demo-user';
```

### Регистрация находки

Карточку находки создаёт только сотрудник. Запрос требует действующего токена сессии, роль берётся из базы при каждом запросе, а состояние и автора назначает сервер: в теле их передать нельзя.

macOS и Linux:

```sh
curl -i -X POST http://localhost:8080/api/items \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"category":"телефон","public_description":"чёрный смартфон в силиконовом чехле","found_place":"читальный зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114"}'
```

Windows (PowerShell):

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/api/items -Headers @{ Authorization = "Bearer $token" } -ContentType "application/json" -Body '{"category":"телефон","public_description":"чёрный смартфон в силиконовом чехле","found_place":"читальный зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114"}'
```

Ответ - HTTP 201 и полная карточка: сотруднику возвращаются и `storage_location`, и `private_marks`.

```json
{"item_id":1,"category":"телефон","public_description":"чёрный смартфон в силиконовом чехле","found_place":"читальный зал","found_at":"2026-12-01T10:30:00Z","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114","status":"available","created_by":2,"created_at":"2026-12-01T13:10:52.418Z"}
```

Отказы:

| Случай | Код | Тело ответа |
| --- | --- | --- |
| нет действующего токена | `401` | `{"error":{"code":"unauthorized","message":"требуется действующий токен сессии"}}` |
| роль не `staff` | `403` | `{"error":{"code":"forbidden","message":"операция доступна только сотруднику"}}` |
| неизвестное поле в теле, в том числе `status`, `created_by` или `item_id` | `400` | `{"error":{"code":"invalid_request","message":"тело запроса не разобрано: ожидаются только поля category, public_description, found_place, found_at, storage_location, private_marks"}}` |
| пустое обязательное поле или время обнаружения в будущем | `400` | `{"error":{"code":"invalid_request","message":"находка заполнена неверно: <причина>"}}` |

Роль проверяется **до** разбора тела: обычный пользователь получает `403` и на корректном запросе, и на неразбираемом, то есть форму служебного запроса по ответам не восстановить.

### Каталог и карточка находки

Состав ответа зависит от роли, которую сервер берёт из сессии. Обычный пользователь видит только находки в состоянии `available` и только открытые поля. Сотрудник видит все находки целиком.

macOS и Linux:

```sh
curl -s http://localhost:8080/api/items -H "Authorization: Bearer $TOKEN"
curl -s http://localhost:8080/api/items/1 -H "Authorization: Bearer $TOKEN"
```

Windows (PowerShell):

```powershell
Invoke-RestMethod http://localhost:8080/api/items -Headers @{ Authorization = "Bearer $token" }
Invoke-RestMethod http://localhost:8080/api/items/1 -Headers @{ Authorization = "Bearer $token" }
```

Ответ обычному пользователю - ни `storage_location`, ни `private_marks`, ни `created_by`:

```json
[{"item_id":1,"category":"телефон","public_description":"чёрный смартфон в силиконовом чехле","found_place":"читальный зал","found_at":"2026-12-01T13:30:00+03:00","status":"available"}]
```

Ответ сотруднику на тот же запрос - полные карточки, включая зарезервированные:

```json
[{"item_id":1,"category":"телефон","public_description":"чёрный смартфон в силиконовом чехле","found_place":"читальный зал","found_at":"2026-12-01T13:30:00+03:00","storage_location":"сейф 7, полка 3","private_marks":"гравировка ВМ-114","status":"available","created_by":2,"created_at":"2026-12-01T22:57:15.943385+03:00"},{"item_id":2,"category":"зонт","public_description":"синий зонт-автомат","found_place":"гардероб","found_at":"2026-12-01T12:00:00+03:00","storage_location":"сейф 7, полка 4","private_marks":"трещина на ручке","status":"reserved","created_by":2,"created_at":"2026-12-01T22:57:15.961371+03:00"}]
```

Закрытые сведения ограничены на двух уровнях: публичный запрос не выбирает колонки `storage_location` и `private_marks` вовсе, и публичная структура ответа их не содержит. Снятие любого одного уровня видно в тестах.

Отказы:

| Случай | Код | Тело ответа |
| --- | --- | --- |
| нет действующего токена | `401` | `{"error":{"code":"unauthorized","message":"требуется действующий токен сессии"}}` |
| находки нет, идентификатор не число или находка недоступна этой роли | `404` | `{"error":{"code":"not_found","message":"находка не найдена"}}` |

Пустой каталог отдаётся как `[]`. Карточка находки, недоступной роли, и несуществующая находка отвечают одинаково, поэтому по ответу нельзя установить, существует ли запись: пользователь, запросивший зарезервированную находку, получает `404`.

### Подача и просмотр обращений

Пользователь подаёт обращение только на доступную находку. Автор берётся из сессии, состояние `pending` назначает сервер:

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/api/claims -Headers @{ Authorization = "Bearer $token" } -ContentType "application/json" -Body '{"item_id":1,"ownership_marks":"царапина на корпусе","loss_circumstances":"оставил в читальном зале"}'
```

В теле принимаются только `item_id`, `ownership_marks` и `loss_circumstances`. Служебное или неизвестное поле даёт `400` без создания записи. Недоступная находка и повторное обращение того же пользователя дают `409`.

```powershell
Invoke-RestMethod http://localhost:8080/api/claims -Headers @{ Authorization = "Bearer $token" }
Invoke-RestMethod http://localhost:8080/api/claims/1 -Headers @{ Authorization = "Bearer $token" }
```

Обычный пользователь получает только свои обращения; чужое и отсутствующее отвечают одинаково `404`. Во вложенной находке нет `storage_location` и `private_marks`. Сотрудник видит все обращения и может отфильтровать список: `GET /api/claims?item_id=1`.

### Решение по обращению и выдача

Только сотрудник может одобрить, отклонить обращение или подтвердить выдачу:

```text
POST /api/claims/{id}/approve
POST /api/claims/{id}/reject
POST /api/claims/{id}/issue
```

Одобрение допустимо для обращения `pending` на доступную находку: обращение становится `approved`, находка - `reserved`. Отклонение переводит `pending` в `rejected`, не меняя находку. Выдача допустима только по одобренному обращению зарезервированной находки; после неё находка становится `issued`, выбранное обращение - `completed`, остальные незавершённые обращения - `rejected`. Недопустимый или повторный переход возвращает `409` без частичных изменений.

## Текущий объём

Это ранний минимальный прототип, подготовленный для первого запуска проекта. В дальнейшем он будет дополняться основными сценариями и защитными механизмами.

Сейчас реализованы сервер, `/health`, `/ready`, пул подключений PostgreSQL и начальная схема БД. Доменные сущности - находка, обращение, выдача и пользователь ([internal/domain](internal/domain)); json-тегов в них нет, состав ответа задают отдельные контракты. Находки хранятся в PostgreSQL: [postgres.ItemStore](internal/storage/postgres/items.go) вставляет карточку и возвращает присвоенный идентификатор, состояние и время создания, читает карточку по идентификатору и отдаёт каталог, перечисляя колонки явно. Хранилище в памяти удалено вместе с переходом на PostgreSQL; его код остаётся в истории на версии [203776c](https://github.com/vputt/rbpo_pvkg/blob/203776c/internal/storage/memory/items.go).

Настройки запуска читаются из окружения пакетом [config](internal/config/config.go): адрес API уже используется сервером, остальные значения (срок сессии, порог и срок блокировки входа) пока только читаются и будут задействованы вместе с базой и входом.

Пароли учебных записей хранятся только хешем `bcrypt` со стоимостью 12: хеширование и проверка - [service.Users](internal/service/users.go), чтение записи, счётчик неудачных попыток и срок блокировки - [postgres.UserStore](internal/storage/postgres/users.go), создание записей - [cmd/seed-users](cmd/seed-users/main.go). Критерий SR-09 закрыт целиком: вторую его часть - счётчик неудачных попыток, блокировку записи и ответ `429` - выполняет вход, который читает запись под блокировкой строки и обновляет счётчик в одной транзакции ([internal/storage/postgres/transaction.go](internal/storage/postgres/transaction.go)).

Критерий SR-07 закрыт: личность запроса даёт только проверка сессии - [middleware](internal/httpapi/middleware.go), [чтение сессии с ролью](internal/storage/postgres/sessions.go), [доступ к личности из контекста](internal/httpapi/identity.go). Защищённые маршруты закрывает роутер, а не обработчики: без переданной проверки сессии такой маршрут не регистрируется.

Контракты запросов и ответов описаны отдельно от домена по решению D-02: пакет [dto](internal/httpapi/dto/dto.go) задаёт состав каждого запроса и ответа явным списком полей, преобразования домена в ответы собраны в [одном файле](internal/httpapi/dto/convert.go). Публичная карточка находки не содержит `private_marks` и `storage_location` и используется и во вложенных объектах, полная карточка предназначена только роли `staff`. Тело запроса разбирает общий хелпер [decode.go](internal/httpapi/decode.go): не больше 4 КиБ, только известные поля, ровно одно значение JSON; иначе `400` с кодом `invalid_request` и без подробностей разбора.

Вход `POST /api/auth/login` выдаёт серверную сессию по решению D-01: [service.Auth](internal/service/auth.go) проверяет пароль и создаёт сессию, [обработчик](internal/httpapi/auth.go) разбирает тело запроса и формирует ответ, [хранилище сессий](internal/storage/postgres/sessions.go) сохраняет хеш токена и срок действия.

Через HTTP доступны проверки процесса и базы, вход, регистрация и чтение находок, подача и просмотр обращений, решение сотрудника и подтверждение выдачи. Все предметные данные хранятся в PostgreSQL; авторы, роли и начальные состояния назначаются сервером.

## Проверка

```powershell
go test ./...
go test -tags=integration ./...
go build ./...
go vet ./...
```

Интеграционные тесты (`-tags=integration`) требуют PostgreSQL и переменную `PVKG_TEST_DSN` с отдельной базой - как её создать, описано в разделе [Ручной запуск PostgreSQL и миграций](#ручной-запуск-postgresql-и-миграций). Проверка гонок: `go test -race -tags=integration ./...` (нужны CGO и C-компилятор). Сводный прогон критериев приёмки SR-01…SR-09 тестами и запросами к стенду на одной версии - [docs/checks/acceptance-2026-12-05-087a943.md](docs/checks/acceptance-2026-12-05-087a943.md).

[GitHub Actions](https://github.com/vputt/rbpo_pvkg/actions) запускает эти проверки при каждом push и отдельно собирает Docker-образ без публикации. Вывод сборки и тестов сохраняется в артефакте `build-test-<commit>` вместе с полным хешем проверенного коммита.

Job `image` запускает Trivy 0.77.0 для собранного образа. Версия сканера, digest образа и JSON-отчёт доступны в артефакте `image-scan-<commit>`.

Юнит-тесты контрактов [internal/httpapi/dto](internal/httpapi/dto/convert_test.go) ищут в готовом JSON имена и значения закрытых полей находки - в карточке, в каталоге и во вложенном объекте обращения - и отдельно проверяют, что сотруднику полная карточка возвращается целиком. Тесты хелпера разбора [internal/httpapi/decode_test.go](internal/httpapi/decode_test.go) закрывают неизвестное и служебное поле, второе значение JSON в теле, превышение размера, неразбираемое тело и то, что подробности разбора остаются на сервере. Тесты пакета `internal/config` проверяют значения по умолчанию, чтение заданных значений, ошибку при отсутствии `PVKG_DB_DSN`, отказ от некорректных значений и то, что строка подключения не попадает в текст ошибок. Для проверки гонок: go test -race ./... (требуются CGO и C-компилятор).

Тест [cmd/server](cmd/server/main_test.go) поднимает HTTP-сервер с настройками продукта, открывает соединение, присылает только часть заголовков и проверяет, что сервер закрывает его по таймауту чтения заголовков, через 5 с. Поэтому `go test ./...` идёт на несколько секунд дольше. Разбор находки и проверки — в [цепочке AVC-01](docs/checks/avc-01.md).

Первую часть критерия SR-09 закрывают юнит-тесты пакета `internal/service` (в хранилище уходит хеш, а не пароль; два хеша одного пароля различаются; пустой пароль и неизвестная роль отклоняются; пароль длиннее 72 байт отклоняется) и интеграционные `TestPasswordStorage` и `TestLoginFailureCounters`. Стоимость хеширования измеряется бенчмарком:

```powershell
go test -run '^$' -bench VerifyPassword ./internal/service
```

Вход проверяют юнит-тесты обработчика (токен и срок в ответе, одинаковое тело при неизвестном логине и неверном пароле, `400` на неизвестное поле и на неразбираемое тело, отсутствие подробностей базы в `500`) и интеграционные `TestLoginStoresOnlyTokenHash` и `TestLoginRefusesInvalidCredentials`.

Ограничение подбора проверяют интеграционные тесты `TestLockoutAfterRepeatedFailures` (пять неудач, `429` на верный пароль, попытки во время блокировки её не продлевают, после истечения срока вход проходит), `TestSuccessfulLoginClearsFailures` и два теста параллельных попыток, из которых второй - `TestConcurrentFailuresAfterExpiredLockKeepTheCount` - падает, если убрать `FOR UPDATE` из чтения записи.

Критерий SR-07 проверяет интеграционный `TestRequestIdentityComesFromTheServer`: запрос идёт через настоящий роутер и настоящую базу, а защищённый обработчик отдаёт личность из контекста. Шесть случаев - без токена, с произвольной строкой, с действующим токеном, с подставленными в тело и в параметры `user_id` и `role`, после смены роли в базе и с истёкшей сессией. Юнит-тесты проверки сессии разбирают заголовок `Authorization`, отказ без вызова обработчика и то, что без проверки сессии защищённый маршрут не регистрируется.

Работоспособность процесса проверяется запросом `/health`, доступность базы - запросом `/ready`. Интеграционный тест применяет миграции и проверяет схему. Маршруты находок проверяются на настоящей базе тестами регистрации и каталога. `TestClaimSubmissionAndAccess` проверяет SR-06, SR-02 и оставшуюся часть SR-05: служебные поля не создают запись, автор и состояние назначаются сервером, повторная подача и недоступная находка дают `409`, чужое обращение скрыто тем же `404`, список ограничен владельцем, закрытые поля не попадают пользователю.

`TestDecisionsAndIssuance` проверяет допустимые и запрещённые решения, выдачу и повторную команду. `TestConcurrentApprovalOnlyOneSucceeds` двадцать раз запускает два одобрения через независимые подключения и подтверждает ровно один успешный результат. `TestIssuanceRollbackAfterInsertedRow` вносит сбой после вставки выдачи и через другое подключение проверяет полный откат.

### Статический анализ

Анализаторы запускаются из корня репозитория через `go run` с закреплённой версией, отдельно их устанавливать не нужно. Проверяется весь Go-код вместе с тестами и файлами под тегом `integration`:

```powershell
go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -tests -tags=integration ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -tags=integration ./...
```

Оба инструмента завершаются с ненулевым кодом, если нашли сигналы. Область, конфигурация, ограничения охвата и сохранённые отчёты на конкретной версии - в [docs/checks/sast](docs/checks/sast/README.md).

### Поиск секретов

`gitleaks` проверяет и текущие файлы, и всю историю репозитория по всем ссылкам. Значения найденного маскируются, в отчёт они не попадают:

```powershell
go run github.com/zricethezav/gitleaks/v8@v8.30.1 dir . --redact
go run github.com/zricethezav/gitleaks/v8@v8.30.1 git . --log-opts="--all" --redact
```

Код возврата 1 означает, что найдено возможное значение секрета. Охват, ограничения вывода и сохранённые отчёты - в [docs/checks/secrets](docs/checks/secrets/README.md).

### Зависимости и состав продукта

`govulncheck` ищет известные уязвимости в используемых модулях и в стандартной библиотеке Go, которой выполняется проверка. Поэтому версию Go задают такой же, как в `Dockerfile`. `cyclonedx-gomod` формирует SBOM в формате CycloneDX:

```sh
GOTOOLCHAIN=go1.26.11 go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -show verbose,version ./...
GOTOOLCHAIN=go1.26.11 go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0 mod -std -json -output bom.json .
```

В PowerShell вместо префикса перед командами выполняется `$env:GOTOOLCHAIN = "go1.26.11"`. Код возврата 3 у `govulncheck` (у `go run` — 1) означает, что найдена уязвимость, до которой доходит код продукта. Обе команды выполняются и в CI, результаты попадают в артефакт прогона. Разбор находок, привязка SBOM к коммиту и образу и расхождения с составом образа — в [docs/checks/deps](docs/checks/deps/README.md).

### Анализаторы в автоматическом прогоне

Задание `analysis` в [ci.yml](.github/workflows/ci.yml) на каждом push запускает те же версии и команды, что описаны выше. gitleaks проверяет файлы и историю всех веток репозитория на GitHub: задание забирает полную историю. gosec проверяет весь Go-код вместе с тестами, staticcheck — тоже. Все шаги выполняются, даже если какой-то упал. Отчёты `gitleaks-dir.json`, `gitleaks-git.json`, `gosec.json` и `staticcheck.txt` вместе с `commit.txt` попадают в артефакт `analysis-<commit>`. Артефакты и журналы прогонов GitHub по умолчанию хранит 90 дней, поэтому значимые отчёты сохраняются в `docs/checks/`.

Локально `gitleaks dir .` смотрит и неотслеживаемые файлы, в том числе `.env` с настоящими паролями стенда, и сообщает о них. В CI таких файлов нет.

Когда прогон неуспешен:

| Проверка | Задание | Роняет прогон | Только сообщает |
| --- | --- | --- | --- |
| gitleaks | `analysis` | любая находка в файлах или в истории | — |
| gosec | `analysis` | любой сигнал, кроме `G101` | `G101`: число сигналов в сводке прогона и предупреждение, если оно отличается от 6, разобранных в [F-03](FINDINGS.md#f-03-gosec-принимает-учебные-строки-и-названия-за-учётные-данные); все сигналы — в отчёте |
| staticcheck | `analysis` | любое замечание | — |
| govulncheck | `build-test` | уязвимость, до которой доходит код продукта (код 3) | уязвимости в импортируемых пакетах и модулях без вызова |
| Trivy | `image` | — (шаг без `--exit-code`) | все сигналы по образу; разбор — [F-05](FINDINGS.md#f-05-уязвимости-пакетов-runtime-образа-alpine) |

Почему так:
- **Важность в gosec не совпадает с нашими решениями.** Ложные `G101` помечены HIGH, а исправленные причины ниже: `G112` — MEDIUM, `G104` — LOW. Порог «падать на HIGH» ронял бы каждый прогон на ложных сигналах и пропускал бы возврат исправленного.
- **Поэтому прогон падает на любом сигнале gosec, кроме одного правила.** Все срабатывания этого правила разобраны как ложные. Других сигналов сейчас нет, так что любой новый — это регрессия или новая находка, и её нужно внести в реестр до мержа.
- **`G101` не отключён.** Он остаётся в отчёте, а настоящие секреты ловит gitleaks, который падает на любой находке. Новый `G101` виден по предупреждению о числе сигналов. Если один сигнал заменить другим, число не изменится — это ограничение правила.
- **staticcheck сейчас чист,** поэтому любое его замечание новое.

Проверка правила на зелёном прогоне и на прогоне с возвращённой причиной AVC-01 описана в [docs/checks/ci](docs/checks/ci/README.md).

### Проверка работающего приложения

Работающий стенд проверяется двумя способами:
- **ZAP** (`zap-baseline.py`, пассивные правила) в сети Compose по адресу `http://app:8080`, без токена и с токеном пользователя;
- **проход по ролям** скриптом `docs/checks/dast/requests.sh`.

Команды, область, охват и результаты до и после исправления описаны в [docs/checks/dast](docs/checks/dast/README.md).

Все ответы API несут `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` и `Cross-Origin-Resource-Policy: same-origin`. Порты стенда опубликованы только на `127.0.0.1`, поэтому с других машин сети стенд недоступен.
