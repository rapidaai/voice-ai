# End-to-End Flows

Flows are grouped first by user journey and then by public client. Every client directory has its own executable `run.sh`, fixture setup, assertions, and cleanup so it can run independently.

## Flow contract

`manifest.txt` is the source of truth for journey inclusion and execution order. A journey owns only its display name and supported clients in `<journey>/run.sh`. Each `<journey>/<client>/run.sh` owns that client's fixture lifecycle and invokes the public client implementation. Shared fixture code belongs in `project-fixture.sh` only when multiple journeys require the same pre-existing project. Onboarding and project lifecycle fixtures remain local because project creation is the behavior under test.

Use this order in every client runner:

1. Export deterministic fixture values and configurable service or database hosts.
2. Source `process-lifecycle.sh` and register the client cleanup function.
3. Clean stale fixture state, then seed prerequisites.
4. Exercise SDK commands through `run_flow_process` with a bounded timeout, or
   bound every REST request directly.
5. Assert the public response in the client implementation.
6. Assert persistent side effects from the runner when the response alone is insufficient.
7. Let the registered cleanup remove all fixture state.

Fixture identifiers must be flow-specific and repeatable. Use reserved `.invalid` email addresses, never real recipients. Database access must use `${FLOW_POSTGRES_HOST:-postgres}`. Service endpoints must retain their existing environment override. A test must not depend on data created by another flow or leave persistent data behind.

The process lifecycle sends `TERM` to the active process tree and sends `KILL`
after five seconds if it does not stop. Cleanup ignores repeated cancellation
signals, applies PostgreSQL connection, lock, and statement deadlines, and is
terminated after 30 seconds. Set `FLOW_PROCESS_TERMINATION_TIMEOUT_SECONDS` or
`FLOW_CLEANUP_TIMEOUT_SECONDS` to a positive integer only when a slower local
environment requires a different deadline. Cleanup failures and forced
termination are written to stderr.

To add or extend a flow:

1. Add the journey directory and its standard journey `run.sh`.
2. Add one directory per supported client with an executable `run.sh`.
3. Add the journey to `manifest.txt` in its required execution order.
4. Update the matrix below and document any intentional API limitation.
5. Run `just ci-flow-contract`, then the affected client suite.

`just ci-flow-contract` enforces the manifest, React coverage for every journey, standard journey declaration, declared client directories, cleanup traps, bounded calls, configurable PostgreSQL host, valid JavaScript, unique numeric fixture identifiers, reserved `.invalid` email addresses, and shared fixture execution order. Regression cases verify that malformed flows fail the contract. It runs in repository validation and as part of `just ci-check`, so structural drift fails CI.

Current matrix:

| Flow | Node.js SDK | React SDK | REST |
| --- | --- | --- | --- |
| Sign in | Yes | Yes | Yes |
| Request a password reset, set a password, and reject an invalid reset token | Yes | Yes | Not available |
| Reject invalid credentials, unauthorized project access, missing permission, and invalid identifiers | Not available | Yes | Yes |
| Sign up, create organization, create project | Yes | Yes | Not available |
| Read and update the user profile, authorize a session, and change a password | Yes | Yes | Not available |
| Read and update organization settings with cross-organization rejection | Yes | Yes | Not available |
| Invite, list, change the role of, and remove an organization member | Yes | Yes | Not available |
| Read and update notification settings | Not available | Yes | Not available |
| Create, get, list, update, manage membership, and archive a project | Not available | Yes | Not available |
| Create, update, reduce, enforce, and archive a project-token role | Not available | Yes | Not available |
| Create assistant | Yes | Yes | Yes |
| Create, get, list, update, version, and archive assistant | Yes | Yes | Not available |
| Create, get, list, update, and archive assistant tools and configurations | Yes | Yes | Configurations only |
| List and inspect recorded assistant tool executions with observer-role enforcement | Yes | Yes | Not available |
| Create, read, list, update, tag, link, and unlink knowledge bases | Yes | Yes | Not available |
| Create model, AgentKit, WebSocket, and AgentFlow providers | Yes | Yes | Yes |
| Create, list, update, tag, configure retry and cache, version, and deploy endpoint | Not available | Yes | Not available |
| Create an automation key, invoke a deployment, and inspect endpoint and integration audit logs | Not available | Yes | Not available |
| Create, list metadata, read, and reject disabled provider-credential operations | Yes | Yes | Not available |
| Stream a text conversation, persist messages and metrics, and inspect and retry HTTP logs | Yes | Yes | Not available |
| Authenticate an inbound telephony webhook, replay context authentication, and enforce one WebSocket claim | Not available | Yes | Not available |
| Create, get, list, and disable a phone deployment, place single and bulk outbound calls, then inspect its conversation and observability | Yes | Yes | Deployment and calls only |
| Create, get, list, authorize, and disable API, debugger, web-plugin, and WhatsApp deployments | Yes | Yes | Read lifecycle |

