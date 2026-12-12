# RFC 0120: Assistant Deployment Tenant Ownership

- Status: Accepted
- Owner: Assistant API
- Approved by: Repository owner direction on 2026-12-07
- Date: 2026-12-07
- Supersedes: N/A

## Context

Assistant deployment routes authorize the caller's selected Project and deployment-management
permission, but deployment mutation services accept an arbitrary Assistant ID. Create and disable
paths archive and insert deployment rows by Assistant ID without proving that an active parent
Assistant belongs to the Principal's Organization and Project. A caller authorized in one Project
can therefore mutate deployment state for an Assistant in another Project when its ID is known.

The service also performs create, archive, audio, and provider-option writes across multiple
database calls. Create paths are not transactional, so a child-write failure can leave a partially
configured deployment.

## Decision

The Assistant deployment service will enforce parent ownership for all API, Debugger, Phone,
Webplugin, and WhatsApp create and disable mutations.

Each mutation will:

1. read the selected Organization and Project from the authenticated Principal, relying on the
   authentication and policy layers for Principal validity;
2. start one database transaction;
3. lock and select one active Assistant matching Assistant ID, Organization ID, and Project ID,
   which also rejects incomplete tenant context without a duplicate service guard;
4. perform archive, deployment, audio, and provider-option writes only after that selection; and
5. return an error and roll back every write when ownership validation or any child write fails.

The parent query remains inline in each mutation so the authorization boundary is visible in the
primary execution path. No new generic utility or ownership helper is introduced. Existing shared
deployment functions from `main`, including archive, audio persistence, and proto conversion,
remain because removing them would duplicate established behavior across multiple methods. They
must execute through the transaction-bearing context when called by a mutation.

## Contracts and Ownership

- `assistantDeploymentService` owns tenant-constrained Assistant validation and the complete
  deployment mutation transaction.
- Route policy continues to own actor, Project context, Project-token proof, and
  `project.deployments.manage`. No policy or public protobuf contract changes.
- Existing deployment tables and audit fields remain unchanged. The authenticated caller remains
  the create or update audit actor.
- Read behavior and non-deployment Assistant resources are outside this decision.

## Alternatives Rejected

- Validate only in REST and gRPC controllers: rejected because internal callers could bypass the
  check and transaction ownership would remain split.
- Validate the Assistant without Organization and Project: rejected because existence does not
  prove tenant ownership.
- Add one generic ownership helper: rejected because the security check should remain visible in
  every mutation's main flow and currently has no broader reuse requirement.
- Inline the existing archive and audio persistence functions: rejected because they predate this
  change and inlining would duplicate substantial write behavior without improving ownership.
- Check only create paths: rejected because disable paths also archive and recreate deployments by
  untrusted Assistant ID.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Same-tenant active Assistant mutations retain behavior. Missing, inactive, foreign-Organization, and foreign-Project parents now fail before deployment changes. |
| Failure and recovery | Parent lookup or any child-write failure rolls back archive and create operations. Existing callers receive the route's current error envelope. |
| Security and privacy | Cross-tenant deployment mutation is denied by exact Assistant, Organization, and Project matching at the service write boundary. No credential or option values are newly exposed. |
| Data and migration | No schema or backfill. Existing invalid cross-tenant rows are not modified by this change and require separate audit or remediation if found. |
| Concurrency and resources | The transaction locks the selected parent Assistant until mutation completes. No goroutine, timer, connection, or cache ownership changes. |
| Operations and observability | Existing callers receive generic mutation failures. This change adds no denial audit or controller logging. Database errors retain current service logging, and protected option values are not added to logs. |

## Rollout and Rollback

Deploy Assistant API normally. Stop rollout if an exact-tenant active Assistant mutation fails, a
foreign or inactive Assistant succeeds, or a failed child write leaves archived or partial state.

Rollback reverts the service and tests together. No data rollback is required because there is no
migration. If cross-tenant mutations are found in existing data, preserve audit evidence and handle
remediation separately rather than weakening the ownership check.

## Verification

Acceptance requires:

- one table-driven matrix exercises all five create and all five disable mutations independently.
  Every mutation covers exact-tenant success, zero-Organization and zero-Project tenant,
  Organization-only tenant, inactive parent, foreign Organization, and foreign Project. Every
  failure asserts that no deployment or child row changed;
- fault injection separately fails deployment audio insertion, audio-option insertion, phone
  telephony-option insertion, and WhatsApp-option insertion on their applicable create paths. It
  also fails copied audio or option insertion on applicable disable paths. Every case asserts a
  propagated error, unchanged prior status, and no replacement or child rows;
- query-shape tests for all ten mutations prove that the active parent selection includes Assistant
  ID, Organization ID, Project ID, active status, and `FOR UPDATE` before archive or insertion;
- a PostgreSQL two-connection integration test exercises overlapping create/create and
  create/disable mutations for one Assistant. It proves that the second mutation blocks until the
  first commits, then observes the committed state and leaves exactly one final nonarchived
  deployment; and
- existing audit actor and deployment response behavior remains unchanged.

Run:

```bash
go test -count=1 ./api/assistant-api/internal/services/assistant
go test -count=1 ./api/assistant-api/api/assistant-deployment
ASSISTANT_TEST_POSTGRES_DSN='<postgres-dsn>' go test -count=1 ./api/assistant-api/internal/services/assistant -run TestAssistantDeploymentMutationSerialization
git diff --check
python3 bin/validate-rfc-layout
just agent-finalize "api/assistant-api/internal/services/assistant/assistant.deployment.impl.service.go,api/assistant-api/internal/services/assistant/assistant.deployment.impl.service_test.go,rfcs/0120-assistant-deployment-tenant-ownership.md,rfcs/README.md"
```

## Review and Approval

- Challenger: Orca dispatches `ctx_0683274657bb` and `ctx_d378b3553ac8`
- Outcome: Approved
- Resolved findings: Expands coverage to an explicit ten-mutation tenant matrix; requires separate
  rollback fault injection for audio, audio-option, phone-option, and WhatsApp-option writes on
  create and disable paths; adds query-shape checks and PostgreSQL two-connection serialization
  coverage; records that denial audit logging is unchanged. No Critical or Major findings remain.
- Open questions: None
- Approval reference: Repository owner request on 2026-12-07 to add the missing ownership check
  and keep new validation logic inline
