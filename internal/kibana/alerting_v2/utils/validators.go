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

// Package utils holds schema helpers shared by the Alerting v2 resource
// packages: the entity-id and duration validators and the "already exists,
// import instead" diagnostic builders that every resource needs with the
// same wording.
package utils

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework-validators/helpers/validatordiag"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var entityIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,150}$`)

// EntityIDValidator accepts the identifiers the Alerting v2 API allows for
// rules and action policies: 1-150 letters, digits, underscores, or hyphens.
func EntityIDValidator() validator.String {
	return stringvalidator.RegexMatches(
		entityIDPattern,
		"must be 1-150 characters of letters, digits, underscores, or hyphens",
	)
}

var durationPattern = regexp.MustCompile(`^(\d+)(ms|s|m|h|d|w)$`)

const (
	durationGrammarDescription = "must be an unsigned integer followed by one of ms, s, m, h, d, or w (for example 5m)"
	maxDuration                = 365 * 24 * time.Hour
	// maxDurationLength mirrors Kibana's MAX_DURATION_LENGTH. Only a value
	// padded with leading zeros can be this long and still be at most 365d.
	maxDurationLength = 32
)

var durationUnits = map[string]time.Duration{
	"ms": time.Millisecond,
	"s":  time.Second,
	"m":  time.Minute,
	"h":  time.Hour,
	"d":  24 * time.Hour,
	"w":  7 * 24 * time.Hour,
}

// DurationValidator accepts the Alerting v2 duration grammar: an unsigned
// integer followed by ms, s, m, h, d, or w, totalling at most 365 days.
func DurationValidator() validator.String {
	return durationValidator{}
}

// DurationValidatorAtLeast is DurationValidator with an additional lower
// bound, expressed in the same grammar (for example "5s"). It panics when
// minimum is not a valid duration so a schema typo fails at startup.
func DurationValidatorAtLeast(minimum string) validator.String {
	parsed, ok := parseDuration(minimum)
	if !ok {
		panic("utils.DurationValidatorAtLeast: invalid minimum duration " + minimum)
	}
	return durationValidator{minimum: parsed, minimumText: minimum}
}

type durationValidator struct {
	minimum     time.Duration
	minimumText string
}

func (v durationValidator) Description(_ context.Context) string {
	description := durationGrammarDescription + " and at most 365d"
	if v.minimum > 0 {
		description += " and at least " + v.minimumText
	}
	return description
}

func (v durationValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v durationValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !typeutils.IsKnown(req.ConfigValue) {
		return
	}
	value := req.ConfigValue.ValueString()
	parsed, ok := parseDuration(value)
	if !ok {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueMatchDiagnostic(req.Path, durationGrammarDescription, value))
		return
	}
	if len(value) > maxDurationLength {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "must be at most "+strconv.Itoa(maxDurationLength)+" characters long", value))
		return
	}
	if parsed > maxDuration {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "must be at most 365d", value))
		return
	}
	if v.minimum > 0 && parsed < v.minimum {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "must be at least "+v.minimumText, value))
	}
}

// parseDuration returns false for values outside the grammar. Amounts whose
// product with the unit would overflow time.Duration are clamped to one unit
// above maxDuration instead, so they fail the ceiling check with the right
// message rather than wrapping around to a small or negative value.
func parseDuration(value string) (time.Duration, bool) {
	match := durationPattern.FindStringSubmatch(value)
	if match == nil {
		return 0, false
	}
	unit := durationUnits[match[2]]
	amount, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || amount > int64(maxDuration/unit) {
		return maxDuration + unit, true
	}
	return time.Duration(amount) * unit, true
}

// UTF16LengthBetween accepts a string whose length in UTF-16 code units is
// between minimum and maximum, inclusive. Kibana validates string lengths with
// JavaScript's String.length, which counts UTF-16 code units, so a character
// outside the Basic Multilingual Plane (most emoji) counts as two. A validator
// counting code points would accept a value the API then rejects.
func UTF16LengthBetween(minimum, maximum int) validator.String {
	return utf16LengthBetween{minimum: minimum, maximum: maximum}
}

type utf16LengthBetween struct {
	minimum int
	maximum int
}

func (v utf16LengthBetween) Description(_ context.Context) string {
	return "string length must be between " + strconv.Itoa(v.minimum) + " and " + strconv.Itoa(v.maximum) +
		" UTF-16 code units (a character outside the Basic Multilingual Plane, such as most emoji, counts as 2)"
}

func (v utf16LengthBetween) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v utf16LengthBetween) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !typeutils.IsKnown(req.ConfigValue) {
		return
	}
	if length := UTF16Length(req.ConfigValue.ValueString()); length < v.minimum || length > v.maximum {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueLengthDiagnostic(req.Path, v.Description(ctx), strconv.Itoa(length)))
	}
}

// UTF16Length returns the number of UTF-16 code units in value, which is what
// JavaScript's String.length reports.
func UTF16Length(value string) int {
	length := 0
	for _, r := range value {
		length++
		if r > 0xFFFF && r != utf8.RuneError {
			length++
		}
	}
	return length
}

// NonEmptyListValidator rejects a configured empty list. The API rejects
// empty arrays, so the attribute must be omitted instead.
func NonEmptyListValidator() validator.List {
	return nonEmptyList{}
}

type nonEmptyList struct{}

func (nonEmptyList) Description(_ context.Context) string {
	return "must contain at least one item; omit the attribute instead of configuring an empty list"
}

func (v nonEmptyList) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (nonEmptyList) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if !typeutils.IsKnown(req.ConfigValue) || len(req.ConfigValue.Elements()) > 0 {
		return
	}
	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Empty list not allowed",
		"The list must contain at least one item. The API rejects empty lists, so omit the attribute instead of setting it to [].",
	)
}

// NoSurroundingWhitespaceValidator rejects a string with leading or trailing
// whitespace. Kibana trims such values on write, so the stored value would
// differ from the configuration and the apply would fail with an
// inconsistent result. A heredoc always ends in a newline, so the message
// points at chomp() and trimspace().
func NoSurroundingWhitespaceValidator() validator.String {
	return noSurroundingWhitespace{}
}

type noSurroundingWhitespace struct{}

func (noSurroundingWhitespace) Description(_ context.Context) string {
	return "must not start or end with whitespace"
}

func (v noSurroundingWhitespace) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (noSurroundingWhitespace) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !typeutils.IsKnown(req.ConfigValue) {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimFunc(value, isJSWhitespace) == value {
		return
	}
	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Leading or trailing whitespace",
		"Kibana trims leading and trailing whitespace from "+req.Path.String()+", so the value would not round-trip. "+
			"Remove the surrounding whitespace, for example with chomp() for a heredoc or trimspace().",
	)
}

// isJSWhitespace matches the characters JavaScript's String.prototype.trim()
// removes (WhiteSpace and LineTerminator), which differs from unicode.IsSpace:
// it includes U+FEFF and excludes U+0085.
func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', '\ufeff', '\u2028', '\u2029':
		return true
	}
	return unicode.Is(unicode.Zs, r)
}
