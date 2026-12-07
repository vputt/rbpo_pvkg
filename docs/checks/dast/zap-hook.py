# Хук для zap-baseline.py (ключ --hook). Сам запросов не отправляет и обход не меняет:
# перед остановкой ZAP печатает каждый отправленный запрос, был ли в нём заголовок
# Authorization (без значения) и строку статуса ответа. По этим строкам видно, какие
# маршруты ZAP фактически запросил и что ответил сервер: 200 или 401.


def zap_pre_shutdown(zap):
    for message in zap.core.messages():
        request_header = message["requestHeader"]
        request = request_header.split("\r\n", 1)[0]
        auth = "with Authorization" if "\r\nauthorization:" in request_header.lower() else "no Authorization"
        status = message["responseHeader"].split("\r\n", 1)[0]
        print(f"ZAP-REQUEST {request} [{auth}] -> {status}")
