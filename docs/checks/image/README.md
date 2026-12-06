# Проверка runtime-образа

6 декабря 2026 года Trivy 0.77.0 проверил уязвимости, конфигурацию и секреты в собранном runtime-образе. Для вывода использована ветка Alpine, которую знает эта версия сканера.

В исходном `alpine:3.22.2` Trivy нашёл 131 уязвимость в 16 пакетах: 2 Critical, 29 High, 39 Medium и 61 Low. Отчёт базового образа: [alpine-3.22.2-baseline.json](alpine-3.22.2-baseline.json). Этот результат относится только к пакетам ОС.

Финально проверен образ `pvkg:8b682cb` на `alpine:3.24.4`, digest `sha256:4277de199c7cd9e69ffb5e983bb2a034e26664db1732019f1f27255092814c62`, платформа `linux/amd64`. Отчёт: [trivy-image-8b682cb.json](trivy-image-8b682cb.json). Осталось 28 уязвимостей системных пакетов: 7 High, 11 Medium и 10 Low; Critical нет. В `server` и `seed-users` Trivy уязвимостей не нашёл. Ошибок конфигурации и секретов не обнаружено.

Контейнер запускается с UID 100 (`pvkg`). В `/usr/local/bin` находятся `server`, `seed-users` и `docker-entrypoint.sh`. В образ не попали `.env`, `.git`, `/src`, исходники Go, Go toolchain, `gcc`, `git` и `make`.

Команда повторной проверки:

```powershell
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v "${PWD}:/work" aquasec/trivy:0.77.0 image --scanners vuln,misconfig,secret --format json --output /work/docs/checks/image/trivy-image-8b682cb.json pvkg:8b682cb
```

Сканирование подтверждает наличие advisory в пакетах, но не достижимость уязвимого кода из приложения. BusyBox HTTP-сервер и OpenSSL QUIC-код приложением не запускаются; это не устраняет риск самих поставляемых пакетов. Текущая проверка относится только к `linux/amd64` и базе Trivy на указанную дату.

Alpine 3.25.0 не использован как основание для вывода: в Trivy 0.77.0 для него нет записи в списке дат поддержки; [код сканера](https://github.com/aquasecurity/trivy/blob/v0.77.0/pkg/detector/ospkg/alpine/alpine.go#L18-L52) содержит запись для 3.24, но не для 3.25. Следовательно, нулевой результат сканирования 3.25.0 не принимался как доказательство отсутствия известных уязвимостей.