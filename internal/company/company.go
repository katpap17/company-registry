// Package company holds the company type and its rules.
package company

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

const (
	maxNameLength        = 15
	maxDescriptionLength = 3000
)

// Type is the kind of company.
type Type string

const (
	Corporations       Type = "Corporations"
	NonProfit          Type = "NonProfit"
	Cooperative        Type = "Cooperative"
	SoleProprietorship Type = "Sole Proprietorship"
)

type Company struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Employees   int32     `json:"employees"`
	Registered  bool      `json:"registered"`
	Type        Type      `json:"type"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateInput is what a client sends to create a company. Pointers show
// whether a field was sent.
type CreateInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Employees   *int32  `json:"employees"`
	Registered  *bool   `json:"registered"`
	Type        *Type   `json:"type"`
}

// New creates a company with a random ID. If the input breaks any rules, it
// returns a ValidationError that lists all of them.
func New(in CreateInput, now time.Time) (Company, error) {
	// Postgres keeps microseconds, so cut the rest off here. A company then
	// looks the same before and after it is saved.
	now = now.UTC().Truncate(time.Microsecond)

	c := Company{
		ID:          uuid.NewV4(),
		Description: in.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// A missing name or type stays empty, and validate rejects that. A missing
	// number or boolean would look like 0 or false, so it is checked here.
	var problems []FieldError
	if in.Name != nil {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if in.Type != nil {
		c.Type = *in.Type
	}
	if in.Employees != nil {
		c.Employees = *in.Employees
	} else {
		problems = append(problems, FieldError{"employees", "is required"})
	}
	if in.Registered != nil {
		c.Registered = *in.Registered
	} else {
		problems = append(problems, FieldError{"registered", "is required"})
	}

	problems = append(problems, c.validate()...)
	if len(problems) > 0 {
		return Company{}, ValidationError{Fields: problems}
	}
	return c, nil
}

// validate returns one FieldError for every broken rule.
func (c Company) validate() []FieldError {
	var problems []FieldError

	// Lengths are in characters, because a Greek letter takes two bytes.
	// Postgres cannot store the zero character.
	if c.Name == "" {
		problems = append(problems, FieldError{"name", "must not be empty"})
	}
	if utf8.RuneCountInString(c.Name) > maxNameLength {
		problems = append(problems, FieldError{"name", fmt.Sprintf("must be at most %d characters", maxNameLength)})
	}
	if strings.ContainsRune(c.Name, 0) {
		problems = append(problems, FieldError{"name", "must not contain the zero character"})
	}

	if c.Description != nil {
		if utf8.RuneCountInString(*c.Description) > maxDescriptionLength {
			problems = append(problems, FieldError{"description", fmt.Sprintf("must be at most %d characters", maxDescriptionLength)})
		}
		if strings.ContainsRune(*c.Description, 0) {
			problems = append(problems, FieldError{"description", "must not contain the zero character"})
		}
	}

	if c.Employees < 0 {
		problems = append(problems, FieldError{"employees", "must be zero or more"})
	}

	switch c.Type {
	case Corporations, NonProfit, Cooperative, SoleProprietorship:
	default:
		problems = append(problems, FieldError{"type", "must be Corporations, NonProfit, Cooperative or Sole Proprietorship"})
	}
	return problems
}
