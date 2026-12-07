## Context

Elasticsearch's schedule classes (`DailySchedule`, `HourlySchedule`, `WeeklySchedule`, `MonthlySchedule`,
`YearlySchedule` and `support/*Times`) only write the single-value form when the `normalize` parameter is
set. The Get Watch API does not set it, so the stored watch is returned with arrays everywhere. Parsing
also resolves names (`DayOfWeek.resolve`, `Month.resolve`, `MonthTimes.parseDayValue`) and collects days,
months and times into sets (`EnumSet`, sorted `int[]`, `HashSet<DayTimes>`).

## Decisions

- **Reuse `JSONWithDefaultsType`.** The type already runs a pure function on both values before the
  normalized JSON comparison, and the Framework keeps the prior value when they are equal. A
  trigger-specific function plugs into it without new type code.
- **Canonicalize towards the stored form.** Both sides are turned into arrays, cron keys and numbers, then
  de-duplicated and sorted. Sorting is safe because Elasticsearch treats these values as sets, and it makes
  the comparison independent of the set iteration order Elasticsearch returns.
- **Day times compare by hour and minute.** `DayTimes.equals` compares only the hour and minute arrays, so
  `weekly`/`monthly`/`yearly` keep one of `"noon"`, `"12:00"` and `{"hour":12}` (the first one added) and drop
  the others. The function resolves every day time that parses to `{"hour":[…],"minute":[…]}` before
  de-duplicating, so the spellings collapse on both sides. `daily` keeps its times in a list and stores every
  spelling; resolving them there too only treats spellings of the same time as equal. Strings that do not parse
  are kept, so Elasticsearch still rejects them.
- **Leave unknown values alone.** Unrecognized names or shapes are passed through, so a typo is still a
  diff and Elasticsearch still rejects it.
- **No defaults.** Filling Elasticsearch defaults for omitted schedule fields (`weekly.on` = Monday,
  midnight times) would need the exact default rendering per version; it is left out to keep the change
  small.

## Risks

- Practitioner JSON stays in state after apply. After `terraform import` state holds the stored form; a plan
  against shorthand configuration is still empty because the comparison is semantic.