Unless noted below, every assistant flow runs once with a personal access token and once with the project's `x-api-key`. SDK clients use `ConnectionConfig.WithPersonalToken` and `ConnectionConfig.WithSDK`; REST clients send the corresponding authentication headers directly.

The authorization boundary flow rejects invalid personal tokens and project API keys, cross-project access, users without project permission, and invalid or nonexistent resource identifiers. React exercises these cases through the released SDK and REST verifies the corresponding HTTP status contract. Both variants assert that rejected writes create no assistant records.

The access-management role flow exercises every Access Management API through built-in and custom Project-token roles. It verifies built-in immutability, including the custom-only reduction endpoint's not-found response, project-key mutation rejection, management-key read access, two-phase permission reduction against an active key, retained project-read access, assignment-safe role archival, key revocation, and persisted archival state.

The account and organization flows cover the remaining user, organization, membership, password, and notification APIs. Password recovery verifies valid and invalid tokens, but does not claim one-time-token semantics because the current service permits a recovery token to be reused. Notification persistence is verified in PostgreSQL because the current response projection omits the stored event type.

The Node assistant lifecycle covers both authentication modes. Its React variant uses a personal access token because the current web proxy rejects project API-key scope for provider listing, detail updates, version updates, and deletion. React also verifies that `observer_client` cannot create, update, version, attach providers to, or delete an assistant.

The assistant components flow covers tools, storage, analysis, authentication, webhook, and telemetry. Node covers tools with both authentication modes; configuration operations and the React web proxy currently allow personal access tokens only. React verifies observer-role denials for tool and configuration create, update, and delete.

The REST assistant-components client covers configuration create, detail, list, update, and delete with both personal and project-key authentication. Assistant tool CRUD has no registered REST routes.

The assistant tool-log flow reads a deterministic recorded execution because tool logs have no public write API. It covers list and detail responses with user and `observer_client` authentication, plus denials for `runtime_invoker`.

The knowledge-base flow covers knowledge create, detail, list, update, tags, assistant links, empty document lists, read permissions, and write denials. Successful document upload, indexing, segment reads, and knowledge-log reads require document-api and OpenSearch, which the flow CI stack does not run. Those routes receive authorization-denial coverage without claiming a successful document pipeline.

The endpoint lifecycle flow uses a personal access token because endpoint creation does not currently allow the SDK authentication scope. The project API key invocation flow seeds isolated runtime fixture state, creates an `automation_client` key through the API, creates the endpoint deployment with a personal token, and invokes it with the new key. The active automation key is denied audit access because it lacks `project.audit.read`, while an `observer_client` key reads the same audit list and detail. After revocation, another automation-key invocation is rejected before reaching the provider. The flow also verifies endpoint logs, disabled audit metadata mutation, and unchanged persisted metadata.

Endpoint audit timestamps currently encode the database wall clock as UTC. The invocation flow accepts the raw or local-offset representation while still requiring the timestamp to fall inside the invocation window.

The REST provider flow creates one assistant per provider because the REST surface accepts providers during assistant creation. The SDK flows additionally verify attaching providers to an existing assistant.

The onboarding flow has no REST variant because organization and project creation are currently exposed through gRPC and gRPC-web only.

The project lifecycle flow verifies member read access and denial of member create, update, access-management, and archive operations. It verifies owner archival through the success envelope and persisted project state. `ArchiveProjectResponse.id` remains at its default zero value because the current server response builder writes a `data` field that is not part of that protobuf response.

The provider-credential flow verifies creation, secret-free metadata listing, and secret retrieval with user and full-access project credentials. It verifies observer denial for creation, listing, and secret retrieval, plus unauthenticated rejection and disabled delete and OAuth retrieval on both SDK boundaries. Rejected deletion leaves the credential active. Vault credential updates are not included because the current Vault service and released SDKs do not expose an update operation.

The text-conversation flow executes a real streamed AssistantTalk turn through a mock custom LLM and webhook receiver. It verifies persisted user and assistant messages, message metrics, assistant and project message lists, HTTP-log list and detail, retry side effects, and observer, automation, and runtime-role denials. The service currently emits the resume webhook for a newly created gRPC conversation; the flow accepts begin or resume so it remains valid when that production behavior is corrected.

