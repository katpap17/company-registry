package company

import (
	"errors"
	"strings"
)

var (
	// ErrNotFound means that no company has this ID.
	ErrNotFound = errors.New("company not found")
	// ErrNameTaken means that another company has this name.
	ErrNameTaken = errors.New("another company has this name")
	// ErrEmptyPatch means that a patch has no fields.
	ErrEmptyPatch = errors.New("the patch must contain at least one field")
)

// FieldError says what is wrong with one field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError lists every field that breaks a rule.
type ValidationError struct {
	Fields []FieldError
}

func (e ValidationError) Error() string {
	var problems []string
	for _, f := range e.Fields {
		problems = append(problems, f.Field+" "+f.Message)
	}
	return "invalid company: " + strings.Join(problems, ", ")
}
