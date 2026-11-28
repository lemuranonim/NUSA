# NUSA operations — v0.6

## Local world

`npm run dev` continues using the isolated project database on 55432. The optional Compose sandbox uses a different volume/database and port 55433; never point a reset command at the active world. The development/preview launcher loads the optional root `.env.local`, preserving already-set process environment values. It does not load root `.env`. Standalone API/worker/migration commands still need explicit process environment configuration.

Set `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY` and exact `ALLOWED_ORIGINS` in the backend process environment to enable the account UI. Only publishable or legacy anon keys belong in the public configuration. `SUPABASE_BROADCAST_SECRET` belongs only to the worker's secret environment. No credential should be entered into source files or committed dumps.

See [Supabase Auth setup](../SUPABASE_AUTH_SETUP.md) for local email redirects, SMTP restrictions and the boundary between hosted identity and the local game database.

## Operator status

`/id/operations` and `/en/operations` use the protected `/v1/admin/operations` endpoint. The separate `operations.read` grant is checked for every request; being a player, project author, or government office holder is insufficient. No player in the active local world was given an operator grant by the hardening work.

The endpoint reports due-job and unpublished-event counts/oldest ages, expired job leases, terminal failures, pool acquisition and grouped queue states. Alerts use 90 seconds for job/outbox lag plus nonzero expired leases or terminal failures. Counts are an operational observation, not a single financial snapshot. Investigate worker logs, domain completion proofs and dependencies before retrying a terminal job; never reissue money or goods manually to silence an alert. These UI alerts do not configure an external notification service.

Detailed local coverage and limitations: [Local hardening](../LOCAL_HARDENING_V0.6.md).

Private Broadcast browser subscriptions require `NUSA_REALTIME_ENABLED=true` on the API, separately from the worker publisher secret. Keep it false until the hosted publisher and private channel policies are verified. Configuring Auth alone must not open Realtime channels.

## Backup and restore rehearsal

1. Drain/stop the owned application processes while retaining PostgreSQL.
2. Run `npm run db:backup`. Backups are stored under ignored `.data/backups` in PostgreSQL custom format.
3. Rehearse with `node scripts/verify-backup.mjs ABSOLUTE_BACKUP_PATH`. This creates and drops only a generated `nusa_restore_check_*` database on the local cluster, checking ledger/supply invariants. It refuses external database URLs.
4. Keep copies in an access-controlled off-device backup system before a public release. This repository contains no configured remote backup destination.

A successful local restore is not proof that a cloud backup policy or point-in-time recovery is enabled. Never restore a backup over a played world as an automatic code rollback.

Staging game-only rehearsal added in v0.6.1: `node scripts/backup-staging-game.mjs --plan` previews scope; `--restore-check` reads only the fixed Supabase staging target using the existing scoped worker login and verified TLS, backs up eleven game schemas into a private local directory, and restores into a newly generated loopback `nusa_restore_check_*` database. It omits cloud permission/policy entries for the local rehearsal and removes only its temporary database. Supabase Auth is excluded. The3 November run restored supply/ledger/inventory invariants successfully; this is not off-device backup, full Auth disaster recovery, or cloud permission restoration. [Evidence and limits](../STABILIZATION_V0.6.1.md).

## Migration and runtime roles

Use a separate owner/migration connection to run `cmd/migrate`; inspect schema/checksum changes and run regression on staging first. Apply `deployments/postgres/runtime-roles.sql`, then provision separate LOGIN credentials belonging to the API/worker groups in a secret manager. The script creates no passwords or login capability. Runtime processes must not own the schemas, inherit owner creation privileges, or use a superuser. Production startup rejects elevated roles.

For rolling changes follow expand → compatible code → migrate → contract. Migrations 001–007 are not edited. Version 008 moves relations while preserving their object identities/FKs; old SQL names remain views. Version 009 adds jobs/events without resetting source jobs.

## Staging deployment

