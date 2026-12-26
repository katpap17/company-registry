package company

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"
)

func validInput() CreateInput {
	return CreateInput{
		Name:       new("Acme"),
		Employees:  new(int32(25)),
		Registered: new(true),
		Type:       new(SoleProprietorship),
	}
}

func TestNew(t *testing.T) {
	in := validInput()
	in.Description = new("Makes everything")
	athens := time.FixedZone("Athens", 2*60*60)
	now := time.Date(2026, 12, 24, 12, 0, 0, 123456789, athens)

	c, err := New(in, now)
	if err != nil {
		t.Fatal(err)
	}

	if c.Name != "Acme" || *c.Description != "Makes everything" || c.Employees != 25 ||
		!c.Registered || c.Type != SoleProprietorship {
		t.Errorf("the company does not match the input: %+v", c)
	}
	if c.ID == uuid.Nil() {
		t.Error("the company has no ID")
	}
	want := time.Date(2026, 12, 24, 10, 0, 0, 123456000, time.UTC)
	if c.CreatedAt != want || c.UpdatedAt != want {
		t.Errorf("times = %v and %v, want %v", c.CreatedAt, c.UpdatedAt, want)
	}
}

func TestNewTrimsTheName(t *testing.T) {
	tests := []struct{ in, want string }{
		{" Acme ", "Acme"},
		{"\tAcme\n", "Acme"},
		{" Acme Foods ", "Acme Foods"},
		{"  " + strings.Repeat("a", 200) + "  ", strings.Repeat("a", 200)},
	}
	for _, tt := range tests {
		in := validInput()
		in.Name = &tt.in
		c, err := New(in, time.Now())
		if err != nil {
			t.Errorf("name %q: %v", tt.in, err)
		} else if c.Name != tt.want {
			t.Errorf("name %q was saved as %q, want %q", tt.in, c.Name, tt.want)
		}
	}
}

func TestNewRules(t *testing.T) {
	tests := []struct {
		name       string
		change     func(*CreateInput)
		wantFields []string // the invalid fields, none means valid
	}{
		{"valid", func(*CreateInput) {}, nil},

		{"name is missing", func(in *CreateInput) { in.Name = nil }, []string{"name"}},
		{"name is empty", func(in *CreateInput) { in.Name = new("") }, []string{"name"}},
		{"name is only spaces", func(in *CreateInput) { in.Name = new("   ") }, []string{"name"}},
		{"name has 200 letters", func(in *CreateInput) { in.Name = new(strings.Repeat("a", 200)) }, nil},
		{"name has 201 letters", func(in *CreateInput) { in.Name = new(strings.Repeat("a", 201)) }, []string{"name"}},
		{"name has 200 Greek letters", func(in *CreateInput) { in.Name = new(strings.Repeat("Ω", 200)) }, nil},
		{"name has 201 Greek letters", func(in *CreateInput) { in.Name = new(strings.Repeat("Ω", 201)) }, []string{"name"}},
		{"name has a zero character", func(in *CreateInput) { in.Name = new("a\x00b") }, []string{"name"}},

		{"description is empty", func(in *CreateInput) { in.Description = new("") }, nil},
		{"description has 3000 Greek letters", func(in *CreateInput) { in.Description = new(strings.Repeat("Ω", 3000)) }, nil},
		{"description has 3001 letters", func(in *CreateInput) { in.Description = new(strings.Repeat("a", 3001)) }, []string{"description"}},
		{"description has a zero character", func(in *CreateInput) { in.Description = new("a\x00b") }, []string{"description"}},

		{"employees is missing", func(in *CreateInput) { in.Employees = nil }, []string{"employees"}},
		{"employees is zero", func(in *CreateInput) { in.Employees = new(int32(0)) }, nil},
		{"employees is negative", func(in *CreateInput) { in.Employees = new(int32(-1)) }, []string{"employees"}},

		{"registered is missing", func(in *CreateInput) { in.Registered = nil }, []string{"registered"}},
		{"registered is false", func(in *CreateInput) { in.Registered = new(false) }, nil},

		{"type is missing", func(in *CreateInput) { in.Type = nil }, []string{"type"}},
		{"type is Corporations", func(in *CreateInput) { in.Type = new(Type("Corporations")) }, nil},
		{"type is NonProfit", func(in *CreateInput) { in.Type = new(Type("NonProfit")) }, nil},
		{"type is Cooperative", func(in *CreateInput) { in.Type = new(Type("Cooperative")) }, nil},
		{"type is Sole Proprietorship", func(in *CreateInput) { in.Type = new(Type("Sole Proprietorship")) }, nil},
		{"type is unknown", func(in *CreateInput) { in.Type = new(Type("Other")) }, []string{"type"}},
		{"type has the wrong case", func(in *CreateInput) { in.Type = new(Type("nonprofit")) }, []string{"type"}},

		{"everything is missing", func(in *CreateInput) { *in = CreateInput{} }, []string{"employees", "name", "registered", "type"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validInput()
			tt.change(&in)

			_, err := New(in, time.Now())

			if tt.wantFields == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var validation ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want a ValidationError", err)
			}
			var fields []string
			for _, f := range validation.Fields {
				fields = append(fields, f.Field)
			}
			slices.Sort(fields)
			if !slices.Equal(fields, tt.wantFields) {
				t.Errorf("invalid fields = %v, want %v", fields, tt.wantFields)
			}
		})
	}
}

