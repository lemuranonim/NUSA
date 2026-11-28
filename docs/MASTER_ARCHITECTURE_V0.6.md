# NUSA v0.6 — Master Architecture implementation

Current checkpoint, 2 November 2026: hosting, private WIF/API and the automatic HTTP worker are active. The approved three-player journey reached real facility completion and visible world benefits without SQL edits or accelerated deadlines. [Hosted evidence](HOSTED_E2E_EXECUTION_V0.6.md) records the remaining GRAIN purchased-input gap. The separately approved read-model build/API update is complete: revision `00003-rqm` Ready/traffic100%, with unchanged IAM/env/secret/scale and worker image. Hosted auth/ownership/energy checks pass,80 reads succeed, and dashboard/economy P95 improve while remaining above500ms. [GDD status](GDD_V0.6_STATUS.md) tracks the remaining performance, simulation, realtime and release gates; older checkpoints below retain their original scope.

Source: [GDD v0.6](https://chatgpt.com/share/6ae73ea2-8824-83ec-bfbe-800bbd9d19fe), 31 October 2026. [Rendered source captured from the shared page](sources/nusa-gdd-v0.6.rendered.txt). Implementation extends the existing world; the v0.7 greenfield plan in the same conversation is not applied as a reset.

Current completion assessment: [GDD v0.6 status](GDD_V0.6_STATUS.md). Core architecture and hosted staging are active; the complete GDD exit criteria are not yet satisfied.

## Canonical ownership

| Concern | Authority | Compatibility |
| --- | --- | --- |
| Actor identity | Physical `core.actors`, seven canonical kinds, permanent IDs/status | Updatable `economy.actors` projects legacy kinds/fields; all existing FK identities are preserved |
| Login identity | Supabase-verified JWT subject + `core.auth_identities` | Existing local characters stay local until explicitly linked with proof of their session |
| Character | `game.characters`, one authenticated user/world | Local actor creation installs the corresponding character automatically |
| Energy, XP, skills | Existing `life.profiles`, projected as `game.character_stats` / `game.character_skills` | No copied progress or second energy counter |
| Residency | `social.residencies` | Governance reads a compatibility view; archived pre-social change points remain available for old electoral history |
| Money / inventory | Existing double-entry ledger and inventory movements | No new bootstrap, starter grant, asset conversion or reset on migration |
| Communications | Existing Social message/space implementation | `communication.*` views expose the same records; authorization remains rechecked by the existing services |
| Command retries | Physical `core.command_requests` | Existing results retain a legacy namespace; new commands use world/actor/type/key and request hash |
| Events / async delivery | `core.outbox_events` envelope + processed consumers | Database triggers capture World, Economy, Governance and Social events in the source transaction |
| Operations | `ops.scheduled_jobs`, leases, audit, snapshots, rate limits | Existing domain job tables remain the authoritative activity state |

Migrations 001–007 remain unchanged. Migration 008 moves existing relations and expands identities; migration 009 adds runtime infrastructure. `core.actors` is the moved relation, not a second copy of actors. Clients receive no direct grants to the new schemas.

Legacy local names can have pre-existing duplicates; authenticated character names are unique and new account creation also checks existing local names. Existing names are not silently rewritten. A local actor can be linked only once; linking does not transfer or reissue assets and revokes its local-cookie sessions.

## Go application and processes

`apps/api` remains the Go module to preserve existing imports/tooling. The blueprint's suggested `services/game` folder is represented by the same module, without a second service tree. New packages: `internal/core`, `internal/character`, `internal/platform/security`, `internal/platform/runtime`, `internal/ops`.

- `cmd/foundation`: local-only combined API and worker used by the existing launcher. Production mode refuses this command.
- `cmd/api`: HTTP service only, with no migration or background simulation loop.
- `cmd/worker --job=all|world_tick|scheduled_actions|outbox`: bounded one-shot execution for Cloud Run Jobs. `--loop` supports an always-running local container.
- `cmd/migrate`: explicit schema migration and idempotent initialization. Runtime production logins must not be owners/superusers/schema creators.

Character creation creates the existing actor/wallet, links the verified account and invokes citizenship, residency, community profile and energy initialization inside one world transaction. A failure at any step rolls back the actor, starter transfer, character, residency and event. All domains retain their checked ledger/inventory/authority boundaries. Core checks active actor/world scope; domain services still check ownership, membership, mandate, office, conflict and temporal eligibility.

The user's v0.5.2 work rules remain active: repeat contracts after completion, 25 energy/5 minutes/50 NUS, recovery paused during economic employment. Architecture changes do not rebalance gameplay.

## API and frontend

All JSON responses from the composed API use `data`/`meta` or structured `error` with request ID. Individual legacy domain handlers remain compatible for direct integration tests. Existing action routes retain their successful 200 response codes; character creation returns 201. The same origin/CSRF protection remains for local cookies; verified Bearer requests use exact allowed origins and do not depend on a CSRF cookie. Invalid Bearer tokens never fall back to a local identity. Provider outages return an unavailable response, rather than accepting identity without verification.

JWT verification pins issuer/audience, signature algorithms, expiry, subject UUID and authenticated role. RSA/EC/Ed25519 keys come only from the configured issuer's JWKS endpoint; unknown token-provided key URLs are ignored. Legacy HS256 tokens require server-side `getUser` verification. Publishable/legacy anon keys can be exposed to the frontend; server secrets and service-role JWTs are rejected in that configuration field.

`/v1/characters`, `/v1/characters/me`, `/v1/characters/link-local`, `/v1/dashboard`, `/v1/auth/config`, `/v1/architecture`, `/v1/notifications`, `/v1/communications/*` extend existing World/Economy/Governance/Social APIs. `/v1/admin/operations` requires a separately provisioned operator grant; player status or government office never confers this permission. [OpenAPI contract](../specs/openapi/nusa-v1.json).

Next.js supports `/id` and `/en` paths with the same dashboards, account/onboarding and shared layout. Existing unprefixed URLs remain usable. Localized links preserve language, query/anchors and the current actor. The API client adds the current JWT and unwraps transport envelopes for existing screens. Authentication failures clear private snapshots; transport failures preserve the last snapshot and disable mutation. `/account` exposes login/register/character creation only when the real provider is configured. No mock user or fake online session is enabled in the local app.

## Durable workers and realtime

New work/production/shipment/life/contribution/construction deadlines enqueue scheduled jobs in the same transaction. The local worker checks due jobs each second. Minute buckets provide recovery scans; Cloud Run can invoke the worker every minute. Queue claims use `FOR UPDATE SKIP LOCKED` and expiring worker/job leases. Market matching retains strict price-time locking. The authoritative handlers recheck terminal state and payment/reward proofs, so retries do not pay or credit items twice.

Canonical envelopes contain event ID/type/version, world, aggregate, actor, occurrence, correlation/causation fields and visibility. Request IDs flow into transaction context. Original event content is immutable; delivery status/backoff can change. Domain events are at least once. Consumer receipts deduplicate database side effects; the frontend deduplicates received event IDs.

Optional Supabase Broadcast sends only opaque invalidations, never DM bodies, wallet balances, ballots, or private membership records. Private API reads recheck permissions even after a stale channel receives an invalidation. [Supabase policies](../deployments/postgres/realtime-policies.sql) must be installed and public-channel access disabled before enabling the real provider. Local SSE and confirmed-state polling remain available; authenticated Supabase chat uses authorized API reads plus invalidations/polling.

World ticks preserve the six-hour clock, deterministic replay and bounded catch-up. Periodic snapshots store a consistent World snapshot/hash; they are not a replacement for database backups or a complete economic command journal. Pausing the world stops world ticks; real-time domain actions retain their existing behavior and should be drained before operational maintenance.

## Delivery and remaining release gates

[Runtime roles](../deployments/postgres/runtime-roles.sql), [Docker sandbox](../deployments/docker/compose.yaml), [Cloud Run service](../deployments/cloud-run/api.yaml), [worker job](../deployments/cloud-run/worker.yaml) and [GitHub CI](../.github/workflows/ci.yaml) are source configurations. CI does not publish or receive deployment secrets. Containers are designed for non-root execution and per-process connection limits. Vercel should use `apps/web` with the backend URL configured at build time.

The existing local PostgreSQL cluster remains the active world. Docker is not available in this session, so container builds and the optional sandbox have not been executed here. The owner supplied Supabase public Auth configuration and successfully signed in; the browser now shows the original character linked to that account. Recovery/resend UI, an operator status panel and local journey/load tests are implemented. See [Auth setup](SUPABASE_AUTH_SETUP.md) and [local hardening](LOCAL_HARDENING_V0.6.md). Private Broadcast is disabled. The owner opened cloud consoles and chose a separate new NUSA project for staging. Live email/recovery, hosted private Broadcast authorization, cloud IAM/networking, staging deployment, and production load/soak/cost budgets remain release gates. Local tests and provider connectivity do not constitute a public production deployment.

This is a locally verified architecture implementation, not completion of every roadmap exit criterion in the GDD. The complete E2E-001 journey on the hosted stack and P06 closed-alpha hardening (operator tooling/moderation, anti-abuse, telemetry/alerts and representative load testing) remain to be completed or verified before release.

Staging update, 2 November 2026: [the hosted frontend](https://nusa-staging.vercel.app/id) is Ready on Vercel, backed by `nusa-staging-hedaedike` and the approved Supabase game database (nine migrations, 10.1k NPCs). Both SQL runtime logins lack owner/Auth access. Real Vercel OIDC → Google STS → Cloud Run identity exchange is verified, with exact team/project IDs and production-only trust; the player's JWT remains separate. The invoker SA only has Run Invoker on the NUSA API. The original Cloud Build produced the pinned API/manual-worker image. A second reviewed 96-second build added a separate private HTTP worker for request-based billing. Anonymous Cloud Run invocation returns 403, hosted Auth config/inspector return 200, and unauthenticated/forged player JWT requests return 401. The one manual worker execution succeeded with exit 0 and no retries; tick 1, initial economic outbox zero, and ledger/balance/inventory mismatch counts zero. Site URL and exact ID/EN callbacks are configured while localhost callbacks remain supported. The owner has since confirmed hosted login and new character creation on a phone. Cloud Scheduler now invokes the separate IAM-private HTTP worker every minute using a service-scoped OIDC identity with no project roles or keys. Three automatic invocations returned 200; world tick advanced to 2, due jobs and both outboxes drained, money supply and integrity checks stayed unchanged. Full hosted E2E-001, private Broadcast and release load/soak checks remain pending. [Staging status](STAGING_SETUP_V0.6.md), [runtime execution](STAGING_RUNTIME_CLOUD_REVIEW_V0.6.md) and [frontend execution](STAGING_FRONTEND_CLOUD_REVIEW_V0.6.md) record the boundaries. Hosting and automatic deadline processing are active; closed-alpha release gates remain incomplete. [Scheduler review/results](STAGING_SCHEDULER_REVIEW_V0.6.md).

See [operations runbook](runbooks/OPERATIONS_V0.6.md) and the verification record in [VERIFICATION_V0.6.md](VERIFICATION_V0.6.md).