1. Select separate staging Supabase database/Auth project, Google Cloud project/region, service accounts and Vercel project.
2. Build the game image from a reviewed commit with `deployments/docker/Dockerfile.game`; pin the released image digest. Configure Vercel's root directory `apps/web` and `NUSA_WORLD_API_URL=https://STAGING_API` before building.
3. Back up and run the migration command using the migration secret. Provision runtime roles and Supabase private Broadcast policies. Never grant browser roles direct access to ledger/private ballots/Core.
4. Replace manifest placeholders, using separate API/worker database secrets and a worker-only Broadcast key. Keep instance count × connection-pool size within the database connection budget.
5. Deploy `cmd/api` as the HTTP service. Deploy `cmd/worker --job=all` as a one-shot job, with one task/parallelism and a bounded timeout. Invoke through Cloud Scheduler once per minute with a dedicated invoker identity.
6. Configure Cloud Run invocation IAM deliberately. Templates grant no public invocation. A private staging API needs an authorized server proxy using a Google identity token (separate `X-Serverless-Authorization` from the player's Supabase Bearer token). Opening the HTTP service to public invocation is a separate exposure decision; game mutations must still require verified Supabase identity.
7. Verify health/readiness, login, email confirmation, character creation/recovery, local-character claiming, every privacy boundary, deadline lag, lease reclaim, duplicate delivery and database invariants on the actual hosted stack.
8. Run representative load/soak tests, measure P95 reads and tick duration, and configure budget/error/worker-lag alerts before admitting public players.

No cloud deployment, IAM change, public audience, or real account is created by the local CI workflow or these source templates.

Current trial, 2 November 2026: use only `nusa-staging-hedaedike` / `europe-west1` and Supabase `hedaedikezigythywwsj`. Bootstrap, scoped runtime logins, private API and Vercel production-only WIF are active. API revision `nusa-api-staging-00003-rqm` serves the canonical frontend after the separately approved read-model rollout; `00002-mnp` remains the compatible code rollback revision. A separate IAM-private HTTP worker `nusa-worker-staging-00001-6x5` uses the worker secret reference and handles synchronous POST `/run`. Cloud Scheduler `nusa-worker-every-minute` invokes it every minute using a dedicated service-scoped OIDC identity. It does not invoke the retained manual Job. API and HTTP worker scale 0–1; worker concurrency is 1, timeout 120s, with retryCount0 on Scheduler. Do not recreate foundation/IAM or replay migration/seed as a routine deployment.

The Next `/v1` Route Handler has all four server environment values and exact-project WIF; anonymous Cloud Run remains403. No SQL URI is stored on Vercel. Private Broadcast remains false, polling active. No budget cap/alert has been saved at the owner's request. Full status/evidence: [staging setup](../STAGING_SETUP_V0.6.md), [Scheduler execution](../STAGING_SCHEDULER_REVIEW_V0.6.md), [GDD gates](../GDD_V0.6_STATUS.md). `npm run staging:package` only prepares allowlisted local snapshots/hashes.

For read-only queue/invariant inspection use `node scripts/audit-staging-worker.mjs`; it checks the exact target with the existing scoped worker login and verified TLS, runs SELECT in a read-only transaction, and writes aggregate evidence without credentials. A pending job with due_at in the future is not worker lag. Do not force-run/recreate jobs or edit domain deadlines to make an E2E pass. The approved hosted E2E uses a durable private checkpoint and real deadlines; continue the same run after interruption rather than provisioning again. See [E2E execution](../HOSTED_E2E_EXECUTION_V0.6.md).

## Failure handling

- Auth outage: reject private requests as unavailable; do not accept unsigned claims or silently use a local identity.
- Invalid/expired token: return 401; clear private UI state.
- Worker crash: leave leased jobs for expiry; retry source handlers against durable proofs.
- Broadcast failure: retain the committed event with backoff. A repeated delivery may invalidate the UI again; it cannot credit assets.
- Terminal job: inspect `/v1/admin/operations` using an explicitly granted operator identity; identify the domain failure before retrying. Ordinary players and public officials have no operator entitlement.
- Tick lag: allow bounded ordered catch-up. Do not skip a failed tick or reset epoch to hide the lag.

## Rollback

After applying 008, the pre-v0.6 binary has different assumptions about canonical residency writes; do not redeploy it blindly against the upgraded schema. Retain a compatible v0.6 API/worker build and stop new traffic if necessary. Repair forward where possible. A full database restore requires an explicit maintenance plan accounting for every committed player action after the backup.
