# Go backend refactor plan

Status: implementation started in small slices. Existing behavior is the starting point; proposed behavior changes need review for frontend compatibility and deployment impact.

Agreed direction: improve and optimize the existing Go/MongoDB backend as a modular monolith. Preserve existing frontend-facing paths and response formats. Microservices and PostgreSQL are possible later projects, not goals or deliverables of this refactor. Existing business behavior is the baseline; proposed correctness or security changes that alter outcomes need explicit review and client-compatible handling.

The application is one deployable Go process with identity, placement, communication and reporting packages and a stable HTTP entry point. Routes have been moved out of the old shared controller package, and the unused duplicate service implementations have been removed. Several domain HTTP handlers still query MongoDB directly; moving every business operation behind a repository or service boundary remains follow-up work rather than a completed claim. Treat existing routes and clients as the compatibility baseline.

## Target boundaries

- Identity: login, roles, users and profiles.
- Placement: companies, jobs, applications and recruiter operations.
- Communication: announcements and notifications.
- Reporting: dashboards, analytics and exports.
- Shared infrastructure: MongoDB connection, configuration, HTTP middleware and observability. Modules communicate through small interfaces, not direct access to another module's collections. The ML service's existing MongoDB writes remain an external integration constraint.

Each module owns its HTTP handlers and domain-specific persistence code, composed once at startup. Login, application submission, company onboarding, report exports and collection-backed notifications have distinct service or persistence logic. Other legacy handlers still need separation of HTTP and database concerns. Public paths remain compatible except for the explicitly added authenticated download routes and the documented transition-related behavior changes.

### Proposed layout

```text
backend/
  cmd/server/                # process startup and dependency wiring
  internal/
    identity/                # accounts, auth, profiles
    placement/               # companies, drives, applications
    communication/           # notifications and announcements
    reporting/               # dashboards and reports
    platform/                # config, MongoDB, HTTP and logging infrastructure
```

Each domain package may contain HTTP handlers, application logic and MongoDB persistence in separate files or subpackages when useful; this is a proposed shape, not a requirement to create layers for every simple operation. `cmd/server` composes the modules into one Gin router and one process. The build/deployment commands must be adapted and tested if the entry point moves. Internal module calls are ordinary Go calls; no gateway, internal HTTP, service discovery or message broker is needed for this monolith.

### Module contracts and dependencies

| Module | Owns | Depends on |
| --- | --- | --- |
| Identity | Login, users, roles, profile rules and recruiter membership | MongoDB, password/JWT infrastructure; ML remains an external writer of resume links and skills. |
| Placement | Companies, jobs/drives, applications and hiring operations | Identity for user and recruiter checks; read-only resume data access; communication for hiring notifications. |
| Communication | Notifications, announcement content and delivery/read behavior | Identity for recipient selection; legacy storage currently embeds notifications in user documents. |
| Reporting | Analytics and response assembly for dashboards and reports | Explicit read interfaces supplied by other modules; carefully scoped aggregation/query adapters where necessary. |

Keep exported module APIs small and expressed in terms of the consuming workflow. Use interfaces at real boundaries, defined by consumers where helpful; avoid a repository interface for every operation or a common shared domain model that couples all modules. Pass `context.Context` through handlers, services and repositories, and use typed internal errors mapped to the existing HTTP contract. MongoDB documents and ObjectIDs stay in persistence adapters where practical; explicit mapping prevents persistence types leaking into public APIs. Extracting MongoDB types is incremental because existing handlers, joins and ML use ObjectIDs.

Reporting and legacy cross-collection joins require special care: do not claim strict physical data ownership while the code relies on shared MongoDB collections. Initially isolate cross-domain queries behind explicit, documented read adapters and contract tests. Embedded notifications and ML writes are exceptions to exclusive ownership until an explicit migration is designed. Avoid introducing asynchronous events purely for architecture; direct calls and MongoDB transactions where appropriate are simpler in one process. For workflows spanning modules, define atomicity and failure behavior explicitly; do not assume an interface makes a multi-document operation atomic.

### Future extraction and PostgreSQL

