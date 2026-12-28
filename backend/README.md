# CampusNest Go backend

The backend is one Gin process organized by domain under `internal/`: identity, placement, communication and reporting. `routes/` connects the existing `/api/v1` endpoints to those modules; `internal/platform` contains shared HTTP logging and recovery. The existing Python ML service is independent and continues to read/write its existing MongoDB fields.

## Configuration

Set `MONGO_URI` and `JWT_SECRET` in the environment or a local `.env` file. `MONGO_DB_NAME` defaults to `campusNestDB`; `PORT` defaults to `8080`. `GIN_MODE` may be set to `release`. Never commit credentials. `GET /health` is the existing liveness endpoint; `GET /ready` checks the MongoDB connection.

Two changes are intentionally behind flags:

- `STATUS_CORRECTION_ENFORCED=true` requires final-status corrections to include the typed confirmation, a reason and the expected current status. It defaults off for the agreed client transition. The updated mobile client prompts for these fields; older clients must be updated before enforcement.
- `NOTIFICATIONS_COLLECTION_ENABLED=true` switches notification reads and writes to the separate collection. **Do not enable it on existing data until the backfill and coordinated cutover in `REFACTOR.md` have been completed.** It defaults off.

Student onboarding still uses the legacy shared default password. Existing plaintext recruiter records are not automatically converted. A safe per-user credential and recovery workflow is required before considering account provisioning fully hardened.

## Tests

Run `go test ./...` and `go vet ./...`. MongoDB integration tests are skipped unless `CAMPUSNEST_LOCAL_MONGO_TEST=1` is set. With an isolated local replica set listening on `127.0.0.1:27017`, set that flag and run `go test ./... -count=1`. The tests generate database names and synthetic records, then delete only those records. Ensure the local port is not forwarded to a real server.

Remote testing additionally requires a deliberately supplied `CAMPUSNEST_TEST_MONGO_URI` and `CAMPUSNEST_ALLOW_REMOTE_TEST=1`; it still uses generated test database names. Use a dedicated test account and cluster where available. Do not use real application data. See `REFACTOR.md` for migration and cleanup limitations. CI starts an isolated MongoDB replica set to run the tests.

## Downloads

The TPO report metadata endpoint is `GET /api/v1/tpo/reports/export?type=placement&format=pdf`; supported types are `placement`, `applications`, and `companies`, with `pdf` or `csv` format. The returned URL is an authenticated download route and regenerates the department-scoped report when requested. CSV cells are escaped against spreadsheet formulas. The text-only PDF uses built-in Helvetica and replaces unsupported Unicode characters.

`GET /api/v1/rec/resumes/download-all` returns metadata for an authenticated ZIP download. The archive is generated on demand from shortlisted applications for the recruiter's company, checks resume ownership, accepts only HTTPS `res.cloudinary.com` links, and applies file-count and size limits. Requests can fail if an eligible resume uses a different host or cannot be fetched; test real client and file workflows before deployment.
