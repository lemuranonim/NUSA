# Verification — NUSA Master Architecture v0.6

Latest checkpoint, 2 November 2026: the approved three-player hosted journey completed through real production, trade, cooperative mandate, lawful procurement and automatic facility completion, with infrastructure45→46/public services55→60, no duplicate replay effect and zero ledger/balance/inventory mismatches. See [hosted execution](HOSTED_E2E_EXECUTION_V0.6.md) for timestamps, refunds and UI evidence. Literal purchased-input GRAIN acceptance and physical-device testing remain open. The separately approved92-second build and read-model rollout completed: API `00003-rqm` Ready/traffic100%, auth/ownership/energy/audits pass.80 GET succeed; dashboard/economy P95 improve but remain above500ms. [Current GDD status](GDD_V0.6_STATUS.md) and [rollout results](STAGING_READ_MODEL_REVIEW_V0.6.md) record the remaining gates. Historical checkpoints below retain their original dates and scope.

1 November 2026, Asia/Bangkok. Local PostgreSQL 18, Go 1.27.3, Node 24.15.0, Next.js 16.4.3. Scope and explicit limitations: [Master Architecture](MASTER_ARCHITECTURE_V0.6.md).

## Results

### Subsequent local hardening

The latest [local hardening record](LOCAL_HARDENING_V0.6.md) supersedes the initial Auth/testing status below: 60 PostgreSQL integration tests and 12 frontend account/realtime tests pass. A real account is now visible linked to the original character. Recovery/resend UI, protected operational lag/lease alerts and a gate that prevents Realtime connections before the provider is configured are implemented; live recovery emails/password changes and hosted staging remain unverified. The older evidence below is retained as the initial migration/activation record.

### Supabase Auth activation addendum

The local launcher now loads ignored root `.env.local` with explicit process variables taking precedence. The supplied project's public settings permit email signup and require email confirmation; its JWKS serves an ES256 key. Both the direct API and Next.js proxy return `configured=true` with a publishable key. Readiness passes, and `/v1/characters/me` returns HTTP 401 for no Bearer token and for a malformed Bearer token. Private Broadcast remains disabled and the game database remains local.

TypeScript, the production Next.js build, launcher syntax/environment precedence and the source-pattern check pass for this activation. Browser navigation displays working sign-in/register form controls while retaining Arga Pratama's existing 85 NUS, 94 XP and Puspasari visit. No form was submitted and no hosted user, email or character binding was created. Dashboard redirects/SMTP and a real player signup/login still require verification.

Evidence: [activation report](../artifacts/supabase-auth-activation.json), [build output](../artifacts/supabase-auth-build.log), [account screenshot](../artifacts/nusa-supabase-account.png). Setup instructions: [Supabase Auth](SUPABASE_AUTH_SETUP.md).

### Initial architecture checks

| Check | Result |
| --- | --- |
| TypeScript and production Next.js build | Pass, including account/login/register and dynamic `/id`/`/en` routes |
| Go unit tests and vet | Pass; JWT tests require local loopback networking |
| Standalone API and worker executable builds | Pass |
| PostgreSQL World | 7 top-level tests pass |
| PostgreSQL Economy | 16 top-level tests pass |
| PostgreSQL Governance | 13 top-level tests pass |
| PostgreSQL Social | 9 top-level tests pass |
| PostgreSQL Life | 7 top-level tests pass |
| PostgreSQL architecture/runtime | 3 top-level tests pass |
| **Total PostgreSQL integration** | **55 top-level tests pass** |
| Source/private-path check | Pass, pattern based; not a complete security audit |
| Backup restore rehearsal | Pass on an isolated generated database; zero unbalanced journals and balance mismatches |
| Main-world migration | Before/after snapshots are identical across actor IDs/legacy fields, money, inventory, character progression, world ID/epoch/tick |
| Browser | ID/EN navigation, unchanged local session, Economy/Community/Governance, account state, responsive 390px screenshot; no application error/warning in the QA tab |

