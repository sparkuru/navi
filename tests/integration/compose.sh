#!/usr/bin/env bash
set -Eeuo pipefail

workspace=
compose=()
cleanup_workspace() {
	if ((${#compose[@]})); then
		"${compose[@]}" down --rmi local --timeout 10 || return 1
	fi
	if [[ -n "$workspace" ]]; then rm -rf -- "$workspace"; fi
}

wait_ready() {
	local attempt
	for ((attempt = 0; attempt < 40; attempt++)); do
		if curl -fs --max-time 2 --cacert "$cert" "$server/healthz" >/dev/null; then return; fi
		sleep 0.5
	done
	"${compose[@]}" logs server >&2
	return 1
}

main() {
	local tool issued token id port result
	for tool in docker openssl curl jq; do
		command -v "$tool" >/dev/null || {
			echo "Missing $tool" >&2
			return 1
		}
	done
	cd -- "$(dirname -- "$0")/../.."
	umask 077
	workspace=$(mktemp -d /tmp/navi-test.XXXXXXXX)
	trap cleanup_workspace EXIT
	export NAVI_DATA_DIR="$workspace/data" NAVI_TLS_DIR="$workspace/tls"
	mkdir -- "$NAVI_DATA_DIR" "$NAVI_TLS_DIR"
	cert="$NAVI_TLS_DIR/fullchain.pem"
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
		-subj /CN=localhost -addext subjectAltName=IP:127.0.0.1 \
		-keyout "$NAVI_TLS_DIR/privkey.pem" -out "$cert"
	NAVI_ADMIN_TOKEN=$(openssl rand -hex 32)
	NAVI_UID=$(id -u)
	NAVI_GID=$(id -g)
	port=$((20000 + RANDOM % 9000))
	export NAVI_ADMIN_TOKEN NAVI_UID NAVI_GID NAVI_BIND=127.0.0.1 NAVI_RELAY_HOST=127.0.0.1
	export NAVI_PORT="$port" NAVI_RELAY_PORTS="$((port + 1))-$((port + 2))"
	server="https://127.0.0.1:$port"
	local -a flags=(--server "$server" --ca "$cert")
	compose=(docker compose --env-file /dev/null -f compose.yaml -p "navi-test-$$")
	"${compose[@]}" up -d --build
	wait_ready
	[[ $(curl -sS --cacert "$cert" -o /dev/null -w '%{http_code}' "$server/v1/admin/tokens") == 401 ]]
	issued=$(./navi issue "${flags[@]}" --ttl 5m --note integration)
	token=$(awk '/^token:/ {print $2}' <<<"$issued")
	id=$(awk '/^id:/ {print $2}' <<<"$issued")
	[[ -n "$token" && -n "$id" ]]
	"${compose[@]}" restart server
	wait_ready
	./navi list "${flags[@]}" | grep -F "$id"
	result=$(printf '{"token":"%s"}' "$token" | curl -fsS --max-time 20 --cacert "$cert" \
		-H 'Content-Type: application/json' --data-binary @- "$server/v1/redeem")
	jq -e --argjson port "$((port + 1))" '.relay.port == $port and .relay.server == "127.0.0.1"' <<<"$result"
	./navi revoke "${flags[@]}" "$id"
	result=$(printf '{"token":"%s"}' "$token" | curl -sS --max-time 10 --cacert "$cert" \
		-H 'Content-Type: application/json' --data-binary @- -o /dev/null -w '%{http_code}' "$server/v1/redeem")
	[[ "$result" == 401 || "$result" == 410 ]]
	echo "Compose integration passed"
}

main "$@"
