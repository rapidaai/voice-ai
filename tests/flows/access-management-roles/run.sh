#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../report.sh"

run_flow_clients "$script_directory" 'Manage a project-token role and enforce reduced access' react
