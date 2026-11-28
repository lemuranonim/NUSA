-- Existing migrations/rulesets stay immutable. Preserve sub-minute recovery
-- while excluding funded work intervals, even across polling and restarts.
ALTER TABLE life.profiles ADD COLUMN energy_remainder_us bigint NOT NULL DEFAULT 0
 CHECK(energy_remainder_us>=0 AND energy_remainder_us<60000000);
ALTER TABLE life.states ADD COLUMN work_recovery_from timestamptz;
CREATE INDEX employment_energy_history ON economy.employment_contracts(employee_id,starts_at,ends_at);
