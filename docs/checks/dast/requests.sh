#!/bin/bash
# Проход по стенду с токенами пользователя и сотрудника: код ответа по ролям,
# закрытые поля находки в сыром теле, номера обращений в ответе и два заголовка.
# Запуск из корня репозитория при поднятом стенде: bash docs/checks/dast/requests.sh
# Пароли учебных записей читаются из .env; пароли и токены не печатаются.
set -u
base=${PVKG_BASE_URL:-http://127.0.0.1:8080}
set -a
. ./.env
set +a
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

login_body() { # переменная с логином, переменная с паролем
	L="${!1:-$3}" P="${!2}" python3 -I -c 'import json,os; print(json.dumps({"login": os.environ["L"], "password": os.environ["P"]}))'
}

login() {
	curl -s -X POST "$base/api/auth/login" -H 'Content-Type: application/json' -d "$(login_body "$@")" |
		python3 -I -c 'import json,sys; print(json.load(sys.stdin)["token"])'
}

req() { # роль токен метод путь [тело]
	local role=$1 token=$2 method=$3 path=$4 body=${5:-}
	local args=(-s -D "$tmp/h" -o "$tmp/b" -w '%{http_code}' -X "$method" "$base$path")
	[ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
	[ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
	local code private items claims cc nosniff
	code=$(curl "${args[@]}")
	private=no
	grep -q -E 'private_marks|storage_location|гравировка ДАСТ-7|ячейка 12' "$tmp/b" && private=yes
	items=$(grep -o -E '"item_id":[0-9]+' "$tmp/b" | cut -d: -f2 | sort -n | uniq | tr '\n' ',' | sed 's/,$//')
	claims=$(grep -o -E '"claim_id":[0-9]+' "$tmp/b" | cut -d: -f2 | sort -n | tr '\n' ',' | sed 's/,$//')
	cc=$(grep -i '^cache-control:' "$tmp/h" | tr -d '\r' | cut -d' ' -f2-)
	nosniff=$(grep -i '^x-content-type-options:' "$tmp/h" | tr -d '\r' | cut -d' ' -f2-)
	printf '%-5s %-4s %-26s %s  private:%s  items:[%s]  claims:[%s]  cache-control:%s  nosniff:%s\n' \
		"$role" "$method" "$path" "$code" "$private" "$items" "$claims" "${cc:--}" "${nosniff:--}"
}

user=$(login PVKG_SEED_USER_LOGIN PVKG_SEED_USER_PASSWORD demo-user)
staff=$(login PVKG_SEED_STAFF_LOGIN PVKG_SEED_STAFF_PASSWORD demo-staff)
item='{"category":"ключи","public_description":"связка ключей","found_place":"холл","found_at":"2026-12-06T10:00:00Z","storage_location":"ячейка 12","private_marks":"гравировка ДАСТ-7"}'

req -     "" GET  /api/items
req -     "" GET  /api/claims
req -     "" GET  /api/claims/1
req user  "" POST /api/auth/login "$(login_body PVKG_SEED_USER_LOGIN PVKG_SEED_USER_PASSWORD demo-user)"
req staff "$staff" POST /api/items "$item"
id=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["item_id"])' "$tmp/b")
req user  "$user"  GET  /api/items
req user  "$user"  GET  "/api/items/$id"
req staff "$staff" GET  "/api/items/$id"
req user  "$user"  POST /api/items "$item"
req user  "$user"  GET  /api/claims
req user  "$user"  GET  "/api/claims?user_id=3"
req user  "$user"  GET  /api/claims/1
req user  "$user"  GET  /api/claims/2
req staff "$staff" GET  /api/claims
req user  "$user"  POST /api/claims/1/approve
