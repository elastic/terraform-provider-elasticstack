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

// Cron keys in calendar order, as Elasticsearch's DayOfWeek and Month enums
// write them. Each key is reachable by its 1-based position, its lower-case
// form and the names in the matching aliases entry (DayOfWeek.resolve,
// Month.resolve).
var (
	watcherDayOfWeekOrder   = []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"}
	watcherDayOfWeekAliases = [][]string{
		{"sunday"}, {"monday"}, {"tuesday"}, {"wednesday"}, {"thursday"}, {"friday"}, {"saturday"},
	}
	watcherDayOfWeekKeys = watcherNameKeys(watcherDayOfWeekOrder, watcherDayOfWeekAliases)

	watcherMonthOrder   = []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}
	watcherMonthAliases = [][]string{
		{"january", "first"}, {"february"}, {"march"}, {"april"}, {}, {"june"},
		{"july"}, {"august"}, {"september"}, {"october"}, {"november"}, {"december", "last"},
	}
	watcherMonthKeys = watcherNameKeys(watcherMonthOrder, watcherMonthAliases)
)

func watcherNameKeys(order []string, aliases [][]string) map[string]string {
	keys := make(map[string]string)
	for i, key := range order {
		keys[strconv.Itoa(i+1)] = key
		keys[strings.ToLower(key)] = key
		for _, alias := range aliases[i] {
			keys[alias] = key
		}
	}
	return keys
}

const (
	watcherMonthDayFirst = "first_day"
	watcherMonthDayLast  = "last_day"
	watcherLastMonthDay  = 32
)

// canonicalizeWatchTrigger returns the trigger in the form Elasticsearch
// stores a schedule trigger, used for semantic equality:
//
//   - hourly.minute, daily.at and the on/in/at fields of weekly, monthly and
//     yearly entries become arrays, and a single weekly, monthly or yearly
//     object becomes a one-element array.
//   - Week days and months become their cron keys (SUN..SAT, JAN..DEC), month
//     days become numbers (first_day = 1, last_day = 32).
//   - Values Elasticsearch keeps as sets (minutes, days, months, times) are
//     de-duplicated and sorted.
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
		if minute, ok := hourly["minute"]; ok {
			newHourly["minute"] = canonicalNumberSet(minute, nil)
		}
		out["hourly"] = newHourly
	}
	if daily, ok := schedule["daily"].(map[string]any); ok {
		newDaily := maps.Clone(daily)
		if at, ok := daily["at"]; ok {
			newDaily["at"] = canonicalDayTimes(at)
		}
		out["daily"] = newDaily
	}
	if weekly, ok := schedule["weekly"]; ok {
		out["weekly"] = canonicalTimesList(weekly, func(entry map[string]any) {
			canonicalizeKey(entry, "on", func(v any) any { return canonicalNameSet(v, watcherDayOfWeekKeys, watcherDayOfWeekOrder) })
		})
	}
	if monthly, ok := schedule["monthly"]; ok {
		out["monthly"] = canonicalTimesList(monthly, func(entry map[string]any) {
			canonicalizeKey(entry, "on", canonicalMonthDays)
		})
	}
	if yearly, ok := schedule["yearly"]; ok {
		out["yearly"] = canonicalTimesList(yearly, func(entry map[string]any) {
			canonicalizeKey(entry, "in", func(v any) any { return canonicalNameSet(v, watcherMonthKeys, watcherMonthOrder) })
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

// canonicalTimesList handles weekly, monthly and yearly: a single object or an
// array of objects, each with an "at" list of day times plus the fields
// canonicalized by fn.
func canonicalTimesList(v any, fn func(map[string]any)) any {
	items := asList(v)
	out := make([]any, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		newEntry := maps.Clone(entry)
		canonicalizeKey(newEntry, "at", canonicalDayTimes)
		fn(newEntry)
		out = append(out, newEntry)
	}
	return out
}

// canonicalDayTimes canonicalizes a list of day times. Every time that parses
// ("noon", "midnight", "17:30" or an object with hour and minute) becomes an
// object with hour and minute as sorted number sets, the identity
// Elasticsearch's DayTimes uses for equality, so spellings of the same time
// collapse into one entry. Times that do not parse are kept as written.
func canonicalDayTimes(v any) any {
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
	return sortedUnique(out, func(a, b any) int { return strings.Compare(jsonKey(a), jsonKey(b)) })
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

// canonicalNumberSet turns a number, numeric string or list of them into a
// sorted, de-duplicated list of numbers. Unparseable entries are kept and
// sorted after the numbers.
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
				if n, err := strconv.ParseFloat(s, 64); err == nil {
					item = n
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
func canonicalNameSet(v any, keys map[string]string, order []string) any {
	items := asList(v)
	out := make([]any, 0, len(items))
	for _, item := range items {
		var raw string
		switch t := item.(type) {
		case string:
			raw = strings.ToLower(t)
		case float64:
			raw = strconv.FormatFloat(t, 'f', -1, 64)
		}
		if key, ok := keys[raw]; ok {
			item = key
		}
		out = append(out, item)
	}
	rank := func(v any) int {
		if s, ok := v.(string); ok {
			if i := slices.Index(order, s); i >= 0 {
				return i
			}
		}
		return len(order)
	}
	return sortedUnique(out, func(a, b any) int {
		if c := rank(a) - rank(b); c != 0 {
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
