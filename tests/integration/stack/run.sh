#!/bin/sh
set -eu

readonly readiness_key='PSQL psql://postgres:5432'

temporary_directory=$(mktemp -d)
trap 'rm -rf "$temporary_directory"' EXIT HUP INT TERM

retry_json() {
  retry_name=$1
  retry_url=$2
  retry_filter=$3
  retry_attempts=60

  while [ "$retry_attempts" -gt 0 ]; do
    if curl --fail --silent --show-error --connect-timeout 2 --max-time 5 "$retry_url" \
      | jq -e "$retry_filter" >/dev/null 2>&1; then
      printf '%s passed\n' "$retry_name"
      return
    fi
    retry_attempts=$((retry_attempts - 1))
    sleep 1
  done

  printf '%s failed: %s\n' "$retry_name" "$retry_url" >&2
  return 1
}

check_migration() {
  service=$1
  database=$2
  migration_directory=$3
  expected_version=$(find "$migration_directory" -type f -name '*.up.sql' \
    | sed -E 's#.*/0*([0-9]+)_.*#\1#' \
    | sort -n \
    | tail -n 1)
  state=$(psql -v ON_ERROR_STOP=1 -h postgres -U rapida_user -d "$database" -Atc \
    "SELECT version || '|' || dirty FROM schema_migrations LIMIT 1")
  version=${state%%|*}
  dirty=${state##*|}

  if [ "$version" != "$expected_version" ] || [ "$dirty" != "false" ]; then
    printf '%s migration state is version=%s dirty=%s; expected version=%s dirty=false\n' \
      "$service" "$version" "$dirty" "$expected_version" >&2
    return 1
  fi
  printf '%s migration passed at version %s\n' "$service" "$version"
}

check_http_route() {
  path=$1
  expected_status=$2
  body_file="$temporary_directory/http-body"
  header_file="$temporary_directory/http-headers"
  status=$(curl --silent --show-error --output "$body_file" --dump-header "$header_file" \
    --write-out '%{http_code}' "http://nginx:8080$path")

  if [ "$status" != "$expected_status" ]; then
    printf 'nginx route %s returned HTTP %s; expected %s\n' "$path" "$status" "$expected_status" >&2
    return 1
  fi
  if grep -qi '<html' "$body_file"; then
    printf 'nginx route %s incorrectly returned the UI fallback\n' "$path" >&2
    return 1
  fi
  printf 'nginx route %s passed\n' "$path"
}

check_grpc_route() {
  path=$1
  expected_owner=$2
  body_file="$temporary_directory/grpc-body"
  header_file="$temporary_directory/grpc-headers"
  request_file="$temporary_directory/grpc-request"
  printf '\000\000\000\000\000' > "$request_file"
  status=$(curl --silent --show-error --output "$body_file" --dump-header "$header_file" \
    --write-out '%{http_code}' --request POST \
    --header 'Content-Type: application/grpc-web+proto' \
    --header 'x-grpc-web: 1' \
    --data-binary "@$request_file" "http://nginx:8080$path")

  if [ "$status" != 200 ]; then
    printf 'nginx gRPC-Web route %s returned HTTP %s; expected 200\n' "$path" "$status" >&2
    return 1
  fi
  grpc_status=$(sed -n 's/^[Gg]rpc-[Ss]tatus: *//p' "$header_file" | tr -d '\r' | tail -n 1)
  if [ -z "$grpc_status" ] || [ "$grpc_status" = 12 ]; then
    printf 'nginx gRPC-Web route %s was not handled by %s; gRPC status %s\n' \
      "$path" "$expected_owner" "${grpc_status:-missing}" >&2
    return 1
  fi
  if grep -qi '<html' "$body_file"; then
    printf 'nginx gRPC-Web route %s incorrectly returned the UI fallback\n' "$path" >&2
    return 1
  fi
  printf 'nginx gRPC-Web route %s was handled by %s\n' "$path" "$expected_owner"
}

check_ui() {
  direct_ui="$temporary_directory/ui.html"
  nginx_ui="$temporary_directory/nginx.html"
  curl --fail --silent --show-error --retry 30 --retry-all-errors --retry-delay 1 \
    --max-time 5 http://ui:3000/ > "$direct_ui"
  curl --fail --silent --show-error --retry 30 --retry-all-errors --retry-delay 1 \
    --max-time 5 http://nginx:8080/ > "$nginx_ui"

  grep -qi '<div id="root"' "$nginx_ui"
  asset=$(grep -Eo "/static/[^\"']+\.(js|css)" "$nginx_ui" | head -n 1)
  if [ -z "$asset" ]; then
    echo 'nginx UI response contains no static asset' >&2
    return 1
  fi
  curl --fail --silent --show-error --max-time 10 "http://nginx:8080$asset" >/dev/null

  check_http_route /v1/__smoke__ 403
  check_http_route /oauth/__smoke__ 403
  check_grpc_route /dashboard_api.DashboardService/GetProjectDashboard web-api
  check_grpc_route /talk_api.TalkService/GetAllAssistantConversation assistant-api

  ui_route="$temporary_directory/nginx-ui-route.html"
  curl --fail --silent --show-error --max-time 5 http://nginx:8080/__ui_smoke__ > "$ui_route"
  grep -qi '<div id="root"' "$ui_route"

  retry_json 'nginx web-api health proxy' 'http://nginx:8080/healthz/' \
    '.code == 200 and .success == true and .data.healthy == true'
  printf 'ui and nginx smoke tests passed\n'
}

redis_response=$(redis-cli -h redis ping)
if [ "$redis_response" != 'PONG' ]; then
  printf 'redis integration check failed: %s\n' "$redis_response" >&2
  exit 1
fi
pg_isready -h postgres -U rapida_user -d web_db

check_migration web-api web_db /workspace/migrations/web-api
check_migration integration-api integration_db /workspace/migrations/integration-api
check_migration endpoint-api endpoint_db /workspace/migrations/endpoint-api
check_migration assistant-api assistant_db /workspace/migrations/assistant-api

for service in web-api:9001 integration-api:9004 endpoint-api:9005 assistant-api:9007; do
  service_name=${service%%:*}
  port=${service##*:}
  retry_json "$service_name health" "http://$service_name:$port/healthz/" \
    '.code == 200 and .success == true and .data.healthy == true'
  retry_json "$service_name readiness" "http://$service_name:$port/readiness/" \
    ".code == 200 and .success == true and .data[\"$readiness_key\"] == true"
done

check_ui
echo 'All service integration checks passed'