// The JSON is what clients see, so renaming a field must not change it.
func TestCompanyJSON(t *testing.T) {
	created := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	c := Company{
		ID:          uuid.MustParse("7b0c5c0e-8a0f-4c57-9a55-2f6f0f3d1a11"),
		Name:        "Acme",
		Description: new("Makes everything"),
		Employees:   25,
		Registered:  true,
		Type:        SoleProprietorship,
		CreatedAt:   created,
		UpdatedAt:   created,
	}
	// The example from the design document.
	const example = `{
		"id": "7b0c5c0e-8a0f-4c57-9a55-2f6f0f3d1a11",
		"name": "Acme",
		"description": "Makes everything",
		"employees": 25,
		"registered": true,
		"type": "Sole Proprietorship",
		"created_at": "2026-12-24T10:00:00Z",
		"updated_at": "2026-12-24T10:00:00Z"
	}`
	var want bytes.Buffer
	if err := json.Compact(&want, []byte(example)); err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want.String() {
		t.Errorf("JSON = %s\nwant   %s", got, want.String())
	}
}

func TestApply(t *testing.T) {
	created := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	now := created.Add(time.Hour)
	before := Company{
		Name: "Acme", Description: new("Old text"), Employees: 25, Registered: true, Type: NonProfit,
		CreatedAt: created, UpdatedAt: created,
	}

	tests := []struct {
		name        string
		patch       string
		change      func(*Company) // what must be different, nil means nothing
		wantInvalid string         // the invalid field, empty means valid
	}{
		{"name", `{"name": " New "}`, func(c *Company) { c.Name = "New" }, ""},
		{"description", `{"description": "New text"}`, func(c *Company) { c.Description = new("New text") }, ""},
		{"zero employees", `{"employees": 0}`, func(c *Company) { c.Employees = 0 }, ""},
		{"not registered", `{"registered": false}`, func(c *Company) { c.Registered = false }, ""},
		{"type", `{"type": "Cooperative"}`, func(c *Company) { c.Type = Cooperative }, ""},
		{"two fields", `{"name": "New", "employees": 1}`, func(c *Company) { c.Name, c.Employees = "New", 1 }, ""},
		{"description is cleared", `{"description": null}`, func(c *Company) { c.Description = nil }, ""},
		{"same values", `{"name": "Acme ", "description": "Old text", "employees": 25}`, nil, ""},

		{"name is null", `{"name": null}`, nil, "name"},
		{"employees is null", `{"employees": null}`, nil, "employees"},
		{"registered is null", `{"registered": null}`, nil, "registered"},
		{"type is null", `{"type": null}`, nil, "type"},
		{"new value breaks a rule", `{"employees": -1}`, nil, "employees"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var patch PatchInput
			if err := json.Unmarshal([]byte(tt.patch), &patch); err != nil {
				t.Fatal(err)
			}

			got, changed, err := before.Apply(patch, now)

			if tt.wantInvalid != "" {
				var validation ValidationError
				if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != tt.wantInvalid {
					t.Errorf("error = %v, want one about %s", err, tt.wantInvalid)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := before
			if tt.change != nil {
				tt.change(&want)
				want.UpdatedAt = now
			}
			if !reflect.DeepEqual(got, want) || changed != (tt.change != nil) {
				t.Errorf("got %+v, changed %t, want %+v, changed %t", got, changed, want, tt.change != nil)
			}
		})
	}
}