Evidence: [release regression](../artifacts/architecture-release-regression.log), [deadline jobs](../artifacts/architecture-due-jobs-tests.log), [production build](../artifacts/architecture-build-final.log), [restore check](../artifacts/architecture-restore-check.log), [activation](../artifacts/architecture-activation.log), [final inspector](../artifacts/architecture-final-inspection.json).

## Migration preservation

The active database was backed up in ignored `.data/backups` before 008–009. The backup was restored into a generated `nusa_restore_check_*` database, validated, then that test database alone was dropped.

Migration was run before starting any v0.6 worker. [Before](../artifacts/architecture-before-migration.json) and [after](../artifacts/architecture-after-migration.json) match exactly: world `93432424-0ecb-586c-85d8-eb0efe22fa50`, original epoch, 59 actors, 100 journals and 10,000,000 NUS supply. Character XP/skills, monetary and inventory hashes are unchanged.

After the local server resumed, the world processed overdue ticks 4–6 in order. These are ordinary catch-up simulation commits, not migration resets. The subsequent API inspector reports zero unbalanced journals, balance mismatches and inventory mismatches; local event outbox is drained. The user's repeatable work rules still report `work_cooldown_seconds=0`.

## New boundary coverage

- 100 simultaneous character-create requests produce one actor, character, residency, energy profile, starter transfer and creation event. Another idempotency key does not produce another character or grant.
- A fault after residency creation rolls back every preceding identity/financial write. Duplicate normalized names and non-leaf residence are rejected. Actor type cannot be changed after creation.
- Real RSA signatures from a local JWKS fixture are verified; forged signature, wrong issuer/audience/role, expired/missing expiry, future validity and invalid subject are rejected. Legacy symmetric JWT requires Auth-server verification. Provider failures do not permit unsigned identity; server keys cannot be configured as public keys.
- Runtime HTTP wraps responses/errors with request IDs, rejects forged tokens, returns only the authenticated user's character, and denies operator access to a normal player. Bearer work uses the shared energy profile and atomically queues its deadline.
- Expired job leases can be reclaimed. Repeated completion keeps payroll exactly once. Repeated outbox dispatch uses consumer receipts; remote payload fixtures contain only opaque invalidation identifiers, not wallet data, names, message text or credentials.
- Existing concurrency, replay, procurement, election privacy, cooperative scope, contribution and life/work-energy tests remain in the complete regression.

## Browser evidence

[Desktop](../artifacts/nusa-v06-desktop.png) · [Account on mobile](../artifacts/nusa-v06-account-mobile.png). Responsive verification is browser emulation, not a physical-device or full accessibility audit. The QA used the existing local actor and read-only navigation; no fake Supabase account was added to the played world.

The original process record was stale when build/migration preparation began, so no unrelated process was stopped. A fresh owned development launcher was started after migration and retained on ports 3000/8081. One initial build failed on Windows `.next` folder permission; the build with workspace access passed. No migration or gameplay change was needed for that filesystem failure.

## Remaining external release checks

Update 2 November: approved Supabase staging bootstrap is complete (9 migrations, 53 system actors, 10,100 NPCs, 10,000,000 game NUS; zero audit mismatches). One additional isolated PostgreSQL runtime-role boundary test passes, along with 5 staging command unit tests and 8 server-proxy tests. Production frontend build and the 12 auth/realtime tests pass; npm production audit reports 0 advisories with OIDC 3.5.0 pinned. These do not certify the live WIF exchange, cloud deployment or hosted player journey. Details and current access blocker: [staging setup](STAGING_SETUP_V0.6.md). The older paragraph below records the original architecture checkpoint.

