# Cross-Service Tests

This directory owns repository-wide test infrastructure and suites that exercise more than one service. Package-level tests remain beside the code they verify.

## Ownership

- `runner/` builds the shared CI test-runner image and dispatches its supported modes.
- `smoke/` checks the released REST and SDK surfaces with a compact authentication matrix.
- `integration/stack/` checks migrations, service readiness, routing, and UI delivery across the complete stack.
- `integration/telephony/` checks provider callback persistence and failure semantics.
- `integration/migrations/` owns targeted migration contract checks that run outside the shared stack runner.
- `flows/` runs complete user journeys through the released Node.js SDK, React SDK, and REST clients.
- `agent_tooling/` verifies repository agent policies and hooks on the host.

The runner owns no assertions. Each suite owns its fixtures, assertions, cleanup, and failure behavior.

## Commands

Run the structural and shell contracts without starting the service stack:

```sh
just ci-flow-contract
bash just/shellcheck.sh
bash just/ci-github-actions.sh
bash just/ci-service-boundaries.sh
```

Run the container suites through their stable entry points:

```sh
just ci-integration
just ci-smoke
just ci-telephony-callbacks
just ci-flows-node
just ci-flows-react
just ci-flows-rest
```

See `flows/README.md` for journey selection, local SDK execution, sharding, fixtures, and reports.