Clear ownership, narrow interfaces, and minimal cross-module writes make a later service split possible, but do not guarantee one. Before extraction, address shared collections, reporting joins, transaction boundaries, latency, authorization, failures and data migration. When a module needs another module's data, use its contract or a documented read adapter rather than spreading direct queries throughout the codebase.

Keep domain rules independent of MongoDB where practical, with persistence isolated behind meaningful boundaries. A future PostgreSQL migration would still require schema design, ID mapping, data conversion, transaction and query redesign, and reconciliation; it is not just swapping a driver. No PostgreSQL migration or microservice deployment is included in this refactor.

## Priority and verification

1. Establish isolated MongoDB test configuration, deterministic fixtures and contract tests for current clients; notification GETs mutate read state, so do not run them against real data.
2. Harden identity and configuration; characterize login, role and resource authorization.
3. Extract placement application workflows with explicit validation, concurrency-safe duplicate handling and tests. Review client impact before enforcing new eligibility rules; audit existing duplicate records before creating unique indexes.
4. Extract communication and reporting, preserving response shapes while replacing placeholders only with verified behavior. Audit embedded notifications, cross-domain aggregation and partial failure handling.
5. Improve request-scoped contexts, database errors, structured logging with sensitive-data redaction, and deployment health checks. Add module-level integration and end-to-end tests before switching each route.

Known risks include the externally supplied CSV URL, incomplete recruiter/download and reporting behavior, default credentials, sensitive debug logs, ML's direct user/resume writes, and the old executable logging a MongoDB URI. Review and fix each with tests and a migration plan. Never deploy or run mutation tests against the existing Atlas database as part of this refactor.

## Proposed work in detail

### 1. Baseline and isolated testing

- Inventory routes, request and response shapes, status codes, side effects and actual frontend usage. Record existing placeholders and client/server mismatches. The recruiter credentials in the README failed during the earlier smoke test.
- Make the database name configurable to enable a dedicated test database; preserve `campusNestDB` as the default. Use an isolated local MongoDB or dedicated Atlas test database with synthetic users and fixtures. Never use the real database for tests.
- Add tests for login and role access, then complete student, TPO, recruiter and admin workflows, including write behavior. Compare result data and persisted state rather than treating HTTP 200 as proof of correctness. Cover the notification GET that marks messages read.

### 2. Structure and module boundaries

- Organize code by capability rather than putting all HTTP controllers and services into global packages. Keep handlers responsible for HTTP; place business rules in module services and MongoDB queries behind module-owned repositories. Compose dependencies in one application entry point.
- The old dashboard controller has been broken up by domain and duplicate unused service implementations removed. Continue reducing direct database access inside handlers; avoid changing response shapes merely to fit a new internal design.
- Preserve existing user, job, application and resume schemas while migrating. Define how modules share data without duplicating responsibilities. The unchanged ML service directly writes resume documents and fields on users, so updates must not overwrite its changes.

### 3. Correctness and security review

- Authentication: validate token claims and configuration safely, avoid exposing sensitive details, and test invalid/expired tokens and role restrictions. Check whether changes to JWT behavior affect existing clients.
- Applications: review job existence, status, deadline, eligibility, resume ownership and duplicate submissions. Establish expected rules and error responses before tightening behavior. Plan a unique index only after auditing existing duplicates; test concurrent requests and failure cases.
- Authorization: verify resource ownership, recruiter company scope, and TPO department scope for every relevant endpoint. Test authorization independently from role checks.
- CSV imports: review arbitrary URL fetching, redirects, size limits, timeouts and partial failures. Replace or constrain the behavior only after checking frontend usage.
- Local CSV import now accepts HTTPS `res.cloudinary.com` URLs only, validates redirects, imposes a 20-second timeout and limits downloads to 5 MiB. Both current clients upload to Cloudinary, but verify actual delivery URLs before deployment. Batch insert remains potentially partial and requires further work.
- Local recruiter onboarding now hashes provided passwords into `passwordHash` and refuses missing or invalid-length passwords before creating a company. Local mobile changes collect a password, and both clients now send individual recruiter requests to the existing-company endpoint; multiple requests can partially succeed and should be retried carefully. Older mobile versions still send no password and must be updated before deploying this enforcement. End-to-end tests are required. Existing plaintext recruiter credentials are not migrated; handle affected accounts with an appropriate reset, not by exposing stored secrets.
- Replace misleading sample or placeholder recruiter, download and report responses with verified implementations, with contract and integration tests. Review notifications, status updates and multi-document operations for partial success and retries.
- Recruiter candidate results now come from company-scoped application data instead of hardcoded names. TPO report export now returns a real authenticated CSV or text-only PDF download, scoped to the TPO's department. Bulk resume download generates a ZIP of company-scoped shortlisted resumes using bounded, allowlisted HTTPS downloads. Test the file workflows and supported Cloudinary URLs with real clients before deployment; PDF output currently substitutes unsupported Unicode characters.
- Stop logging credentials, tokens and resume contents; review error responses, CORS, default passwords and secret management. Rotate the previously exposed database credential separately.