Cloud build checkpoint: one approved Cloud Build `b38f8fff-e9bf-47ae-af83-bdfd986c584e` succeeded in 93 seconds with a 600-second limit and the dedicated build SA. Docker compiled API/worker/migrator and pushed the non-root image to the private NUSA repository. Digest `sha256:221d7a670e6847766d8a3dab6304d1ce815868075a8018f000f53e22bffb6f6b` is recorded in [execution evidence](../artifacts/v06-cloud-build-execution.json). Bucket metadata confirms enforced public-access prevention and uniform access; project IAM for the build SA lists only log-writer/service-usage-consumer, with repository writer/source-bucket viewer scoped separately. This is container build verification; deployed runtime, image vulnerability assessment and hosted end-to-end checks are not certified by it.

Private runtime checkpoint, 2 November 2026: the separately approved two Secret Manager versions are Enabled, each with only its corresponding runtime SA added as Secret Accessor. Remote manifest hashes matched the review. API revision `nusa-api-staging-00001-xvr` is Ready; an anonymous readiness request gets 403, while authorized readiness, inspector and Auth config return 200. The service has no public IAM binding; cloud local onboarding is false. Exactly one worker execution, `nusa-scheduled-actions-staging-j627n`, completed at `2026-11-02T00:59:32.355452Z` with one successful task, exit 0 and zero retries. The execution-specific ERROR query returned no entries. After-worker inspector at `2026-11-02T01:00:18.390371Z` reports tick 1 (previously 0), economic outbox 0 (previously 4) and zero unbalanced journals, balance mismatches and inventory mismatches. [Runtime execution](../artifacts/v06-cloud-runtime-execution.json), [observed audit](../artifacts/v06-runtime-after-worker-observed.txt), [task evidence](../artifacts/v06-worker-cloud-success.png). No additional image build, second worker execution, scheduler or frontend deployment was performed. Live Vercel WIF and hosted player journeys remain unverified.

Hosted frontend checkpoint, 2 November 2026: [NUSA staging](https://nusa-staging.vercel.app/id) is Ready on Vercel, final deployment `dpl_2rJvRiJFLK1C5V9TAoHFKEQSMMm6`. Two frontend builds (initial and correction of four ID/EN economy labels) passed Next.js 16.4.3/TypeScript with Node.js 24.x, exactly 56 uploaded source files each. Live Vercel OIDC/WIF is now verified with exact team/project IDs and production-only trust. Final smoke at `2026-11-02T01:28:37.888Z` passes public ID/EN/account pages, BFF Auth/inspector 200, no-session/forged player JWT 401, direct anonymous Cloud Run 403 and response cache/workload-header boundaries. Inspector mismatch counts remain zero. API revision `00002-mnp` restricts browser origin to the canonical staging domain. Supabase Site URL and six exact hosted/local callbacks are saved. [Frontend execution](../artifacts/v06-frontend-cloud-execution.json), [live smoke](../artifacts/v06-hosted-frontend-smoke.json), [review/results](STAGING_FRONTEND_CLOUD_REVIEW_V0.6.md). No additional worker or backend build, scheduler, Broadcast or budget control was created. Real hosted player login/journeys, recovery delivery, performance/soak and other release gates remain unverified; the read-only smoke is not a P95 performance certificate.

At the initial architecture verification, Supabase project configuration was absent (`supabase_configured=false` in the archived inspection). The owner subsequently supplied public Auth configuration; provider settings and the ES256 JWKS endpoint responded successfully. See [Auth setup](SUPABASE_AUTH_SETUP.md) for the activation and remaining Dashboard/email configuration. Real account signup/login/email/recovery, Supabase private-channel authorization and external Broadcast delivery are not certified by mocked provider tests. Docker is unavailable; container build and Compose execution are not verified on this computer. GitHub CI and Cloud Run/Vercel files have been prepared but not run in a hosted account. Cloud IAM, production database-role provisioning, staging e2e, performance/soak testing, cost alerts and off-device backups remain required before public release. There is no new public deployment or GitHub push.
