# Сервис «Найденные вещи»

Серверное приложение на Go и PostgreSQL для учёта найденных вещей. Сотрудник регистрирует находку, пользователь подаёт обращение с признаками вещи, сотрудник одобряет одно обращение и фиксирует выдачу. Команда: M1, M2.

Комплект по разделам EK3 §2:

1. [Кандидат на выпуск](#1-кандидат-на-выпуск): версия, образ, код, запуск стенда и все тесты.
2. [Концепция безопасности](#2-концепция-безопасности): требования по решениям - угроза, код, тест и команда проверки.
3. [Подтверждение свойств](#3-подтверждение-свойств): цепочки SR-05 и SR-04, остальные проверки требований.
4. [Автоматизированные проверки](#4-автоматизированные-проверки): цепочки AVC-01 и AVC-02, классы проверок, CI, реестр находок, индекс свидетельств.
5. [Решение о выпуске](#5-решение-о-выпуске).
6. [Вклад участников и использование ИИ](#6-вклад-участников-и-использование-ии).

## 1. Кандидат на выпуск

| | |
| --- | --- |
| Версия | проверенный код `61d9ca0`; итоговый тег `ek3` ставится на `main` после финальной сверки и мержа. Перед тегом сравнить код: `git diff --stat 61d9ca0 main -- . ':!*.md' ':!docs'`. Если вывод не пустой, повторить затронутые проверки |
| Образ приложения | собран в CI из `61d9ca0`: ID `sha256:b67debf6586528891b6ee3c6659fe34f3992692703c26fa5f677836ab038b752`, Alpine 3.24.4, отчёт Trivy - [image-scan](docs/checks/candidate/ci-61d9ca0/image-scan/). В образ встраиваются версия и коммит, поэтому сборка из тега даст другой ID при том же коде |
| Проверки кандидата | [docs/checks/candidate](docs/checks/candidate/README.md): все тесты локально - 134 `PASS`; [прогон CI 47837343775](https://github.com/vputt/rbpo_pvkg/actions/runs/47837343775) - три задания зелёные, артефакты сохранены |
| Сборка | Go 1.26.11 (`golang:1.26.11-alpine3.23`), runtime `alpine:3.24.4`, процесс от непривилегированного `pvkg` - [Dockerfile](Dockerfile) |
| Стенд | Docker Compose: `postgres:17-alpine`, миграции `migrate/migrate:v4.20.1`, приложение; порты только на `127.0.0.1` - [docker-compose.yml](docker-compose.yml) |
| CI | [ci.yml](.github/workflows/ci.yml): задания `build-test`, `analysis`, `image` на каждом push |
| Настройки | только из окружения, полный набор - [.env.example](.env.example): сессия 8 ч, блокировка входа после 5 неудач на 15 мин |
| Данные | учебные записи `demo-user` (пользователь) и `demo-staff` (сотрудник); пароли - в локальном `.env`, его в репозитории нет |

### Код

- [cmd/server/main.go](cmd/server/main.go) - запуск сервера; [таймауты HTTP](cmd/server/main.go#L21-L28) и [`newServer`](cmd/server/main.go#L107-L116); тест медленного клиента - [main_test.go](cmd/server/main_test.go)
- [cmd/seed-users](cmd/seed-users/main.go) - создание учебных записей
- [internal/httpapi](internal/httpapi) - HTTP-слой
  - [router.go](internal/httpapi/router.go) - маршруты; проверку сессии и роли навешивает роутер, а не обработчик; защитные заголовки всех ответов
  - [middleware.go](internal/httpapi/middleware.go) - `Authenticate` (токен → личность из БД) и `RequireRole`
  - [dto](internal/httpapi/dto/dto.go) - состав запросов и ответов явным списком полей
  - [decode.go](internal/httpapi/decode.go) - разбор тела: до 4 КиБ, только известные поля
  - [auth.go](internal/httpapi/auth.go), [items.go](internal/httpapi/items.go), [claims.go](internal/httpapi/claims.go) - обработчики
- [internal/service](internal/service) - правила: [вход и блокировка](internal/service/auth.go), [пароли](internal/service/users.go), [решения и выдача](internal/service/decisions.go), [обращения](internal/service/claims.go), [находки](internal/service/items.go)
- [internal/storage/postgres](internal/storage/postgres) - SQL и транзакции; файлы `*_integration_test.go` гоняют запросы через настоящий роутер и настоящую базу
- [internal/domain](internal/domain) - сущности и состояния
- [migrations](migrations) - схема и уникальные индексы
- [docs/checks](docs/checks) - сохранённые результаты проверок

### Запуск и тесты

Нужны Docker с Compose v2 и Go 1.26 или новее. Создайте `.env` из `.env.example` (`cp` в bash или `Copy-Item` в PowerShell), заполните `POSTGRES_PASSWORD`, `PVKG_SEED_USER_PASSWORD` и `PVKG_SEED_STAFF_PASSWORD`. Пароли учебных записей должны различаться и быть не короче 12 байт. Если `.env` уже существует, используйте его без повторного копирования.

```sh
PVKG_VERSION=dev PVKG_COMMIT=$(git rev-parse --short HEAD) docker compose up --build -d
docker compose logs app
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
docker compose exec db createdb -U pvkg pvkg_test
export PVKG_TEST_DSN="postgres://pvkg:<POSTGRES_PASSWORD>@localhost:55432/pvkg_test?sslmode=disable"
go build ./...
go vet ./...
go test -count=1 -tags=integration ./...
```

Ожидается: в журнале `версия: dev, коммит: <хеш>` (после установки тега можно собирать с `PVKG_VERSION=ek3`); `/health` и `/ready` отвечают `200` с `Cache-Control: no-store` и `X-Content-Type-Options: nosniff`; сборка и `vet` ничего не выводят; тесты - `ok` у шести пакетов, ни одного `FAIL`.

`createdb` нужен один раз. Интеграционные тесты пересоздают схему в отдельной базе `pvkg_test`; `PVKG_TEST_DSN` не должен указывать на рабочую `pvkg`.

В PowerShell на Windows запуск и проверка стенда выглядят так:

```powershell
$env:PVKG_VERSION = 'dev'
$env:PVKG_COMMIT = git rev-parse --short HEAD
docker compose up --build -d
docker compose ps
Invoke-WebRequest -UseBasicParsing http://localhost:8080/health | Select-Object StatusCode, Content
Invoke-WebRequest -UseBasicParsing http://localhost:8080/ready | Select-Object StatusCode, Content
```

Для интеграционных тестов один раз создайте базу командой `docker compose exec db createdb -U pvkg pvkg_test`, задайте `PVKG_TEST_DSN` с паролем из локального `.env` и выполните `go test -count=1 -tags=integration ./...`. Точная строка подключения и ожидаемый результат приведены в [проверках кандидата](docs/checks/candidate/README.md#как-повторить-тесты). Остановка: `docker compose down`; `docker compose down -v` также удаляет учебные данные.

### Маршруты API

| Метод и путь | Действие | Доступ |
| --- | --- | --- |
| `GET /health`, `GET /ready` | состояние процесса и БД | без входа |
| `POST /api/auth/login` | вход и токен сессии | без входа |
| `POST /api/items` | регистрация находки | сотрудник |
| `GET /api/items`, `GET /api/items/{id}` | каталог и карточка | вошедший пользователь или сотрудник |
| `POST /api/claims` | подача обращения | вошедший пользователь |
| `GET /api/claims`, `GET /api/claims/{id}` | список и карточка обращения | владелец или сотрудник |
| `POST /api/claims/{id}/approve`, `/reject`, `/issue` | решение и выдача | сотрудник |

Для защищённых маршрутов нужен `Authorization: Bearer <токен>`. Состав запросов и ответов задан в [контрактах HTTP](internal/httpapi/dto/dto.go). Проверка ролей и маршруты - в [роутере](internal/httpapi/router.go).
## 2. Концепция безопасности

Исходные документы: [паспорт проекта](PROJECT.md), [требования SR](SECURITY_REQUIREMENTS.md), [модель угроз T](THREAT-MODEL.md), [проектные решения D](DESIGN-CASE.md), [обзор на одной странице](SECURITY-OVERVIEW.md).

Граница доверия одна: клиент ↔ API. Из запроса сервер берёт только токен сессии, а личность, роль, владельца, допустимость перехода и состав ответа определяет сам. Регистрировать находки, одобрять и отклонять обращения и фиксировать выдачу может только сотрудник, остальные [маршруты](internal/httpapi/router.go#L55-L73) доступны обеим ролям. Находка проходит состояния `available → reserved → issued`, обращение - `pending → approved → completed` или `pending → rejected`.

После EK1 уточнены получение личности и актуальной роли из серверной сессии (D-01), состав публичных ответов включая вложенную находку в обращении (D-02), проверка связи и состояний при выдаче и защита от гонки (D-03), а также хранение паролей и ограничение подбора (D-04). Связи с кодом и проверками приведены ниже.

Требования сгруппированы по решениям. У каждого указаны угроза, код, тест и команда проверки. Команды выполняются из корня репозитория после [запуска](#запуск-и-тесты), в той же оболочке, где задан `PVKG_TEST_DSN`. Успешный прогон заканчивается `ok`; флаг `-v` печатает подтесты со строками `--- PASS`.

### D-01: SR-07, SR-01, SR-02

[Серверная сессия](DESIGN-CASE.md#d-01-серверная-сессия-и-проверка-доступа): случайный токен 32 байта, в БД хранится только его SHA-256, роль читается из БД при каждом запросе. JWT не взяли: роль, зашитую в токен, нельзя отозвать до его истечения. Цена - запрос к БД на каждый вызов; от кражи действующего токена решение не защищает.

**[SR-07](SECURITY_REQUIREMENTS.md), [T-07](THREAT-MODEL.md#угрозы): личность и актуальную роль определяет сервер, без действующей сессии - `401`.** Код: [`Authenticate`](internal/httpapi/middleware.go#L21-L44), [роль из БД по сессии](internal/storage/postgres/sessions.go#L40-L56). Тест [`TestRequestIdentityComesFromTheServer`](internal/storage/postgres/identity_integration_test.go#L26): подставленные в запрос `user_id` и `role` ничего не меняют; тот же токен после повышения роли получает `201`, после отзыва - `403`; истёкшая сессия - `401`. Первая команда обращается к стенду без токена и получает `401`.

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/claims
go test -count=1 -v -tags=integration -run TestRequestIdentityComesFromTheServer ./internal/storage/postgres
```

**[SR-01](SECURITY_REQUIREMENTS.md), [T-01](THREAT-MODEL.md#угрозы): служебные операции только сотруднику, иначе `403`.** Код: [`RequireRole`](internal/httpapi/middleware.go#L58-L69), его навешивает [роутер](internal/httpapi/router.go#L55-L73). Тесты: [`TestStaffOnlyItemRegistration`](internal/storage/postgres/items_route_integration_test.go#L23) - пользователь не регистрирует находку, без токена `401`; [`user cannot approve`](internal/storage/postgres/decisions_route_integration_test.go#L39) - пользователь не одобряет обращение, база не меняется.

```sh
go test -count=1 -v -tags=integration -run TestStaffOnlyItemRegistration ./internal/storage/postgres
go test -count=1 -v -tags=integration -run 'TestDecisionsAndIssuance/user_cannot_approve' ./internal/storage/postgres
```

**[SR-02](SECURITY_REQUIREMENTS.md), [T-02](THREAT-MODEL.md#угрозы): чужое обращение не видно - `404`, как у несуществующего.** Код: фильтр по владельцу в SQL, [`ByIDForUser`](internal/storage/postgres/claims.go#L69-L77). Тесты: [чужое обращение скрыто тем же 404](internal/storage/postgres/claims_route_integration_test.go#L94), [список пользователя содержит только свои обращения](internal/storage/postgres/claims_route_integration_test.go#L108).

```sh
go test -count=1 -v -tags=integration -run 'TestClaimSubmissionAndAccess/(чужое|список)' ./internal/storage/postgres
```

### D-02: SR-05, SR-06

[Раздельные контракты](DESIGN-CASE.md#d-02-раздельные-контракты-входных-и-публичных-данных): у запросов и ответов свои структуры с явным списком полей, неизвестное поле JSON даёт `400`. Публичная структура находки вложена и в обращение пользователя. Пользователь может подать обращение на любую находку и прочитать его, и полная находка в ответе выдала бы ему закрытые признаки для второго, «правильного» обращения.

**[SR-05](SECURITY_REQUIREMENTS.md), [T-05](THREAT-MODEL.md#угрозы): пользователю только открытые поля находки, в том числе внутри своего обращения.** Код: [`Claims.Card`](internal/service/claims.go#L44-L49) выбирает состав по роли из сессии, [запрос не выбирает закрытые колонки](internal/storage/postgres/claims.go#L17-L18), в [`ItemPublicResponse`](internal/httpapi/dto/dto.go#L17-L24) их нет. Тесты: [каталог и карточка](internal/storage/postgres/items_route_integration_test.go#L111), [своё обращение до одобрения](internal/storage/postgres/claims_route_integration_test.go#L82), [после одобрения](internal/storage/postgres/decisions_route_integration_test.go#L69). У сотрудника закрытые поля есть, значит, в базе они заполнены. Разбор - [цепочка SR-05](#цепочка-sr-05-m1).

```sh
go test -count=1 -v -tags=integration -run TestCatalogHidesPrivateDataFromUser ./internal/storage/postgres
go test -count=1 -v -tags=integration -run 'TestClaimSubmissionAndAccess/пользователь_читает' ./internal/storage/postgres
go test -count=1 -v -tags=integration -run 'TestDecisionsAndIssuance/owner_reads' ./internal/storage/postgres
```

Контроль: если в [claims.go:96](internal/httpapi/claims.go#L96) заменить `ClaimPublic` на `ClaimFull`, последняя команда падает с сообщением `ответ пользователю содержит "storage_location"`. Вернуть код - `git restore internal/httpapi/claims.go`.

**[SR-06](SECURITY_REQUIREMENTS.md), [T-06](THREAT-MODEL.md#угрозы): служебные поля в обращении - `400`, автора и состояние назначает сервер.** Код: [`decodeRequest`](internal/httpapi/decode.go#L16-L24), [`Claims.Submit`](internal/service/claims.go#L23-L42). Тест [служебное поле …](internal/storage/postgres/claims_route_integration_test.go#L41): `status`, `user_id`, `decision` и неизвестное поле дают `400`, обращение не создаётся.

```sh
go test -count=1 -v -tags=integration -run 'TestClaimSubmissionAndAccess/служебное' ./internal/storage/postgres
```

### D-03: SR-03, SR-04, SR-08

[Транзакции](DESIGN-CASE.md#d-03-транзакционные-переходы-состояний): одобрение и выдача идут в одной транзакции и начинаются с `SELECT … FOR UPDATE` находки; частичный уникальный индекс допускает только одно `approved` на находку.

**[SR-03](SECURITY_REQUIREMENTS.md), [T-03](THREAT-MODEL.md#угрозы): выдача только по одобренному обращению этой находки, иначе `409`.** Код: [условие в `Issue`](internal/service/decisions.go#L103). Тесты: [выдача по `pending`, `rejected` и повторная](internal/storage/postgres/decisions_route_integration_test.go#L48) - `409`, состояние не меняется; [обращение другой находки](internal/service/decisions_test.go#L75) - юнит-тест сервиса. Через API такой случай не подать: выдача принимает только ID обращения, поэтому несогласованные данные отдаёт заглушка репозитория.

```sh
go test -count=1 -v -tags=integration -run 'TestDecisionsAndIssuance/(pending|rejected|repeat_issuance)' ./internal/storage/postgres
go test -count=1 -v -run TestIssueRefusesClaimOfAnotherItem ./internal/service
```

Контроль: если в [decisions.go:103](internal/service/decisions.go#L103) убрать `selected.ItemID != item.ID ||`, вторая команда падает в подтесте `approved_claim_of_another_item`. Вернуть код - `git restore internal/service/decisions.go`.

**[SR-04](SECURITY_REQUIREMENTS.md), [T-04](THREAT-MODEL.md#угрозы): одну находку одобряют только одному претенденту.** Код: [`LockItem` с `FOR UPDATE`](internal/storage/postgres/decisions.go#L33-L43), [индекс «одно `approved` на находку»](migrations/000001_initial_schema.up.sql#L60-L62). Тест [`TestConcurrentApprovalOnlyOneSucceeds`](internal/storage/postgres/decisions_route_integration_test.go#L139): 20 раз по два одновременных одобрения разных обращений, каждый раз один `200` и один `409`, в базе одно `approved`. Разбор - [цепочка SR-04](#цепочка-sr-04-m2).

```sh
go test -count=1 -v -tags=integration -run TestConcurrentApprovalOnlyOneSucceeds ./internal/storage/postgres
```

**[SR-08](SECURITY_REQUIREMENTS.md), [T-08](THREAT-MODEL.md#угрозы): выдача сохраняется целиком или не сохраняется совсем.** Код: [`Issue`](internal/service/decisions.go#L81-L124) в [транзакции](internal/storage/postgres/transaction.go#L24-L37). Тест [`TestIssuanceRollbackAfterInsertedRow`](internal/storage/postgres/decisions_route_integration_test.go#L199): принудительный сбой после вставки записи о выдаче даёт `500` без подробностей, записи о выдаче нет, состояния прежние; после снятия сбоя выдача проходит.

```sh
go test -count=1 -v -tags=integration -run TestIssuanceRollbackAfterInsertedRow ./internal/storage/postgres
```

### D-04: SR-09

[Пароли и подбор](DESIGN-CASE.md#d-04-хранение-паролей-и-ограничение-подбора): `bcrypt` со стоимостью 12, соль хранится в самом хеше; после 5 неудач учётная запись блокируется на 15 минут, и `429` приходит до проверки пароля. `argon2id` не взяли: у него три параметра, которые пришлось бы подбирать и обосновывать самим. Принятая цена - посторонний может на 15 минут закрыть вход владельцу учётной записи.

**[SR-09](SECURITY_REQUIREMENTS.md), [T-09](THREAT-MODEL.md#угрозы): пароли не хранятся в открытом виде, подбор ограничен.** Код: [`HashPassword`](internal/service/users.go#L52-L58), [блокировка до проверки пароля](internal/service/auth.go#L87-L90), [чтение записи `FOR UPDATE`](internal/storage/postgres/users.go#L69-L86). Тесты: [`TestPasswordStorage`](internal/storage/postgres/users_integration_test.go#L31) - в базе 60-байтовый хеш с префиксом `$2a$12$`, у одинаковых паролей хеши разные; [`TestLockoutAfterRepeatedFailures`](internal/storage/postgres/lockout_integration_test.go#L26) - после 5 неудач верный пароль не даёт токена; [`TestLoginAnswersTooManyRequestsWhileLocked`](internal/httpapi/auth_test.go#L115) - на блокировку вход отвечает `429`.

```sh
go test -count=1 -v -tags=integration -run 'TestPasswordStorage|TestLockoutAfterRepeatedFailures' ./internal/storage/postgres
go test -count=1 -v -run TestLoginAnswersTooManyRequestsWhileLocked ./internal/httpapi
```

## 3. Подтверждение свойств

### Цепочка SR-05, M1

| | |
| --- | --- |
| Вид | подтверждение уже обеспеченного свойства, код продукта не менялся |
| Версия | `e192bbf`; почему результат относится к кандидату - [связь версий](docs/checks/candidate/README.md#связь-с-результатами-на-более-ранних-версиях) |
| Разбор | [chain-SR-05.md](docs/checks/chain-SR-05.md): свойство, механизм, условия, проверки, контрольное ослабление, границы |
| Вывод тестов | [chain-SR-05-2026-12-06-e192bbf.txt](docs/checks/chain-SR-05-2026-12-06-e192bbf.txt): юнит- и интеграционные тесты, прогон с ослаблением (`FAIL`) и после возврата кода |
| Повторить | [SR-05 в разделе 2](#d-02-sr-05-sr-06) |

T-05 → SR-05 → D-02: пользователь не получает `private_marks` и `storage_location` ни в каталоге, ни в своём обращении - до и после одобрения.

| Тезис | Где |
| --- | --- |
| Состав ответа выбирается по роли из серверной сессии, а не по данным запроса | [`Claims.Card`](internal/service/claims.go#L44-L49), [обработчик](internal/httpapi/claims.go#L93-L96) |
| Первый уровень: запрос для пользователя не выбирает закрытые колонки | [`claimPublicItemColumns`](internal/storage/postgres/claims.go#L17-L18), [`ByIDForUser`](internal/storage/postgres/claims.go#L69-L77), для каталога - [`itemPublicColumns`](internal/storage/postgres/items.go#L88) |
| Второй уровень: в публичной структуре закрытых полей нет, и она же вложена в обращение | [`ItemPublicResponse`](internal/httpapi/dto/dto.go#L17-L24), [`ClaimResponse`](internal/httpapi/dto/dto.go#L45-L53) |
| Негативные тесты: каталог, своё обращение до и после одобрения - полей нет; у сотрудника они есть, то есть данные в БД действительно заполнены | [каталог](internal/storage/postgres/items_route_integration_test.go#L111), [до одобрения](internal/storage/postgres/claims_route_integration_test.go#L82), [после одобрения](internal/storage/postgres/decisions_route_integration_test.go#L69) |
| Тест различает нарушение: при подмене `ClaimPublic` → `ClaimFull` подтест падает | раздел 5 цепочки |
| Уровни независимы: при подмене имена полей появились, но значения пустые - их не выбрал запрос | раздел 5 цепочки |
| Не проверено: уровень запроса для обращений отдельно, доступ к БД в обход приложения | раздел 6 цепочки |

### Цепочка SR-04, M2

| | |
| --- | --- |
| Вид | подтверждение уже обеспеченного свойства, код продукта не менялся |
| Версия | `1b2aba0`; почему результат относится к кандидату - [связь версий](docs/checks/candidate/README.md#связь-с-результатами-на-более-ранних-версиях) |
| Разбор | [chain-SR-04.md](docs/checks/chain-SR-04.md): свойство, механизм, условия, проверки, контрольные ослабления, границы |
| Вывод тестов | [chain-SR-04-2026-12-06-1b2aba0.txt](docs/checks/chain-SR-04-2026-12-06-1b2aba0.txt): базовый прогон и прогоны с ослаблениями |
| Повторить | [SR-04 в разделе 2](#d-03-sr-03-sr-04-sr-08) |

T-04 → SR-04 → D-03: из двух одновременных одобрений разных обращений на одну находку проходит одно, второе получает `409`, его обращение остаётся `pending`.

| Тезис | Где |
| --- | --- |
| Одобрение - одна транзакция | [`Decisions.Approve`](internal/service/decisions.go#L24-L52), [`InDecision`](internal/storage/postgres/transaction.go#L24-L37) |
| Сначала блокируется находка, поэтому второй запрос ждёт и видит уже новое состояние | [`LockItem`, `FOR UPDATE`](internal/storage/postgres/decisions.go#L33-L43) |
| Состояния проверяются под блокировкой | [decisions.go:39](internal/service/decisions.go#L39) |
| Последний рубеж - индекс «одно `approved` на находку»; нарушение `23505` превращается в `409` | [миграция](migrations/000001_initial_schema.up.sql#L60-L62), [`mapDecisionWrite`](internal/storage/postgres/decisions.go#L140-L149) |
| Негативный тест: 20 повторов на двух независимых пулах - каждый раз один `200` и один `409`, в БД одно `approved` | [`TestConcurrentApprovalOnlyOneSucceeds`](internal/storage/postgres/decisions_route_integration_test.go#L139) |
| Тест различает нарушение: без `FOR UPDATE` он зелёный, свойство держит индекс; без блокировки и индекса - `200, 200` | раздел 5 цепочки |
| Не проверено: больше двух запросов, отказ PostgreSQL | раздел 6 цепочки |

### Остальные проверки требований

| Что | Версия | Где |
| --- | --- | --- |
| Сводная приёмка SR-01…SR-09: сборка и тесты, затем 32 запроса к стенду от трёх учётных записей; по каждому SR - какие тесты и какие запросы его подтверждают | `087a943` | [acceptance-2026-12-05-087a943.md](docs/checks/acceptance-2026-12-05-087a943.md) |
| Проход по ролям на стенде для SR-01, SR-02, SR-05 и SR-07 | `610dfeb` | [DAST](docs/checks/dast/README.md#сопоставление-с-требованиями) |
| Отзыв роли (SR-07) и выдача по обращению другой находки (SR-03) | `61d9ca0` | [gaps-2026-12-07-61d9ca0.md](docs/checks/gaps-2026-12-07-61d9ca0.md) |
| Все тесты на кандидате | `61d9ca0` | [проверки кандидата](docs/checks/candidate/README.md) |
| Независимое воспроизведение стенда участником, который его не делал | `fdd393b` | [reproduction-2026-12-01.md](docs/checks/reproduction-2026-12-01.md) |

Результаты на ранних версиях относятся к кандидату, потому что код, от которого они зависят, с тех пор не менялся. Что именно менялось и что переносится - в [связи версий](docs/checks/candidate/README.md#связь-с-результатами-на-более-ранних-версиях).

## 4. Автоматизированные проверки

### Цепочка AVC-01, M1

| | |
| --- | --- |
| Вид | сигнал gosec `G112` подтверждён тестом и исправлен; находка [F-01](FINDINGS.md#f-01-http-сервер-не-ограничивает-время-чтения-заголовков) |
| Разбор | [avc-01.md](docs/checks/avc-01.md) |
| Вывод тестов | [avc-01-2026-12-06-b8dbb64.txt](docs/checks/avc-01-2026-12-06-b8dbb64.txt): тест до исправления (`FAIL`) и после (`PASS`), регрессионный прогон, стенд |
| Повторить | `go test -count=1 -v -run TestServerClosesConnectionWithUnfinishedHeaders ./cmd/server` - `PASS`, в журнале теста `server closed the connection with unfinished headers after 5s` |

| Тезис | Где |
| --- | --- |
| Сигнал: у `http.Server` не задан `ReadHeaderTimeout` (`2cac59a`) | [отчёт до](docs/checks/sast/gosec-2026-12-06-2cac59a.json) |
| Достижим без учётной записи: заголовки читаются раньше проверки сессии | avc-01, «Интерпретация» |
| Негативный тест: соединение с недосланными заголовками должно закрыться не позже 10 с. До исправления (`09477a8`) - `FAIL`, после (`b8dbb64`) - `PASS`, закрыто через 5 с | [тест](cmd/server/main_test.go#L19), разделы 1–2 вывода |
| Исправление: четыре таймаута | [константы](cmd/server/main.go#L21-L28), [`newServer`](cmd/server/main.go#L107-L116) |
| Повторный gosec: было 7 сигналов, стало 6, `G112` нет | [отчёт после](docs/checks/sast/gosec-2026-12-06-b8dbb64.json) |
| Пропажа сигнала сама ничего не доказывает: правило смотрит только, заданы ли поля. Свойство доказывает тест | avc-01, «Повторный прогон» |
| Возврат причины CI ловит дважды: шаг `gosec gate` и тот же тест | [красный прогон](docs/checks/ci/README.md#красный-прогон) |
| Не проверено: массовая атака, лимиты соединений | avc-01, «Ограничения вывода» |

### Цепочка AVC-02, M2

| | |
| --- | --- |
| Вид | сигнал gosec `G104` подтверждён тестом и исправлен; находка [F-02](FINDINGS.md#f-02-ошибки-записи-http-ответа-не-обрабатываются) |
| Разбор | [avc-02.md](docs/checks/avc-02.md) |
| Повторить | `go test -count=1 -v -run TestWriteJSONLogsResponseWriteFailure ./internal/httpapi` - `PASS` |

| Тезис | Где |
| --- | --- |
| Сигнал: результат записи тела ответа игнорировался (`eb3a18e`) | avc-02, «Исходный сценарий» |
| Негативный тест: `Write` возвращает ошибку, она должна попасть в журнал. До исправления - `FAIL` | [`TestWriteJSONLogsResponseWriteFailure`](internal/httpapi/responses_test.go#L29) |
| Исправление: всё тело ответа пишется через `writeBody` (`4a1ca7f`) | [`writeBody`](internal/httpapi/responses.go#L53-L62) |
| Повторный gosec: `G104` нет | [отчёт](docs/checks/sast/gosec-2026-12-06-avc02.txt) |
| Не проверено: доставка по настоящей сети | avc-02, «Вывод и границы» |

### Классы проверок

| Класс | Инструмент | Результат | Находки | Сохранено |
| --- | --- | --- | --- | --- |
| SAST | gosec v2.30.0, staticcheck v0.8.2 | три причины: две исправлены, одна ложная; staticcheck чист | F-01, F-02, F-03 | [sast](docs/checks/sast/README.md) |
| Секреты | gitleaks v8.30.1, файлы и история всех веток | находок нет | - | [secrets](docs/checks/secrets/README.md) |
| SCA | govulncheck v1.10.0 | на Go 1.26.4 - 14 вызываемых уязвимостей стандартной библиотеки, на Go 1.26.11 - нет | F-04 | [deps](docs/checks/deps/README.md) |
| SBOM | cyclonedx-gomod v1.12.0 | 8 модулей и `std`, сверены с образом; это состав, а не перечень уязвимостей | - | [bom.json](docs/checks/sbom/bom-2026-12-06-691a589.json) |
| Образ | Trivy 0.77.0 | 28 уязвимостей пакетов Alpine, из них 7 High; в бинарниках приложения нет | F-05, открыта | [image](docs/checks/image/README.md) |
| DAST | ZAP 2.17.1 baseline без токена и с токеном; проход по ролям | два предупреждения Low и две ручные находки, все исправлены; повтор чистый | F-06, F-07, F-08 | [dast](docs/checks/dast/README.md) |

Пробелы каждого класса - в [сводке реестра](FINDINGS.md#сводка-по-классам-проверок).

Повторный запуск из корня репозитория:

```sh
go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -tests -tags=integration ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -tags=integration ./...
go run github.com/zricethezav/gitleaks/v8@v8.30.1 dir . --redact
go run github.com/zricethezav/gitleaks/v8@v8.30.1 git . --log-opts="--all" --redact
GOTOOLCHAIN=go1.26.11 go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
GOTOOLCHAIN=go1.26.11 go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0 mod -std -json -output bom.json .
```

Ожидается:

- gosec - шесть `G101` из F-03 и код 1;
- staticcheck - пустой вывод;
- gitleaks - `no leaks found`. Локальный `dir` найдёт ещё пароли в `.env`, но в репозитории этого файла нет;
- govulncheck - `No vulnerabilities found.`

Команды Trivy и ZAP - в [image](docs/checks/image/README.md) и [dast](docs/checks/dast/README.md#воспроизведение). Защитные заголовки из F-06 и F-07 без стенда проверяет тест: `go test -count=1 -v -run TestEveryResponseCarriesProtectiveHeaders ./internal/httpapi` - пять подтестов `PASS`.

### CI

| Задание | Что делает | Что роняет прогон |
| --- | --- | --- |
| `build-test` | сборка, vet, юнит- и интеграционные тесты на PostgreSQL 17, SBOM, govulncheck | упавший тест; уязвимость, до которой доходит код |
| `analysis` | gitleaks по файлам и истории, gosec, staticcheck | любая находка gitleaks или staticcheck; любой сигнал gosec, кроме `G101` |
| `image` | сборка образа, Trivy | ничего, только отчёт (F-05) |

Почему `G101` не роняет прогон:

- все шесть его сигналов ложные (F-03);
- важность в gosec расходится с нашими решениями: ложный `G101` помечен HIGH, исправленный `G112` - MEDIUM.

Число `G101` выводится в сводку прогона, с предупреждением, если оно не 6. Правило проверено на зелёном и красном прогонах - [ci](docs/checks/ci/README.md). GitHub хранит артефакты 90 дней, поэтому значимые отчёты скопированы в `docs/checks/`; артефакты прогона на кандидате - в [docs/checks/candidate](docs/checks/candidate/README.md).

### Реестр находок

Полный разбор - [FINDINGS.md](FINDINGS.md).

| | Что | Источник | Состояние |
| --- | --- | --- | --- |
| [F-01](FINDINGS.md#f-01-http-сервер-не-ограничивает-время-чтения-заголовков) | сервер не ограничивал время чтения заголовков | gosec `G112` | исправлено, `b8dbb64` |
| [F-02](FINDINGS.md#f-02-ошибки-записи-http-ответа-не-обрабатываются) | ошибки записи ответа не обрабатывались | gosec `G104` | исправлено, `4a1ca7f` |
| [F-03](FINDINGS.md#f-03-gosec-принимает-учебные-строки-и-названия-за-учётные-данные) | учебные строки приняты за учётные данные | gosec `G101` ×6 | ложные, оставлены без `#nosec` |
| [F-04](FINDINGS.md#f-04-сборка-использовала-уязвимую-стандартную-библиотеку-go-1264) | уязвимая стандартная библиотека Go 1.26.4 | govulncheck | исправлено, `691a589` |
| [F-05](FINDINGS.md#f-05-уязвимости-пакетов-runtime-образа-alpine) | уязвимости пакетов Alpine | Trivy | **открыта** |
| [F-06](FINDINGS.md#f-06-ответы-api-без-защитных-заголовков) | нет `nosniff` и `Cross-Origin-Resource-Policy` | ZAP | исправлено, `610dfeb` |
| [F-07](FINDINGS.md#f-07-ответы-с-токеном-и-личными-данными-не-запрещали-кеширование) | ответы с токеном не запрещали кеширование | вручную, при DAST | исправлено, `610dfeb` |
| [F-08](FINDINGS.md#f-08-стенд-публиковал-порты-на-всех-адресах-хоста) | порты стенда открыты на всех адресах | вручную | исправлено, `610dfeb` |

### Индекс свидетельств

[EVIDENCE.md](EVIDENCE.md) связывает блокирующие G-01…G-04, неблокирующее G-05, обе цепочки AVC и классы проверок с результатами на кандидате `61d9ca0` и прямо называет оставшиеся пробелы.

## 5. Решение о выпуске

[Решение о выпуске](RELEASE-DECISION.md) допускает только локальный учебный стенд. G-01–G-04 выполнены и блокируют выпуск при нарушении: доступ, закрытые данные, согласованность выдачи и защита входа. G-05 не выполнено и не блокирует эту область: в образе остаются исправляемые уязвимости Alpine. Поэтому выпуск условный: M2 обновляет пакеты образа, повторяет Trivy и запуск стенда и принимает новое решение до 2026-12-14. Открытая F-05, блокировка входа владельца, кража действующего токена, отсутствие отмены одобрения и пределы охвата проверок разобраны в решении.

## 6. Вклад участников и использование ИИ

| Участник | Подтверждение свойства | Автоматизированная проверка |
| --- | --- | --- |
| M1 | [SR-05](#цепочка-sr-05-m1) | [AVC-01](#цепочка-avc-01-m1) |
| M2 | [SR-04](#цепочка-sr-04-m2) | [AVC-02](#цепочка-avc-02-m2) |

Весь вклад по кускам - [CONTRIBUTIONS.md](CONTRIBUTIONS.md). Использование ИИ и проверка его результатов людьми - [AI_USAGE.md](AI_USAGE.md).