#### Agreed application policy

An application may be submitted only if the job exists, is open, and its application deadline has not passed; the selected resume belongs to the student; the student has not already applied to that job; and the student meets the job's configured minimum CGPA and eligible course/department. Duplicate prevention must remain correct for concurrent requests. Preserve the existing application route and JSON response shapes, including an `error` message for rejections; confirm suitable status codes and verify client handling before implementation.

The original Go apply handler did not enforce job existence, status, deadline or eligibility; these agreed rules intentionally change behavior. Inspect existing data and indexes before enforcing uniqueness. Skills, graduation year, batch and maximum backlogs are not yet agreed as mandatory criteria: first inspect the student model and client flows to see whether the necessary data is available. Do not assume those fields are reliable or add new restrictions without review.

Implementation in progress: application checks now reject a missing job, non-open job, absent or expired deadline, insufficient or missing CGPA for a positive minimum, and nonmatching or missing department for a nonempty course list. A deadline equal to the current time is expired; Go compares the underlying instants. The current model treats a zero minimum and an empty course list as no restriction, and department matching trims whitespace and ignores case. These assumptions require validation against representative legacy records before deployment. The live `campusNestDB.applications` collection now has a verified unique `student_id, job_id` index after a clean audit and explicit approval; other environments need their own audited migration. The new service handles duplicate-key errors, but its behavior still needs an isolated MongoDB integration test and deployment.

For the agreed checks, do not accept an application when the job deadline is absent or invalid, or when a configured eligibility criterion cannot be evaluated because the student's corresponding data is missing. Return a clear actionable error in the existing JSON error shape. An absent criterion is not automatically a requirement: first characterize legacy job records and define how absent, null and zero-valued criteria are represented before enforcing this rule. Store and compare deadlines as UTC instants; the exact expiry boundary and legacy date conversion require definition and tests.

#### Authorization direction

- Students can access and modify only their own permitted data and applications; protect individual resources as well as role-prefixed routes.
- TPO access to student records and student-level application data is restricted to their own department. Scope dashboards and analytics to that department too; avoid revealing other departments through exports, searches or aggregate drill-downs. Define handling of missing departments and historic department changes before implementation.
- TPO-created drives are restricted to the TPO's department; an omitted course list is set to that department. TPOs can change status only for single-department drives belonging to their department. Administrators can change shared or unrestricted drive status using `PUT /api/v1/admin/drives/:driveId/status`. Synthetic Atlas tests cover cross-department denials and the admin route.
- Local implementation now scopes TPO student search, notification recipients/history, drive application data, dashboard, several analytics queries and generated reports. The application report excludes password hashes and embedded notifications. Synthetic MongoDB integration tests cover several cross-department and cross-company cases, but a complete route-by-route authorization audit remains necessary. Job listings and counts treat drives listing the department and legacy drives with absent, null or empty course restrictions as available to that department.
- Recruiters may see and act on applicants and resumes for their company's drives only, after verifying the recruiter-company and job-company relationship. They cannot change another company's data or browse unrelated student records. Direct resume links and download behavior need the same access review, including the existing external storage integration.
- Admins are trusted with system-wide access and the ability to change system data. Define explicit admin capabilities and auditable change operations; do not equate super access with unauthenticated arbitrary database access. Admin changes must preserve data integrity and respect the unchanged ML integration.

Current routes may not expose every desired admin operation. Preserving existing paths does not itself create new capabilities; inventory the existing API and define any additions separately, with validation and audit requirements.

#### Notification storage and compatibility

