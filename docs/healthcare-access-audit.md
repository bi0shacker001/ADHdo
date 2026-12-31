# Healthcare access audit - qualification candidate

This is an opt-in ADHdo capability, not a HIPAA certification, not the upstream
licensed audit feature, and not ready for sensitive production data. Configure
healthcare.enabled=true and healthcare.auditfile with the absolute path of an
existing mode-0600 regular local file in a private operator-controlled directory.
Disable service.enablelinksharing, service.enablecaldav, webhooks.enabled,
plugins.enabled, sentry.enabled and sentry.frontendenabled before starting; incompatible configurations
or invalid audit sink prevent webserver startup. Normal mode retains ordinary
features and the upstream audit entitlement checks unchanged.

This independent ledger records request attempt before executing the handler,
and the response status plus eligible authenticated actor/credential reference,
route template and numeric route object IDs before admitting headers or bytes.
A signed user claim on a rejected request is labelled separately; an unauthenticated
attempt need not have an actor. No bodies, search terms, raw URI, cookies,
credentials, titles, notes, or external error text enter this ledger. A response
admission is not evidence that a browser received the response. A storage failure
before the handler refuses it; a failure after the handler denies the response,
but cannot undo a database mutation which already committed. The attempt remains
in the ledger and requires reconciliation, rather than pretending no mutation
occurred. Health indicates a sink failure until the operator restores the sink
and a successful append proves recovery.

The wrapper does not buffer uploads or response bodies and therefore does not
add a second large in-memory buffer. It does synchronous writes and fsync, which
adds latency and creates a storage/availability dependency. Configure request
limits, rate limits and disk alarms; test actual workload and concurrent requests.
One process serializes writes; this is NOT a shared-filesystem cluster ledger.
No raw writer exposure or stream upgrade through the wrapper. DAV, Atom, MCP,
WebSocket, debugging and export routes are rejected in healthcare mode until
they have audited protocol handling. In particular export remains blocked in
healthcare mode because archived shared permissions cannot yet be revalidated;
ordinary mode requires current local password plus enabled TOTP on both request
and download, uses the existing per-account reauthentication throttle, refuses
delegated API-token export access, and enforces expiry. Sensitive downloads use
no-store cache control. No credentials or export bodies enter the independent
healthcare denied-request ledger. External
provider exports are denied in both modes until a genuine fresh IdP proof exists.
Do not remove this restriction until both request and download validate step-up
and snapshot access/revocation.

Link sharing must be disabled in healthcare mode. A link-share token issued
before that is not accepted by the v1 or v2 API, and neither the v1 nor the v2
renewal endpoint (`POST /api/v{1,2}/user/token`) issues a new one while link
sharing is disabled; both answer 401 and the ledger records the refusal without
the token. Project user and team shares, and their removal, remain permitted
but are not receipted mutations; removal is enforced by the normal per-request
permission lookup. Before enabling healthcare mode, the operator must review
existing user, team and link shares and revoke any that should not carry over.

Healthcare-mode operational HTTP logs omit remote IP, user agent and reflected
errors; the independent ledger remains authoritative for access events.

The application never silently removes audit history. The operator must arrange
retention based on the applicable risk/records policy, independently durable
append-only collection, access restrictions, disk capacity and monitoring.
Rotation requires a new private regular file at the configured path before it
can accept new events; missing path refuses requests. Test rotation, restoring,
multiple concurrent requests, full disk, partial write, crash/restart and
reconciliation. The existing file append+fsync protects against process loss,
not a dishonest host owner, filesystem failure or tampering; external immutable
collection is complementary. The four v2 task-collection GET variants (all tasks, project, project view,
and grouped buckets) additionally record the actual top-level persisted task IDs
on the response page, after authorization and before response admission. Empty
pages record an empty list; denials do not claim a collection. A successful
supported response with missing capture is suppressed. This does not attribute
expanded related records, other collection types, v1 task lists, or claim
delivery. The single v2 task-create POST now inserts a separate minimal reconciliation
receipt into the exact same database transaction as task creation, before commit.
The receipt stores the generated request ID, authenticated actor ID, actual task/project
IDs, and staging timestamp; its presence after commit proves task creation committed.
No task payload or credentials, no foreign-key cascade, no receipt deletion path.
The response-admission event distinguishes a confirmed commit from "not_confirmed",
which is not a claim of rollback. A missing receipt rolls back that create. If
receipt staging was successful but commit outcome is ambiguous, or file audit fails
after staging/commit, the response is 409 (not a retryable 503), includes the opaque
X-ADHdo-Audit-Request-ID and reconciliation indicator, and suppresses sensitive bytes
on sink failure. The operator must reconcile before retry, not blindly repeat POST.
There is no automatic server retry or exactly-once client guarantee: manually
repeating a POST with no idempotency key may still create another task. The v2 single-task PUT/update, PATCH, DELETE/soft-trash and POST/restore routes now use
separate same-session task-change receipts. The receipt stores the generated
request ID, actor, actual task ID, actual resulting project ID and operation;
no request body or task text. A native PATCH runs Huma's existing authenticated
GET and internal PUT; a private request context correlates the outer PATCH and
internal PUT to one receipt, not separate commits. No-op PATCH returns the
existing 304 and records not_modified without a receipt; failed permissions
or validation do not manufacture a receipt or claim rollback. Update/delete/restore
receipt insert failures roll back the mutation, and a postcommit file audit
failure refuses sensitive bytes with 409/reconciliation, as for create.

