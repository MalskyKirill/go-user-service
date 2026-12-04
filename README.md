# Go microservice

REST API пользователей на Go 1.26.5 с асинхронным аудитом в S3, ограничением
скорости и метриками Prometheus. Для локального S3 используется SeaweedFS.

Проект выполнен в рамках домашнего задания № 2 по высоконагруженным системам.

## Запуск

Для запуска нужны Docker и Docker Compose. Для локальных тестов нужен Go 1.26.5
или новее, для нагрузочных прогонов — `wrk`. Из каталога проекта:

```sh
docker compose up -d --build
docker compose ps
docker compose logs --tail=20 app
curl --fail --show-error --retry 30 --retry-connrefused --retry-delay 3 \
  http://localhost:8080/healthz
```

Приложение ожидает готовности бакета до 90 секунд. Пользователи хранятся в памяти
и исчезают после перезапуска приложения. JSON-объекты аудита сохраняются в бакете
`audit-logs` в Docker volume `s3-data`.

API: [localhost:8080/api/users](http://localhost:8080/api/users);
метрики: [localhost:8080/metrics](http://localhost:8080/metrics);
S3 endpoint: `localhost:8333`;
бакет в SeaweedFS Filer: [audit-logs](http://localhost:8888/buckets/audit-logs/).
Локальные ключи S3 из Compose: `auditadmin` / `auditsecret123`.

По умолчанию Compose запускает приложение с `RATE_LIMIT=1000` и `RATE_BURST=100`.
Эти два параметра можно переопределить переменными окружения перед командой
`docker compose up`. После пересоздания приложения пользователи и метрики сбрасываются.
Следить за логами можно командой `docker compose logs -f app`.

Остановка:

```sh
docker compose down
```

Том S3 при этом сохраняется. `docker compose down -v` также удаляет том с аудитом.

## Структура

| Каталог / файл | Назначение |
| --- | --- |
| `handlers/` | HTTP API, JSON и коды ответа |
| `services/` | Валидация, CRUD, очередь аудита и фоновый обработчик |
| `storage/` | Хранилище пользователей с `sync.RWMutex` и клиент S3 |
| `models/` | Пользователь и событие аудита |
| `middleware/`, `metrics/` | Лимитер, счётчик запросов и гистограмма задержек |
| `config/`, `main.go`, `router.go` | Настройки, запуск, маршруты и штатная остановка |

## CRUD

На новом экземпляре первый пользователь получает ID 1. Для последующих запросов
используйте ID из ответа POST или заголовка `Location`.

```sh
# Список (200, изначально [])
curl -i http://localhost:8080/api/users

# Создание (201)
curl -i -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com"}'

# Получение (200)
curl -i http://localhost:8080/api/users/1

# Обновление (200)
curl -i -X PUT http://localhost:8080/api/users/1 \
  -H 'Content-Type: application/json' \
  -d '{"name":"Bob","email":"bob@example.com"}'

# Удаление (204, без тела)
curl -i -X DELETE http://localhost:8080/api/users/1

# Удалённый пользователь (404)
curl -i http://localhost:8080/api/users/1
```

Пустое имя, некорректный email, неположительный ID, неизвестные поля JSON,
несколько JSON-значений и тело больше 1 MiB возвращают 400. ID назначает сервер;
при PUT используется ID из URL. Пробелы вокруг имени и email удаляются.

POST, PUT и DELETE отправляют событие с действием, ID, временем UTC и статусом
в очередь. Отдельная горутина записывает каждый JSON-объект в S3 под уникальным
ключом `CREATE/...json`, `UPDATE/...json` или `DELETE/...json` и логирует уведомление.
Ошибка записи логируется; повторной доставки нет. Очередь вмещает 256 событий:
при заполнении запись в очередь ожидает освобождения места. При штатном завершении
приложение ожидает завершения HTTP-запросов и обработки очереди в пределах общего
таймаута 20 секунд.

## Тесты

Обычные тесты не требуют Docker и доступа к сети:

```sh
go build ./...
go vet ./...
go test ./...
go test -race -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

В проекте 24 обычных теста с табличными сценариями и один интеграционный тест S3.
Проверяются CRUD через HTTP, валидация и ошибки, нормализация данных,
конкурентное хранилище, аудит и завершение очереди, S3-запросы через тестовый
HTTP-транспорт, конфигурация, лимитер и метрики, включая 429, 404 и 405.

Интеграционный тест проходит путь HTTP → сервис → очередь аудита → настоящий S3.
После запуска Compose:

```sh
S3_TEST_ENDPOINT=localhost:8333 go test -race -count=1 -run '^TestS3Integration$' -v .
```

Тест создаёт уникальный временный бакет и удаляет его вместе со своими объектами.
Для другого сервера доступны `S3_TEST_ACCESS_KEY`, `S3_TEST_SECRET_KEY`,
`S3_TEST_SECURE` (по умолчанию локальные ключи из Compose и `false`).

## Нагрузочные прогоны

Параметры передаются через переменные окружения Compose; перед каждым прогоном
контейнер приложения пересоздаётся. Нагрузка проверяется на GET пустого списка
пользователей. Перед первым прогоном удалите созданных
пользователей или пересоздайте приложение, как в команде ниже.

Прогон производительности:

```sh
RATE_LIMIT=1000000 RATE_BURST=100 docker compose up -d --build --force-recreate app
curl --fail --show-error --retry 30 --retry-connrefused --retry-delay 3 \
  http://localhost:8080/healthz
docker compose logs --tail=10 app
wrk -t2 -c20 -d30s http://localhost:8080/api/users
```

Критерии: Requests/sec > 1000, Latency Avg < 10 мс, отсутствие строк
`Socket errors` и `Non-2xx or 3xx responses`.

Прогон лимитера:

```sh
RATE_LIMIT=1000 RATE_BURST=100 docker compose up -d --force-recreate app
curl --fail --show-error --retry 30 --retry-connrefused --retry-delay 3 \
  http://localhost:8080/healthz
docker compose logs --tail=10 app
wrk -t2 -c20 -d10s http://localhost:8080/api/users
curl -s http://localhost:8080/metrics | grep 'http_requests_total.*status="429"'
```

Критерии: есть Non-2xx в выводе `wrk` и счётчик со `status="429"` в метриках.
Лимит общий для CRUD-маршрутов. `/healthz` и `/metrics` доступны независимо от лимита.
В логе перед прогоном должны быть нужные значения `rate` и `burst`.

Во втором прогоне общий RPS включает ответы 429. Для оценки работы лимитера
смотрите число успешных запросов: около 1000 в секунду с учётом начального burst.

## Метрики

`http_requests_total` имеет метки `method`, `endpoint`, `status`;
`http_request_duration_seconds` — `method`, `endpoint`. Для маршрутов с ID
используется шаблон `/api/users/{id}`, для ошибок маршрутизации — `unmatched`.
RPS вычисляется в Prometheus как `sum(rate(http_requests_total[1m]))`.

