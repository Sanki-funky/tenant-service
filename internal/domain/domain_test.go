package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewTenantCleansUpTheName(t *testing.T) {
	company, err := NewTenant(uuid.New(), "  Kavarna \t  Lilija\n", "standard", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if company.Name != "Kavarna Lilija" || company.Plan != Standard {
		t.Errorf("got %q %q, want \"Kavarna Lilija\" \"standard\"", company.Name, company.Plan)
	}
}

func TestNewTenantRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name, tenantName, plan, wantField string
	}{
		{"empty name", "", "standard", "name"},
		{"only spaces", "   ", "standard", "name"},
		{"name too long", strings.Repeat("a", MaxNameLength+1), "standard", "name"},
		{"control character", "Lil\x00ija", "standard", "name"},
		{"unknown plan", "Lilija", "free", "plan"},
		{"empty plan", "Lilija", "", "plan"},
		{"plan in capitals", "Lilija", "PREMIUM", "plan"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewTenant(uuid.New(), test.tenantName, test.plan, time.Now())
			expectInvalid(t, err, test.wantField)
		})
	}
}

func TestNewLocationBelongsToTheTenant(t *testing.T) {
	id, tenantID := uuid.New(), uuid.New()
	location, err := NewLocation(id, tenantID, " Center ", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if location.ID != id || location.TenantID != tenantID || location.Name != "Center" {
		t.Errorf("got %+v", location)
	}
}

func TestNewLocationRejectsAnInvalidName(t *testing.T) {
	for _, name := range []string{"", "  ", strings.Repeat("a", MaxNameLength+1), "Cen\x00ter"} {
		_, err := NewLocation(uuid.New(), uuid.New(), name, time.Now())
		expectInvalid(t, err, "name")
	}
}

func TestNameLengthCountsCharactersNotBytes(t *testing.T) {
	// "č" is 2 bytes in UTF-8, so this name is 100 characters but 200 bytes.
	name := strings.Repeat("č", MaxNameLength)
	if _, err := NewLocation(uuid.New(), uuid.New(), name, time.Now()); err != nil {
		t.Errorf("a %d-character name was rejected: %v", MaxNameLength, err)
	}
}

func TestParsePlanAcceptsEveryPlan(t *testing.T) {
	for _, plan := range Plans {
		if got, err := ParsePlan(string(plan)); err != nil || got != plan {
			t.Errorf("ParsePlan(%q) = %q, %v", plan, got, err)
		}
	}
}

func expectInvalid(t *testing.T, err error, field string) {
	t.Helper()
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want a ValidationError", err)
	}
	if invalid.Field != field {
		t.Errorf("field = %q, want %q", invalid.Field, field)
	}
}
