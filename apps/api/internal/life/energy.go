package life

import (
	"fmt"
	"strings"
)

// recoveryMicrosecondsSQL is shared by persisted command recovery and read-only
// projections. The SQL always refers to the current life.profiles alias p.
// Its only variable is a compile-time positional parameter, never user input.
func recoveryMicrosecondsSQL(nowArgument int) string {
	if nowArgument < 1 || nowArgument > 10 {
		panic("invalid energy time parameter")
	}
	return strings.ReplaceAll(`p.energy_remainder_us + GREATEST(0,
 floor(extract(epoch FROM GREATEST(interval '0', {now}::timestamptz-p.energy_at))*1000000)::bigint
 - COALESCE((SELECT sum(floor(extract(epoch FROM
    LEAST({now}::timestamptz,w.ends_at)-GREATEST(p.energy_at,w.starts_at))*1000000)::bigint)
   FROM economy.employment_contracts w JOIN life.activity_costs c
     ON c.actor_id=w.employee_id AND c.source_type='work' AND c.source_id=w.id
   JOIN life.states st ON st.world_id=p.world_id
   WHERE w.employee_id=p.actor_id AND w.starts_at>=st.work_recovery_from
     AND w.starts_at<{now} AND w.ends_at>p.energy_at AND p.energy_at<{now}),0)::bigint)`, "{now}", fmt.Sprintf("$%d", nowArgument))
}

// ProjectedEnergySQL reports what the next legitimate command would recover,
// without writing energy, timestamps or activity costs during a read request.
func ProjectedEnergySQL(nowArgument int) string {
	return "LEAST(100,p.energy+LEAST(20,(" + recoveryMicrosecondsSQL(nowArgument) + ")/60000000)::integer*5)"
}
