// Licensed to Elasticsearch B.V. under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. Elasticsearch B.V. licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package watch

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
)

// nameTable maps the spellings Elasticsearch's DayOfWeek and Month enums
// accept (DayOfWeek.resolve, Month.resolve) to their cron keys. Entries are in
// calendar order; the first name of an entry is its cron key and the rest are
// aliases. Every entry is also reachable by its 1-based position and the
// lower-case form of its key.
type nameTable struct {
	keys  []string
	index map[string]int
}

func newNameTable(entries ...[]string) nameTable {
	t := nameTable{index: make(map[string]int)}
	for i, names := range entries {
		t.keys = append(t.keys, names[0])
		t.index[strconv.Itoa(i+1)] = i
		t.index[strings.ToLower(names[0])] = i
		for _, alias := range names[1:] {
			t.index[alias] = i
		}
	}
	return t
}

// key returns the cron key for a spelling.
func (t nameTable) key(spelling string) (string, bool) {
	i, ok := t.index[strings.ToLower(spelling)]
	if !ok {
		return "", false
	}
	return t.keys[i], true
}

// rank returns the calendar position of a cron key; anything else sorts last.
func (t nameTable) rank(v any) int {
	if s, ok := v.(string); ok {
		if i, ok := t.index[strings.ToLower(s)]; ok {
			return i
		}
	}
	return len(t.keys)
}

var (
	watcherWeekDays = newNameTable(
		[]string{"SUN", "sunday"}, []string{"MON", "monday"}, []string{"TUE", "tuesday"},
		[]string{"WED", "wednesday"}, []string{"THU", "thursday"}, []string{"FRI", "friday"},
		[]string{"SAT", "saturday"},
	)
	watcherMonths = newNameTable(
		[]string{"JAN", "january", "first"}, []string{"FEB", "february"}, []string{"MAR", "march"},
		[]string{"APR", "april"}, []string{"MAY"}, []string{"JUN", "june"},
		[]string{"JUL", "july"}, []string{"AUG", "august"}, []string{"SEP", "september"},
		[]string{"OCT", "october"}, []string{"NOV", "november"}, []string{"DEC", "december", "last"},
	)
)

const (
	watcherMonthDayFirst = "first_day"
	watcherMonthDayLast  = "last_day"
	watcherLastMonthDay  = 32
)

// Values Elasticsearch fills in when a schedule field is absent or an empty
// list (HourlySchedule, DailySchedule, WeekTimes, MonthTimes, YearTimes), in
// the shorthand form canonicalization accepts.
const (
	watcherDefaultMinute   = float64(0)
	watcherDefaultTime     = "midnight"
	watcherDefaultWeekDay  = "MON"
	watcherDefaultMonthDay = float64(1)
	watcherDefaultMonth    = "JAN"
)

