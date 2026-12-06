# Проверка runtime-образа

6 декабря 2026 года Trivy 0.77.0 проверил пакеты базового образа и содержимое собранного образа приложения. Проверялись уязвимости, конфигурация и секреты.

В исходном `alpine:3.22.2` Trivy нашёл 131 уязвимость в 16 пакетах: 2 Critical, 29 High, 39 Medium и 61 Low. Отчёт базового образа: [alpine-3.22.2-baseline.json](alpine-3.22.2-baseline.json). Эти результаты относились к системным пакетам; в Go-бинарниках приложения уязвимостей не было.

Runtime-образ обновлён до `alpine:3.25.0`. После пересборки проверен образ `pvkg:50e7b49`, digest `sha256:40dc93ef0b30a6dfc00f0b5d505a74cd6c7eaf256bb9794c679ac3ae502264ac`, платформа `linux/amd64`. Финальный отчёт: [trivy-image-50e7b49.json](trivy-image-50e7b49.json). Trivy не сообщил об уязвимостях, проблемах конфигурации или секретах ни в базовом слое, ни в `server` и `seed-users`.

Контейнер запускается с UID 100 (`pvkg`). В `/usr/local/bin` находятся `server`, `seed-users` и `docker-entrypoint.sh`. В образ не попали `.env`, `.git`, `/src`, исходники Go, Go toolchain, `gcc`, `git` и `make`.

Команда повторной проверки:

```powershell
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v "${PWD}:/work" aquasec/trivy:0.77.0 image --scanners vuln,misconfig,secret --format json --output /work/docs/checks/image/trivy-image-50e7b49.json pvkg:50e7b49
```

Проверка не доказывает достижимость или отсутствие эксплуатации каждой уязвимости. Alpine 3.25.0 недавно выпущен; Trivy предупредил, что версия ещё не входит в его список EOL. База advisories может отставать от новых выпусков. Результат относится к собранному образу `linux/amd64` и базе Trivy на дату проверки.