The telephony WebSocket authentication flow creates an Asterisk phone deployment and exercises the inbound webhook with missing, invalid, observer, and full-access project credentials. It verifies that the public callback has no incoming credential but restores the stored principal, the first media WebSocket atomically claims the context, and a second media WebSocket is closed. The context UUID is the current public callback and media capability. This flow does not claim provider-signature validation, context expiry, or revocation behavior because those controls are not currently implemented.

The phone-deployment flow verifies detail and list reads with user, full-access project, and `observer_client` authentication. The observer key can read deployments but cannot create or disable them, initiate single or bulk calls, or write conversation metrics. After placing a real outbound call, Node and React cover both Assistant and Talk conversation lists, message lists, conversation detail, assistant dashboard, and successful full-access conversation metric creation. React also covers project dashboard and telemetry through the web boundary. The new phone conversation intentionally has no messages, so message metric creation belongs to the text-conversation flow. REST covers its exposed create, detail, list, single-call, bulk-call, and observer-denial routes because conversation, observability, metric, dashboard, and disable RPCs have no registered REST routes.

The deployment lifecycle flow applies the same authorization and history checks to API, debugger, web-plugin, and WhatsApp deployments. Node and React cover every create, detail, list, and disable RPC. REST covers every exposed create, detail, and list route; disable operations are not registered on the REST router.

Some registered APIs are intentionally not represented as direct user flows. Unified provider Chat, StreamChat, Embedding, and Reranking accept only signed internal-service delegation; Chat and StreamChat are exercised through assistant runtime flows, while Embedding and Reranking depend on the unavailable document pipeline. VerifyToken is service-only. ProductUsageService and ProjectDashboardAnalyticsService are registered, but their generated clients are not exposed through the released SDK package index or connection configuration; usage creation and project analytics are exercised transitively by runtime and public-dashboard flows. Product-usage reads therefore remain blocked on the released client surface. BillingService itself is not registered. UpdateBillingInformation is registered, but its current handler returns a nil response and cannot complete a success flow; the organization-membership flow still verifies its permission denial. The web proxy authorizes ForkEndpoint, while endpoint-api disables it and returns unimplemented. Provider credential verification is policy-disabled. Social OAuth callbacks, live WebRTC media, and telephony-provider callbacks require external provider protocols rather than the deterministic flow stack. Connector APIs are excluded from this test scope.

Run all flows locally with:

```sh
just flows
```

Run one SDK integration suite against services already listening on the local
development ports:

```sh
just test-integration-node
just test-integration-react
```

Pass a manifest journey name to run only that journey:

```sh
just test-integration-node assistant-components
just test-integration-react assistant-components
```

Local SDK dependencies are installed into private immutable directories and
atomically published by the flow lockfile checksum. Interrupted installations
never become the active cache entry. Set `FLOW_DEPENDENCY_CACHE_DIR` to choose a
different private cache directory. React SDK request and response logging is
disabled by default; set `FLOW_SDK_DEBUG=true` only when the full trace is
required. The Node SDK's similarly named constructor flag selects insecure
local gRPC transport and must remain enabled for the plaintext development ports.

Set `FLOW_POSTGRES_HOST`, `WEB_API_ENDPOINT`, `ASSISTANT_API_ENDPOINT`,
`WEB_API_REACT_ENDPOINT`, and `ASSISTANT_API_REACT_ENDPOINT` to override the
localhost defaults provided by these recipes. When the assistant API runs in a
container, set `FLOW_ARI_HOST` to a host address that the container can reach.
Set `FLOW_MOCK_HOST` the same way when the integration API cannot reach the flow
runner's automatically detected address for the project API key invocation flow.

CI runs each client independently with:

```sh
just ci-flows-node
just ci-flows-react
just ci-flows-rest
```

`just ci-flows` remains the combined local CI entry point. In GitHub Actions,
each client suite is divided into two isolated shards. `FLOW_SHARD_INDEX` and
`FLOW_SHARD_TOTAL` select a deterministic manifest subset and default to `1`.
CI sets `FLOW_DEFAULT_EXCLUDED_JOURNEYS` to omit the Knowledge journey because
its successful service path requires OpenSearch, which is not part of the flow
stack. Explicitly naming that journey still runs it for targeted environments.
Flow/client combinations are shown in collapsible log groups, unsupported
clients are reported explicitly, durations appear in the result table, and
every shard uploads its report artifact. After all shards finish, the summary
job publishes one table containing every flow/client status and duration, then
uploads the combined table. On same-repository pull requests, the job also
creates or updates one PR comment containing the table. Fork pull requests keep
the Actions summary because GitHub does not grant their token comment-write
permission. Failures also emit an annotation with the exact flow and client.
