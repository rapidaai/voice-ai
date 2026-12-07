#!/usr/bin/env bash
set -Eeuo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)
migration_dir="$repo_root/api/endpoint-api/migrations"
container_name="rapida-endpoint-log-audit-${RANDOM}-$$"

cleanup() {
  docker rm --force "$container_name" >/dev/null 2>&1 || true
}
trap cleanup EXIT HUP INT TERM

run_sql() {
  docker exec -i "$container_name" psql -v ON_ERROR_STOP=1 --username postgres --dbname endpoint_test
}

query() {
  docker exec "$container_name" psql -v ON_ERROR_STOP=1 --username postgres --dbname endpoint_test --tuples-only --no-align --command "$1"
}

expect_rejected() {
  description=$1
  sql=$2
  if query "$sql" >/dev/null 2>&1; then
    printf '%s was accepted unexpectedly\n' "$description" >&2
    exit 1
  fi
}

docker run --detach --name "$container_name" \
  --env POSTGRES_PASSWORD=endpoint_test \
  --env POSTGRES_DB=endpoint_test \
  postgres:15-alpine@sha256:fe0737ba566a2c5b2a28f34433c0a423261900ec17b9bf7ad115e1aae7e57f1b >/dev/null

ready_checks=0
for _ in $(seq 1 30); do
  if query "SELECT 1" >/dev/null 2>&1; then
    ready_checks=$((ready_checks + 1))
    if [ "$ready_checks" -eq 2 ]; then
      break
    fi
  else
    ready_checks=0
  fi
  sleep 1
done
test "$ready_checks" -eq 2

for version in 000001 000002 000003 000004 000005 000006; do
  run_sql <"$migration_dir/${version}"_*.up.sql
done

run_sql <<'SQL'
INSERT INTO public.endpoint_logs (
    id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id
) VALUES (1, 'SDK', 10, 20, 30, 40);
SQL

run_sql <"$migration_dir/000007_complete_endpoint_log_audit_actor_identity.up.sql"

test "$(query "SELECT created_actor_type || ':' || COALESCE(created_actor_id::text, 'null') FROM public.endpoint_logs WHERE id = 1")" = "unknown:null"
test "$(query "SELECT column_default IS NULL FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'endpoint_logs' AND column_name = 'created_actor_type'")" = "t"
test "$(query "SELECT is_nullable FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'endpoint_logs' AND column_name = 'created_actor_type'")" = "NO"
test "$(query "SELECT count(*) FROM pg_constraint WHERE conrelid = 'public.endpoint_logs'::regclass AND conname IN ('audit_created_actor_pair', 'audit_updated_actor_pair') AND convalidated")" = "2"

query "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id) VALUES (2, 'SDK', 10, 20, 30, 40, 'user', 1)" >/dev/null
query "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type, updated_actor_id) VALUES (3, 'SDK', 10, 20, 30, 40, 'project', 2, 'project', 2)" >/dev/null

expect_rejected "omitted creation actor" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id) VALUES (9, 'SDK', 10, 20, 30, 40)"
expect_rejected "unknown creation actor with an ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id) VALUES (10, 'SDK', 10, 20, 30, 40, 'unknown', 1)"
expect_rejected "durable creation actor without an ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type) VALUES (11, 'SDK', 10, 20, 30, 40, 'user')"
expect_rejected "zero creation actor ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id) VALUES (12, 'SDK', 10, 20, 30, 40, 'user', 0)"
expect_rejected "negative creation actor ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id) VALUES (13, 'SDK', 10, 20, 30, 40, 'user', -1)"
expect_rejected "unsupported creation actor" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id) VALUES (14, 'SDK', 10, 20, 30, 40, 'guest', 1)"
expect_rejected "unknown update actor" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type) VALUES (15, 'SDK', 10, 20, 30, 40, 'user', 1, 'unknown')"
expect_rejected "durable update actor without an ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type) VALUES (16, 'SDK', 10, 20, 30, 40, 'user', 1, 'project')"
expect_rejected "update actor ID without a type" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_id) VALUES (17, 'SDK', 10, 20, 30, 40, 'user', 1, 2)"
expect_rejected "zero update actor ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type, updated_actor_id) VALUES (18, 'SDK', 10, 20, 30, 40, 'user', 1, 'project', 0)"
expect_rejected "negative update actor ID" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type, updated_actor_id) VALUES (19, 'SDK', 10, 20, 30, 40, 'user', 1, 'project', -1)"
expect_rejected "unsupported update actor" "INSERT INTO public.endpoint_logs (id, source, project_id, organization_id, endpoint_id, endpoint_provider_model_id, created_actor_type, created_actor_id, updated_actor_type, updated_actor_id) VALUES (20, 'SDK', 10, 20, 30, 40, 'user', 1, 'guest', 2)"

if run_sql <"$migration_dir/000007_complete_endpoint_log_audit_actor_identity.down.sql" >/dev/null 2>&1; then
  printf 'populated rollback succeeded unexpectedly\n' >&2
  exit 1
fi
test "$(query "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'endpoint_logs' AND column_name = 'created_actor_type'")" = "1"

query "DELETE FROM public.endpoint_logs" >/dev/null
run_sql <"$migration_dir/000007_complete_endpoint_log_audit_actor_identity.down.sql"
test "$(query "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'endpoint_logs' AND column_name IN ('created_actor_type', 'created_actor_id', 'updated_actor_type', 'updated_actor_id')")" = "0"

printf 'endpoint log audit migration verification passed\n'
