#!/bin/sh
set -eu

export FLOW_FIXTURE_ID='8500102'
export FLOW_PROJECT_ID='8501102'
export FLOW_EMAIL='ci-flow-organization-membership-nodejs@example.invalid'
export FLOW_TOKEN='ci-flow-organization-membership-nodejs-token'
export FLOW_ORGANIZATION='CI Organization Membership Node Organization'
export FLOW_PROJECT='CI Organization Membership Node Project'

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

register_flow_cleanup cleanup_project_fixture
seed_project_fixture

run_flow_process timeout 30s node "$script_directory/organization-membership.js"
