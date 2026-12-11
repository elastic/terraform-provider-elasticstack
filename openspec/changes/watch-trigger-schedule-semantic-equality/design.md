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
- **Canonicalize towards the stored form.** Both sides are turned into arrays, cron keys and numbers. Values
  Elasticsearch keeps as sets (hourly minutes; days, months and times of `weekly`, `monthly` and `yearly`)
  are de-duplicated and sorted, which makes the comparison independent of the set iteration order.
  `daily.at` is a list in Elasticsearch (order and duplicates are kept on 9.6), so it is not sorted and a
  reorder stays a diff.
- **Fill Elasticsearch's defaults.** An absent or empty field gets the value Elasticsearch fills in (minute
  `0`, midnight, `MON`, day `1`, `JAN`) before canonicalizing. An empty `weekly`, `monthly` or `yearly`
  array becomes one default entry, as the schedule parsers do with `times.isEmpty()`. Because day times are resolved to
  `{"hour":[…],"minute":[…]}`, it does not matter whether a version renders the default as `"midnight"` or
  as an object.
- **Whole numbers only.** Numeric strings are parsed with `strconv.Atoi`, so `NaN`, `Inf` and `1e1` stay
  strings: they cannot break JSON encoding and do not compare equal to a number.
- **One table per name set.** Week days and months are each a `nameTable`: the cron keys in calendar order
  plus one map from every accepted spelling to its position, giving key lookup and sort rank in O(1).
- **Day times compare by hour and minute.** `DayTimes.equals` compares only the hour and minute arrays, so
  `weekly`/`monthly`/`yearly` keep one of `"noon"`, `"12:00"` and `{"hour":12}` (the first one added) and drop
  the others. The function resolves every day time that parses to `{"hour":[…],"minute":[…]}` before
  de-duplicating, so the spellings collapse on both sides. `daily` keeps its times in a list and stores every
  spelling; resolving them there too only treats spellings of the same time as equal. Strings that do not parse
  are kept, so Elasticsearch still rejects them.
- **Leave unknown values alone.** Unrecognized names or shapes are passed through, so a typo is still a
  diff and Elasticsearch still rejects it.

## Risks

- Practitioner JSON stays in state after apply. After `terraform import` state holds the stored form; a plan
  against shorthand configuration is still empty because the comparison is semantic.