Move notifications out of embedded `users.notifications` into a dedicated MongoDB collection owned by the communication module. Preserve recipient identity, notification ID, subject, message, read state and creation time; determine additional fields from real documents and client contracts. Use controlled, repeatable backfill and reconciliation, including users with absent or malformed notification arrays; plan indexes and a clear cutover to one authoritative store. Do not delete old data until verification and rollback requirements are satisfied.

For v1, preserve existing notification paths, response formats and the student GET's mark-read side effect until a client-compatible change is designed. Implement the storage migration without assuming reads are side-effect free. Audit all writers and readers before cutover; define concurrent write handling so notifications are not lost or duplicated. Test migration and rollback against isolated synthetic data, including partial failures and concurrent notification delivery. A future explicit mark-read endpoint can be considered separately.

Local implementation provides a collection-backed path controlled by `NOTIFICATIONS_COLLECTION_ENABLED=true`; the default remains legacy storage. It uses one record per recipient and notification, preserving shared notification IDs and read state. `go run ./cmd/backfill-notifications -database <name>` is a read-only scan; `-apply` copies without removing embedded data and checks each copied record; `-verify` checks source records, destination content and total count without writing. Synthetic Atlas tests cover scoped delivery, read marking, history, repeated backfill and mismatch detection. Do not enable the flag on live data merely because these tests pass.

Cutover requires a tested operational plan: pause **all** notification writers and mark-read requests across every running old and new backend instance, take and verify a backup, scan and backfill, investigate any errors, run `-verify` while the freeze remains in effect, validate the `recipient_id` index created by the apply command, then switch all instances together before resuming traffic. Concurrent legacy writes or mark-read operations during a scan can make the copied data stale; the tool cannot establish quiescence. The old embedded copies become stale after new writes resume. Switching the flag back is therefore not a safe rollback without a verified reverse migration or restore. No production backfill, index, cutover or deployment has been performed.

#### Agreed final-status corrections

When a recruiter changes an application away from `selected` or `rejected`, show a warning and require typed confirmation and a reason. The backend must enforce the confirmation and reason, record the actor, time and reason, and check the current status atomically to avoid overwriting a concurrent update. This needs a frontend update and a compatibility rollout: agree the request fields, bulk-operation semantics, and behavior for older clients before implementation. Keep the existing route and response formats where possible, and explicitly document any required compatibility change. Other transition rules remain to be finalized; the current Go handler allows any of its supported statuses without checking transition order.

For bulk updates, preserve partial success and per-student results. Show one confirmation identifying the students whose final statuses would change; require a single typed confirmation and shared reason for those corrections. Check each application's current status when writing and report stale or failed updates individually. Decide how older clients receive the confirmation-required response before rollout.

Implementation in progress: the recruiter client now prompts for final-status corrections and includes expected status, confirmation and reason. The backend performs a compare-and-set and records confirmed corrections atomically in `statusCorrections`. Set `STATUS_CORRECTION_ENFORCED=true` to reject unconfirmed final-status corrections; it defaults off during the agreed client transition. Old requests remain accepted while it is off. The synthetic Atlas integration test covers rejection and audit with enforcement enabled. Flutter UI still requires verification with Flutter tooling, and the rollout date is not set.

### 4. Operational readiness

- Make local and deployment configuration explicit; validate required values at startup. Separate liveness from database readiness, use request-scoped timeouts, and add structured, redacted logs and request IDs.
- Add CI for formatting, build, unit and integration tests. Document local setup, migrations, backup/restore, staging and rollback. Verify hosting configuration before any deployment; no production rollout is part of this plan.

### Testing and rollout decisions

