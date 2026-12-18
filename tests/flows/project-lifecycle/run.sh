#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../report.sh"

run_flow_clients "$script_directory" 'Create, list, update, manage membership, and archive a project' react
