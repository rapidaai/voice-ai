#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"

readonly flow_email='ci-flow-signin-rest@example.invalid'
readonly flow_password='ci-flow-signin-password'
readonly flow_token='ci-flow-signin-rest-token'
readonly flow_id='8100003'
readonly web_endpoint="${WEB_API_REST_ENDPOINT:-http://web-api:9001}"
temporary_directory=''

cleanup_data() {
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v flow_email="$flow_email" >/dev/null <<'SQL'
DELETE FROM user_auth_tokens
WHERE user_auth_id IN (SELECT id FROM user_auths WHERE email = :'flow_email');
DELETE FROM user_auths WHERE email = :'flow_email';
SQL
}

cleanup() {
  cleanup_data
  if [ -n "$temporary_directory" ]; then
    rm -rf "$temporary_directory"
  fi
}

register_flow_cleanup cleanup
temporary_directory=$(mktemp -d)
cleanup_data

psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
  -v flow_email="$flow_email" \
  -v flow_password="$flow_password" \
  -v flow_token="$flow_token" \
  -v flow_id="$flow_id" >/dev/null <<'SQL'
WITH created_user AS (
  INSERT INTO user_auths (
    id, name, email, password, status, source, created_actor_type
  ) VALUES (
    :'flow_id', 'CI REST Signin Flow', :'flow_email', md5(:'flow_password'), 'ACTIVE', 'direct', 'unknown'
  )
  RETURNING id
)
INSERT INTO user_auth_tokens (
  id, user_auth_id, token_type, token, expire_at, status, created_actor_type
)
SELECT :'flow_id', id, 'auth-token', :'flow_token', now() + interval '1 hour', 'ACTIVE', 'unknown'
FROM created_user;
SQL

request_body=$(jq -n --arg email "$flow_email" --arg password "$flow_password" \
  '{email: $email, password: $password}')
response_file="$temporary_directory/response.json"
status=$(curl --silent --show-error --connect-timeout 2 --max-time 10 \
  --output "$response_file" --write-out '%{http_code}' \
  --request POST --header 'Content-Type: application/json' \
  --data "$request_body" "$web_endpoint/v1/auth/authenticate/")

if [ "$status" != '200' ]; then
  printf 'REST signin returned HTTP %s: ' "$status" >&2
  cat "$response_file" >&2
  exit 1
fi

jq -e --arg email "$flow_email" \
  '.code == 200 and .success == true and (.authentication.user.Email // .authentication.user.email) == $email and ((.token.Token // .token.token) | length > 0)' \
  "$response_file" >/dev/null

echo 'REST signin flow passed'