- Unit-test business rules and authorization independently of MongoDB, including eligibility, status transitions, role and ownership checks. Test actual behavior and edge cases, not merely implementation details.
- Run MongoDB integration tests against an isolated local MongoDB instance or a dedicated test-only Atlas deployment with synthetic fixtures and separately scoped credentials. Make the database name configurable, retaining the existing production default. Test configuration must fail closed unless explicitly enabled and independently verified as a test target; never infer safety solely from a database name or URI string. CI secrets must not grant access to production data. No test issues writes, including side-effecting GETs, against the current database.
- Add API contract tests for the paths, methods, response shapes, status codes and meaningful side effects used by Flutter and web. Seed all four roles, including a synthetic recruiter, and exercise end-to-end workflows: login, drive creation, listing and application, recruiter status changes, notification delivery/read state, reporting and admin management. Run through the actual Gin router with the test database.
- Include tests for missing eligibility data, unauthorized cross-department/company access, concurrent duplicate submissions, stale final-status changes, bulk partial failures, notification migration/reconciliation, failed imports, and dependency failures. Exercise current ML integration with compatible fixture data without modifying or calling the live ML service.
- CI runs formatting checks, build, unit tests and isolated integration/contract tests; failures block merge. Define practical performance baselines and inspect query plans before adding indexes or claiming an optimization. Audit duplicate data before a unique index; stage index creation and account for existing records.
- Release in tested vertical slices to staging first. Take and verify a recoverable backup, rehearse migrations and rollback, monitor errors and latency, then deploy only after explicit authorization. For notification migration, document concurrency handling, reconciliation, cutover and rollback before writes switch; retain old data until verified. Database schema changes must be compatible with rollback or have a separately tested recovery plan.
- Existing clients keep paths and response shapes. New eligibility rejections use the established error envelope and require client testing. The typed-confirmation rule requires coordinated frontend/backend rollout; its request fields and enforcement date remain to be designed and tested.

**Final-status confirmation rollout:** release and verify the updated recruiter frontend first, then enable backend enforcement after a transition period. During the transition older clients can still submit corrections without confirmation; after enforcement, reject such requests with the existing error envelope and an update-required message. Older clients are expected to update; continued support for unconfirmed corrections is not a goal. Determine the transition length and request fields during implementation planning, and test whether old clients display the message or only a generic error.

### Current test harness

`go test ./...` runs the in-memory route and authentication checks and skips MongoDB integration by default. To run the initial student workflow integration test, start an isolated MongoDB listening on `127.0.0.1:27017`, then in PowerShell run `$env:CAMPUSNEST_LOCAL_MONGO_TEST='1'; go test ./routes -run TestStudentApplicationWorkflowLocalMongo -count=1`. The test ignores the application's MongoDB environment variables, uses a generated database name, synthetic fixtures, and removes only its own records. Ensure the loopback port is not forwarded to a real database. A remote test target additionally requires both `CAMPUSNEST_TEST_MONGO_URI` and `CAMPUSNEST_ALLOW_REMOTE_TEST=1`; never set these to a production target without explicit authorization. Tests always select a randomly generated `cn_test_` database rather than the database in the URI. Cleanup deletes only seeded records and may leave empty collections/databases.

The opt-in suite also contains TPO department-scope checks and an admin-to-recruiter onboarding/login/company-scope workflow. Run all of them with `$env:CAMPUSNEST_LOCAL_MONGO_TEST='1'; go test ./routes -count=1`. On 2026-12-28 these three workflows passed using synthetic records in generated Atlas databases with explicit user authorization; cleanup reported no errors. Successful ordinary `go test` runs still skip them. Additional coverage is needed for authorization, migration, status corrections, reporting and complete admin workflows.

### Application uniqueness preflight

`go run ./cmd/audit-applications -database <database-name>` performs a read-only count of malformed application identifiers and duplicate student/job groups using `MONGO_URI` from the environment. It prints counts only and never creates an index or alters records. Use a read-only database account and test this tool against isolated fixtures before running it against any other real data. A clean snapshot alone is not sufficient: concurrent application writes could introduce duplicates before index creation. For each environment, reconcile duplicates deliberately, plan a write-safe cutover, verify indexes and client error handling, and rehearse rollback before creating a unique `(student_id, job_id)` index. On the configured live Atlas `campusNestDB`, the audit returned zero malformed IDs and zero duplicate groups; the `unique_student_job` index was created and its unique, non-sparse, non-partial ascending compound definition verified. Creating an index in another environment requires an environment-specific audit and migration.

## Decisions before implementation

- Which behavior improvements are acceptable for current clients, especially application eligibility and notification read semantics?
- Which isolated MongoDB environment is available, and how should test fixtures be provisioned?
- Which work should be tackled first after the baseline: application correctness, authorization, or module extraction?
