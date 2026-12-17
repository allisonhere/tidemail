package filter

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
)

// Every field and operator the registry offers builds a condition that the
// rest of the package accepts and reads back to the same choice.
func TestRegistryConditionsValidateAndRoundTrip(t *testing.T) {
	for _, spec := range Fields() {
		for i := range spec.Operators {
			c := spec.Condition(i, "value")
			rule := Rule{Match: MatchAll, Conditions: []Condition{c}, Action: Action{Type: ActionArchive}}
			if err := Validate(rule, nil); err != nil {
				t.Errorf("%s/%s: Validate: %v", spec.Name, spec.Operators[i].Label, err)
			}
			if got := spec.OperatorIndex(c); got != i {
				t.Errorf("%s: operator %d read back as %d", spec.Name, i, got)
			}
		}
	}
	// An operator that implies a value ignores what was typed.
	attachment, _ := SpecFor(FieldHasAttachment)
	if c := attachment.Condition(1, "typed"); c.Value != "false" {
		t.Errorf("attachment value = %q, want the implied false", c.Value)
	}
	if !(Rule{Conditions: []Condition{attachment.Condition(1, "")}}).Matches(db.Message{HasAttachment: false}) {
		t.Error("is absent should match a message without an attachment")
	}
}

func TestRegistryDrivesValidationAndThePrompt(t *testing.T) {
	// A text operator is wrong on a tag, and a tag operator on a header.
	for _, c := range []Condition{
		{Field: FieldTag, Op: OpStartsWith, Value: "x"},
		{Field: FieldFrom, Op: OpHas, Value: "x"},
		{Field: FieldFrom, Op: OpIsTrue, Value: "x"},
	} {
		rule := Rule{Match: MatchAll, Conditions: []Condition{c}, Action: Action{Type: ActionArchive}}
		if Validate(rule, nil) == nil {
			t.Errorf("%+v should be rejected", c)
		}
	}
	prompt := Prompt("archive it", nil, nil, nil)
	for _, spec := range Fields() {
		if !strings.Contains(prompt, spec.Name) {
			t.Errorf("prompt does not mention field %s", spec.Name)
		}
	}
	for _, a := range Actions() {
		if !strings.Contains(prompt, a.Type) {
			t.Errorf("prompt does not mention action %s", a.Type)
		}
	}
}

func TestFieldAcceptsOperatorsByKind(t *testing.T) {
	attachment, _ := SpecFor(FieldHasAttachment)
	for _, op := range []string{OpIsTrue, OpEquals} {
		if !attachment.Accepts(op) {
			t.Errorf("has_attachment should accept %q", op)
		}
	}
	for _, op := range []string{OpContains, OpNotContains, OpStartsWith, OpEndsWith, OpHas} {
		if attachment.Accepts(op) {
			t.Errorf("has_attachment should reject %q", op)
		}
	}
	tag, _ := SpecFor(FieldTag)
	for _, op := range []string{OpHas, OpNotHas} {
		if !tag.Accepts(op) {
			t.Errorf("tag should accept %q", op)
		}
	}
	if tag.Accepts(OpStartsWith) {
		t.Error("tag should reject starts_with")
	}
	from, _ := SpecFor(FieldFrom)
	if !from.Accepts(OpContains) {
		t.Error("from should accept contains")
	}
	for _, op := range []string{OpHas, OpNotHas, OpIsTrue} {
		if from.Accepts(op) {
			t.Errorf("from should reject %q", op)
		}
	}
}

func TestFieldConditionClampsOperatorIndex(t *testing.T) {
	from, _ := SpecFor(FieldFrom)
	for _, operator := range []int{-1, 0, len(from.Operators)} {
		got := from.Condition(operator, "value")
		if got.Op != from.Operators[0].Op || got.Field != FieldFrom {
			t.Errorf("Condition(%d) = %+v, want first operator", operator, got)
		}
	}
}
