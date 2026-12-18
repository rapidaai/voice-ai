#!/bin/sh
set -eu

readonly mode="${1:-smoke}"

case "$mode" in
  integration)
    exec /workspace/tests/integration/stack/run.sh
    ;;
  smoke)
    exec /workspace/tests/smoke/run.sh
    ;;
  telephony-callbacks)
    exec /workspace/tests/integration/telephony/callbacks/run.sh
    ;;
  flows)
    exec /workspace/tests/flows/run.sh
    ;;
  flows-nodejs)
    exec /workspace/tests/flows/run.sh nodejs
    ;;
  flows-react)
    exec /workspace/tests/flows/run.sh react
    ;;
  flows-rest)
    exec /workspace/tests/flows/run.sh rest
    ;;
  *)
    printf 'unsupported test mode: %s\n' "$mode" >&2
    exit 2
    ;;
esac