// canonicalizeWatchTrigger returns the trigger in the form Elasticsearch
// stores a schedule trigger, used for semantic equality:
//
//   - hourly.minute, daily.at and the on/in/at fields of weekly, monthly and
//     yearly entries become arrays, and a single weekly, monthly or yearly
//     object becomes a one-element array.
//   - Week days and months become their cron keys (SUN..SAT, JAN..DEC), month
//     days become numbers (first_day = 1, last_day = 32).
//   - Values Elasticsearch keeps as sets (minutes; the days, months and times
//     of weekly, monthly and yearly entries) are de-duplicated and sorted.
//     Daily times are a list in Elasticsearch, so their order and duplicates
//     are kept.
//   - Absent or empty fields get the default Elasticsearch fills in: minute 0,
//     midnight, MON, day 1 and JAN. An empty weekly, monthly or yearly array
//     becomes one entry with those defaults.
//
// Values the provider cannot interpret are left untouched, so Elasticsearch
// keeps reporting configuration errors. The input is never mutated.
func canonicalizeWatchTrigger(model map[string]any) map[string]any {
	schedule, ok := model["schedule"].(map[string]any)
	if !ok {
		return model
	}

	out := maps.Clone(schedule)
	if hourly, ok := schedule["hourly"].(map[string]any); ok {
		newHourly := maps.Clone(hourly)
		setDefault(newHourly, "minute", watcherDefaultMinute)
		canonicalizeKey(newHourly, "minute", func(v any) any { return canonicalNumberSet(v, nil) })
		out["hourly"] = newHourly
	}
	if daily, ok := schedule["daily"].(map[string]any); ok {
		newDaily := maps.Clone(daily)
		setDefault(newDaily, "at", watcherDefaultTime)
		canonicalizeKey(newDaily, "at", canonicalDayTimeList)
		out["daily"] = newDaily
	}
	if weekly, ok := schedule["weekly"]; ok {
		out["weekly"] = canonicalTimesList(weekly, func(entry map[string]any) {
			setDefault(entry, "on", watcherDefaultWeekDay)
			canonicalizeKey(entry, "on", func(v any) any { return canonicalNameSet(v, watcherWeekDays) })
		})
	}
	if monthly, ok := schedule["monthly"]; ok {
		out["monthly"] = canonicalTimesList(monthly, func(entry map[string]any) {
			setDefault(entry, "on", watcherDefaultMonthDay)
			canonicalizeKey(entry, "on", canonicalMonthDays)
		})
	}
	if yearly, ok := schedule["yearly"]; ok {
		out["yearly"] = canonicalTimesList(yearly, func(entry map[string]any) {
			setDefault(entry, "in", watcherDefaultMonth)
			setDefault(entry, "on", watcherDefaultMonthDay)
			canonicalizeKey(entry, "in", func(v any) any { return canonicalNameSet(v, watcherMonths) })
			canonicalizeKey(entry, "on", canonicalMonthDays)
		})
	}

	result := maps.Clone(model)
	result["schedule"] = out
	return result
}

func canonicalizeKey(entry map[string]any, key string, fn func(any) any) {
	if v, ok := entry[key]; ok {
		entry[key] = fn(v)
	}
}

// setDefault sets key to def when it is absent or an empty list, as
// Elasticsearch does when it parses the schedule.
func setDefault(entry map[string]any, key string, def any) {
	v, ok := entry[key]
	if list, isList := v.([]any); ok && (!isList || len(list) > 0) {
		return
	}
	entry[key] = def
}

// canonicalTimesList handles weekly, monthly and yearly: a single object or an
// array of objects, each with an "at" set of day times plus the fields
// canonicalized by fn. An empty array becomes one default entry, as
// Elasticsearch does when it parses the schedule.
func canonicalTimesList(v any, fn func(map[string]any)) any {
	items := asList(v)
	if len(items) == 0 {
		items = []any{map[string]any{}}
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		newEntry := maps.Clone(entry)
		setDefault(newEntry, "at", watcherDefaultTime)
		canonicalizeKey(newEntry, "at", canonicalDayTimeSet)
		fn(newEntry)
		out = append(out, newEntry)
	}
	return out
}

// canonicalDayTimeList canonicalizes daily times, which Elasticsearch keeps
// in the order written, duplicates included.
func canonicalDayTimeList(v any) any {
	return canonicalDayTimes(v)
}

// canonicalDayTimeSet canonicalizes the times of a weekly, monthly or yearly
// entry, which Elasticsearch keeps as a set: spellings of the same time
// collapse into one entry and the result is sorted.
func canonicalDayTimeSet(v any) any {
	return sortedUnique(canonicalDayTimes(v), func(a, b any) int { return strings.Compare(jsonKey(a), jsonKey(b)) })
}

// canonicalDayTimes turns every day time that parses ("noon", "midnight",
// "17:30" or an object with hour and minute) into an object with hour and
// minute as sorted number sets, the identity Elasticsearch's DayTimes uses
// for equality. Times that do not parse are kept as written.
func canonicalDayTimes(v any) []any {
	items := asList(v)
	out := make([]any, 0, len(items))
	for _, item := range items {
		switch t := item.(type) {
		case string:
			if parsed, ok := parseDayTimeString(t); ok {
				item = parsed
			}
		case map[string]any:
			item = canonicalDayTimeObject(t)
		}
		out = append(out, item)
	}
	return out
}

