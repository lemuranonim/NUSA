# ADR 0010 — Adopt GDD v0.6 through compatible expansion

Status: adopted for the existing local alpha, 1 November 2026.

The project already has a persistent world, ledger, government and community. Recreating P01 or renumbering applied migrations would discard valid state. Therefore:

1. Preserve world/actor IDs, balances, contracts, electoral snapshots and immutable rulesets.
2. Move the actual actor and command relations into Core. Keep legacy SQL names as compatibility views during transition.
3. Separate authenticated user, character, actor and financial accounts. Legacy local identity is explicit and never treated as a verified Supabase account.
4. Make Social residency canonical; Governance reads it and retains only the necessary pre-social historical change points.
5. Project existing energy/skills and communications instead of creating independent writable copies.
6. Run production HTTP and durable jobs separately; keep the existing combined launcher for local use.
7. Wrap responses at composition and use one frontend transport adapter. Preserve legacy successful action status codes while new endpoints adopt the canonical contract.
8. Capture events atomically with source state and dispatch only privacy-safe invalidations remotely.
9. Keep `apps/api`/`apps/web` rather than introduce duplicate trees matching a greenfield folder diagram.
10. Treat real identity, staging, container execution and performance targets as unverified until the actual external environment is available and tested.

Tradeoffs: compatibility views and legacy kinds remain until a separately planned contract phase. Names predating accounts are preserved. The queue delegates completion to existing durable domain handlers rather than moving all job state to another table. These choices maintain one authority per concern and allow incremental migration.
