package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Plan is the package a tenant pays for. Its limits come later.
type Plan string

const (
	Standard Plan = "standard"
	Premium  Plan = "premium"
)

// Plans lists every valid plan.
var Plans = []Plan{Standard, Premium}

// MaxNameLength is the longest tenant or location name, in characters.
const MaxNameLength = 100

// Tenant is one customer company using Šank. Its ID is the tenant id that all
// services use to keep the companies' data apart.
type Tenant struct {
	ID        uuid.UUID
	Name      string
	Plan      Plan
	CreatedAt time.Time
}

// NewTenant checks the input and builds a tenant.
func NewTenant(id uuid.UUID, name, plan string, createdAt time.Time) (Tenant, error) {
	name, err := cleanName(name)
	if err != nil {
		return Tenant{}, err
	}
	parsedPlan, err := ParsePlan(plan)
	if err != nil {
		return Tenant{}, err
	}
	return Tenant{ID: id, Name: name, Plan: parsedPlan, CreatedAt: createdAt}, nil
}

// ParsePlan accepts exactly "standard" or "premium".
func ParsePlan(raw string) (Plan, error) {
	for _, plan := range Plans {
		if raw == string(plan) {
			return plan, nil
		}
	}
	return "", &ValidationError{Field: "plan", Message: `must be "standard" or "premium"`}
}

// cleanName checks a tenant's or location's name. It's trimmed, and runs of
// spaces inside it become one space, so "  Kavarna   Lilija " is stored as
// "Kavarna Lilija". Control characters are rejected: nobody types them, and
// Postgres can't store NUL.
func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch {
	case name == "":
		return "", &ValidationError{Field: "name", Message: "must not be empty"}
	case utf8.RuneCountInString(name) > MaxNameLength:
		return "", &ValidationError{Field: "name", Message: "must be at most 100 characters"}
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", &ValidationError{Field: "name", Message: "must not contain control characters"}
	}
	return name, nil
}