Project creation via POST /api/v2/projects also records the server-assigned
project ID, owner ID, parent ID (zero for a root), authenticated actor ID and
opaque request ID in a separate metadata-only receipt table within the same
database transaction as the project, counter, ancestors, default views and
backlog. Permission and validation denials have no receipt. Receipt failure rolls
back the entire create and its pending events. If a commit is ambiguous, or if
the independent file audit fails after a committed create, the response gives
409 and the same X-ADHdo-Audit-Request-ID plus
X-ADHdo-Reconcile-Before-Retry. Refresh the project list first; an authorized
operator can reconcile the request ID against the receipt table. Do not retry
blindly: there is no idempotency guarantee. The old PUT /api/v1/projects
creation route is refused only in healthcare mode. Indirect project creation during onboarding and other project mutations
remain outside this single-route transaction guarantee.

Ordinary metadata updates of one existing real project via v2 PUT or PATCH
also use a same-transaction metadata-only receipt (authenticated actor, persisted
project, owner and parent IDs, PUT/PATCH operation and opaque request ID). The
outer PATCH and trusted internal PUT correlate to a single receipt; a genuine
304 no-op has no receipt. Receipt insert failure rolls back project changes and
pending events. On ambiguous commit or postcommit file audit failure reconcile
by the existing request ID and current project state before retrying (409;
X-ADHdo-Reconcile-Before-Retry). No title, description, identifier, payload,
credential or other user text is copied into the receipt or access ledger.

Healthcare mode refuses v1 project updates, saved-filter pseudo-project edits
through the project route, archive/unarchive changes that can affect descendant
projects, reparenting (changes inherited access), and positions that would
trigger sibling-position healing. The model refuses these before mutation, even
where the caller would normally have permission. Use a valid finite position at
least 0.1 for a metadata PUT; normal PATCH preserves the current position. If
an existing position already requires healing, its PATCH is refused until an
audited repair is available.
Ordinary mode retains native reparenting, archiving and positioning behavior.
Subtree delete/trash/restore/permanent deletion remain refused. This does not
qualify other project-related settings, shares, background uploads or saved-filter
routes; those are independent mutation families.

Self-settings writes (`POST /api/v1/user/settings/general`, `PUT` and `PATCH`
`/api/v2/user/settings/general`) now insert one metadata-only receipt for the
actual authenticated account in the same transaction as the update. This covers
current task-support profile save and reset, without recording profile answers,
field names, values, or whether a particular wellbeing setting exists. An
unchanged merge-PATCH returns 304 without claiming a receipt. Receipt insertion
failure rolls back settings; a lost post-commit audit response is suppressed
with 409 and its opaque reconciliation ID (read current settings and reconcile
rather than blindly retrying). Both APIs retain their normal behavior outside
healthcare mode. The capture is limited to authenticated self-settings, not
other account mutations, administrative changes or independent data processing.

Imports are unavailable in healthcare mode until their bulk transactions and
background execution have complete audited receipt coverage. The file, CSV
detect/preview/import, OAuth authorization and credential-based migration
requests are refused at the HTTP audit boundary before their provider or file
handlers run. The instance advertises no available import providers. Existing
authenticated per-user migration status reads remain available. Independent
service guards also refuse OAuth state creation, new claims, provider credential
checks, staged upload storage/opening, event admission and final structure
insertion. Ordinary mode is unchanged.

When enabling healthcare mode on an existing deployment, stop all ordinary-mode
application and queue workers first; this is not a live mode switch. Healthcare
workers do not register migration listeners. A delivered legacy migration event
is refused before deserialization or access to its upload, without reporting
success or modifying its existing claim. Staged uploads and their status rows
are preserved; automatic import upload cleanup is paused in healthcare mode.
Operators must reconcile any old running/queued claims and stored uploads under
the approved retention policy before admitting a future audited import. Do not
disable healthcare mode merely to force imports or purge these files. This is a
limited retention hold, not proof every queue implementation durably retains
previously queued events. No old migration is claimed completed or resumed.

Healthcare mode refuses task-writing v1 and unqualified v2 task routes (bulk,
attachments, comments, relations, personal effort, position, unqualified trash operations,
permanent deletion, and other task-route variants) rather than permit a bypass
of the limited transaction boundary. Project subtree trash, restore, permanent deletion and empty-trash also
refuse before dispatch. Automatic task and project trash expiry is paused in
healthcare mode, including previously trashed records, until audited permanent
purge is implemented. This is a retention hold, not an indefinite-retention
policy; operators must not disable healthcare mode to effect a purge. The current
trash countdown UI still describes ordinary-mode expiry; sustained production
use requires a mode-aware retention UI and approved audited deletion policy.
This is intentionally synthetic/trial only. Ordinary mode retains their existing behavior. The gate is not a full
mutation inventory: unrelated project/user operations, indirect task effects,
background jobs, imports, and other families remain unqualified and must not
be assumed transactionally attributed. The receipt table and primary
database are operator-controlled; this is not immutable independent retention. The ledger and synthetic tests are an initial
implementation, pending compile/runtime and route/security acceptance (including
all authentication variants, deny statuses, streaming exclusion, health, actor
and object attribution, and collection access semantics).