// parseDayTimeString follows DayTimes.parse: "noon", "midnight", or "h:mm" /
// "hh:mm" with a valid hour and minute.
func parseDayTimeString(s string) (map[string]any, bool) {
	switch s {
	case "noon":
		return dayTime(12, 0), true
	case "midnight":
		return dayTime(0, 0), true
	}
	hourStr, minuteStr, found := strings.Cut(s, ":")
	if !found || strings.Contains(minuteStr, ":") || len(hourStr) < 1 || len(hourStr) > 2 || len(minuteStr) != 2 {
		return nil, false
	}
	hour, err := strconv.Atoi(hourStr)
	if err != nil || hour < 0 || hour > 23 {
		return nil, false
	}
	minute, err := strconv.Atoi(minuteStr)
	if err != nil || minute < 0 || minute > 59 {
		return nil, false
	}
	return dayTime(hour, minute), true
}

// canonicalDayTimeObject gives an object day time hour and minute as sorted
// number sets; an absent hour or minute is 0, as in DayTimes.parse.
func canonicalDayTimeObject(obj map[string]any) map[string]any {
	out := maps.Clone(obj)
	for _, key := range []string{"hour", "minute"} {
		if _, ok := out[key]; !ok {
			out[key] = []any{float64(0)}
			continue
		}
		canonicalizeKey(out, key, func(v any) any { return canonicalNumberSet(v, nil) })
	}
	return out
}

func dayTime(hour, minute int) map[string]any {
	return map[string]any{"hour": []any{float64(hour)}, "minute": []any{float64(minute)}}
}

func canonicalMonthDays(v any) any {
	return canonicalNumberSet(v, func(s string) (float64, bool) {
		switch strings.ToLower(s) {
		case watcherMonthDayFirst:
			return 1, true
		case watcherMonthDayLast:
			return watcherLastMonthDay, true
		}
		return 0, false
	})
}

// canonicalNumberSet turns a number, whole-number string or list of them into
// a sorted, de-duplicated list of numbers. Other entries are kept and sorted
// after the numbers.
func canonicalNumberSet(v any, keyword func(string) (float64, bool)) any {
	items := asList(v)
	out := make([]any, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			if keyword != nil {
				if n, ok := keyword(s); ok {
					item = n
				}
			}
			if _, stillString := item.(string); stillString {
				if n, err := strconv.Atoi(s); err == nil {
					item = float64(n)
				}
			}
		}
		out = append(out, item)
	}
	return sortedUnique(out, compareNumbersFirst)
}

// canonicalNameSet maps week day or month names and numbers to their cron
// keys and sorts them in calendar order. Unknown entries are kept and sorted
// after the known ones.
func canonicalNameSet(v any, names nameTable) any {
	items := asList(v)
	out := make([]any, 0, len(items))
	for _, item := range items {
		var raw string
		switch t := item.(type) {
		case string:
			raw = t
		case float64:
			raw = strconv.FormatFloat(t, 'f', -1, 64)
		}
		if key, ok := names.key(raw); ok {
			item = key
		}
		out = append(out, item)
	}
	return sortedUnique(out, func(a, b any) int {
		if c := names.rank(a) - names.rank(b); c != 0 {
			return c
		}
		return strings.Compare(jsonKey(a), jsonKey(b))
	})
}

func compareNumbersFirst(a, b any) int {
	na, aIsNum := a.(float64)
	nb, bIsNum := b.(float64)
	switch {
	case aIsNum && bIsNum:
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		}
		return 0
	case aIsNum:
		return -1
	case bIsNum:
		return 1
	}
	return strings.Compare(jsonKey(a), jsonKey(b))
}

func asList(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

func sortedUnique(items []any, cmp func(a, b any) int) []any {
	out := slices.Clone(items)
	slices.SortStableFunc(out, cmp)
	return slices.CompactFunc(out, func(a, b any) bool { return jsonKey(a) == jsonKey(b) })
}

func jsonKey(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func watchTriggerType() customtypes.JSONWithDefaultsType[map[string]any] {
	return customtypes.NewJSONWithDefaultsType(canonicalizeWatchTrigger)
}

func watchTriggerValue(s string) customtypes.JSONWithDefaultsValue[map[string]any] {
	return customtypes.NewJSONWithDefaultsValue(s, canonicalizeWatchTrigger)
}
