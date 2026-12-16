package filter

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/allisonhere/tidemail/internal/mailtag"
)

// validAction reports whether t is an action a rule can have.
func validAction(t string) bool {
	return slices.Contains(actionNames(), t)
}

// validOp reports whether op is an operator any field uses.
func validOp(op string) bool {
	return slices.Contains(operatorNames(), op) || tagOp(op)
}

// Parse decodes a rule from JSON. It tolerates surrounding prose or Markdown code
// fences (LLMs often wrap JSON), then validates the result.
func Parse(text string, folders []string) (Rule, error) {
	raw := extractJSON(text)
	if raw == "" {
		return Rule{}, fmt.Errorf("no JSON object found in response")
	}
	var r Rule
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return Rule{}, fmt.Errorf("invalid filter JSON: %w", err)
	}
	if r.Match == "" {
		r.Match = MatchAll
	}
	if r.Action.Type == ActionMove {
		r.Action.Target = strings.TrimSpace(r.Action.Target)
	}
	if r.Action.Type == ActionTag {
		r.Action.Target = cleanTagName(r.Action.Target)
	}
	r.Action.Key = "" // resolved from the tag's name, never taken from a model
	if err := Validate(r, folders); err != nil {
		return Rule{}, err
	}
	return r, nil
}

// extractJSON returns the substring from the first '{' to the last '}', which
// strips code fences and any leading/trailing commentary.
func extractJSON(text string) string {
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start < 0 || end < 0 || end < start {
		return ""
	}
	return text[start : end+1]
}

// Validate checks that a rule uses known fields/operators/actions and that a
// "move" action has a destination. Move targets may name new folders; TideMail
// creates them in the rule's account scope when the rule is saved.
func Validate(r Rule, _ []string) error {
	switch r.Match {
	case MatchAll, MatchAny:
	default:
		return fmt.Errorf("invalid match mode %q", r.Match)
	}
	if len(r.Conditions) == 0 {
		return fmt.Errorf("rule has no conditions")
	}
	for _, c := range r.Conditions {
		spec, ok := SpecFor(c.Field)
		if !ok {
			return fmt.Errorf("unknown field %q", c.Field)
		}
		if !validOp(c.Op) {
			return fmt.Errorf("unknown operator %q", c.Op)
		}
		switch spec.Kind {
		case ValueBool:
			if _, ok := attachmentWant(c.Op, c.Value); !ok {
				return fmt.Errorf("has_attachment only accepts op %q or %q, with value %q, %q, or empty (meaning %q)",
					OpIsTrue, OpEquals, "true", "false", "true")
			}
			continue
		case ValueTag:
			if !spec.Accepts(c.Op) {
				return fmt.Errorf("tag only accepts op %q or %q", OpHas, OpNotHas)
			}
		default:
			if !spec.Accepts(c.Op) {
				return fmt.Errorf("op %q does not work on the %s field", c.Op, c.Field)
			}
		}
		if strings.TrimSpace(c.Value) == "" {
			return fmt.Errorf("condition on %q has an empty value", c.Field)
		}
	}
	if !validAction(r.Action.Type) {
		return fmt.Errorf("unknown action %q", r.Action.Type)
	}
	if r.Action.Type == ActionMove {
		if strings.TrimSpace(r.Action.Target) == "" {
			return fmt.Errorf("move action requires a target folder")
		}
	}
	if r.Action.Type == ActionTag {
		if err := mailtag.ValidateName(r.Action.Target); err != nil {
			return err
		}
	}
	return nil
}

// Summary renders a short human-readable description of the rule for the UI.
func (r Rule) Summary() string {
	parts := make([]string, 0, len(r.Conditions))
	for _, c := range r.Conditions {
		if c.Field == FieldTag {
			parts = append(parts, tagSummary(c))
			continue
		}
		if c.Field == FieldHasAttachment {
			// want, ok default to false if somehow invalid (shouldn't happen
			// post-Validate); say so plainly rather than print the wrong polarity.
			if want, ok := attachmentWant(c.Op, c.Value); ok && want {
				parts = append(parts, "has attachment")
			} else if ok {
				parts = append(parts, "has no attachment")
			} else {
				parts = append(parts, "has attachment (invalid condition)")
			}
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s %q", c.Field, strings.ReplaceAll(c.Op, "_", " "), c.Value))
	}
	joiner := " AND "
	if r.Match == MatchAny {
		joiner = " OR "
	}
	act := r.Action.Type
	if r.Action.Type == ActionMove && r.Action.Target != "" {
		act = "move → " + r.Action.Target
	}
	if r.Action.Type == ActionTag {
		act = fmt.Sprintf("add tag %q", r.Action.Target)
	}
	return strings.Join(parts, joiner) + "  ⇒  " + act
}
