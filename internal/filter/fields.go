package filter

import (
	"slices"

	"github.com/allisonhere/tidemail/internal/db"
)

// The field and action registry is the one place that says what a rule can
// test and do. Matching, validation, the AI prompt and the manual rule form
// all read it, so a new kind of condition is a new entry here.

// ValueKind says how a condition's value is entered and matched.
type ValueKind int

const (
	// ValueText is free text compared against a header or the body.
	ValueText ValueKind = iota
	// ValueBool is a yes/no fact; the operator carries the answer.
	ValueBool
	// ValueTag is the name of a tag.
	ValueTag
)

// Operator is one way to compare a field. Label is what a person reads. Value,
// when set, is the value the operator implies, so none is entered.
type Operator struct {
	Op    string
	Label string
	Value string
}

// FieldSpec describes a field a condition can test.
type FieldSpec struct {
	Name      string
	Label     string
	Kind      ValueKind
	Operators []Operator
	text      func(db.Message) string // ValueText only: what the operators compare
}

var textOperators = []Operator{
	{Op: OpContains, Label: "contains"},
	{Op: OpNotContains, Label: "does not contain"},
	{Op: OpEquals, Label: "is"},
	{Op: OpStartsWith, Label: "starts with"},
	{Op: OpEndsWith, Label: "ends with"},
}

var fieldSpecs = []FieldSpec{
	{Name: FieldFrom, Label: "From", Kind: ValueText, Operators: textOperators, text: func(m db.Message) string { return m.From }},
	{Name: FieldTo, Label: "To", Kind: ValueText, Operators: textOperators, text: func(m db.Message) string { return m.To }},
	{Name: FieldCC, Label: "Cc", Kind: ValueText, Operators: textOperators, text: func(m db.Message) string { return m.CC }},
	{Name: FieldSubject, Label: "Subject", Kind: ValueText, Operators: textOperators, text: func(m db.Message) string { return m.Subject }},
	{Name: FieldBody, Label: "Body", Kind: ValueText, Operators: textOperators, text: func(m db.Message) string { return m.BodyText }},
	{Name: FieldHasAttachment, Label: "Attachment", Kind: ValueBool, Operators: []Operator{
		{Op: OpIsTrue, Label: "is present", Value: "true"},
		{Op: OpIsTrue, Label: "is absent", Value: "false"},
	}},
	{Name: FieldTag, Label: "Tag", Kind: ValueTag, Operators: []Operator{
		{Op: OpHas, Label: "is"},
		{Op: OpNotHas, Label: "is not"},
	}},
}

// Fields lists the fields in the order a form shows them.
func Fields() []FieldSpec { return slices.Clone(fieldSpecs) }

// SpecFor returns the field called name.
func SpecFor(name string) (FieldSpec, bool) {
	for _, f := range fieldSpecs {
		if f.Name == name {
			return f, true
		}
	}
	return FieldSpec{}, false
}

// Accepts reports whether op may appear on a condition for this field. Tags
// also take the operators a model reaches for, which resolution normalizes; a
// yes/no field takes is_true or equals.
func (f FieldSpec) Accepts(op string) bool {
	switch f.Kind {
	case ValueTag:
		return tagOp(op)
	case ValueBool:
		return op == OpIsTrue || op == OpEquals
	}
	return slices.ContainsFunc(f.Operators, func(o Operator) bool { return o.Op == op })
}

// OperatorIndex is the position in Operators of the operator a condition
// uses, or 0 when it matches none.
func (f FieldSpec) OperatorIndex(c Condition) int {
	switch f.Kind {
	case ValueBool:
		if want, ok := attachmentWant(c.Op, c.Value); ok && !want {
			return 1
		}
		return 0
	case ValueTag:
		if !tagWanted(c.Op) {
			return 1
		}
		return 0
	}
	for i, o := range f.Operators {
		if o.Op == c.Op {
			return i
		}
	}
	return 0
}

// Condition builds a condition of this field from an operator choice and the
// entered value; an operator that implies a value ignores what was entered.
func (f FieldSpec) Condition(operator int, value string) Condition {
	if operator < 0 || operator >= len(f.Operators) {
		operator = 0
	}
	op := f.Operators[operator]
	if op.Value != "" {
		value = op.Value
	}
	return Condition{Field: f.Name, Op: op.Op, Value: value}
}

// operatorNames lists every operator the fields use, once, in field order.
func operatorNames() []string {
	var out []string
	for _, f := range fieldSpecs {
		for _, o := range f.Operators {
			if !slices.Contains(out, o.Op) {
				out = append(out, o.Op)
			}
		}
	}
	return out
}

func fieldNames() []string {
	out := make([]string, len(fieldSpecs))
	for i, f := range fieldSpecs {
		out[i] = f.Name
	}
	return out
}

// ActionSpec describes what a rule can do to mail it matches.
type ActionSpec struct {
	Type        string
	Label       string
	NeedsTarget bool // a destination folder is required
	NeedsTag    bool // a tag to add is required
}

var actionSpecs = []ActionSpec{
	{Type: ActionMove, Label: "Move to folder", NeedsTarget: true},
	{Type: ActionMarkRead, Label: "Mark as read"},
	{Type: ActionTag, Label: "Add tag", NeedsTag: true},
	{Type: ActionArchive, Label: "Archive"},
	{Type: ActionDelete, Label: "Delete"},
	{Type: ActionSpam, Label: "Mark as spam"},
}

// Actions lists the actions in the order a form shows them.
func Actions() []ActionSpec { return slices.Clone(actionSpecs) }

func actionNames() []string {
	out := make([]string, len(actionSpecs))
	for i, a := range actionSpecs {
		out[i] = a.Type
	}
	return out
}
