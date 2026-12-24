package company

import (
	"errors"
	"strings"
)

// ErrNameTaken means that another company has this name.
var ErrNameTaken = errors.New("another company has this name")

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
