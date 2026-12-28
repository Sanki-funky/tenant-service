// Package domain holds tenant-service's entities and business rules. It knows
// nothing about HTTP, SQL or NATS.
package domain

import "errors"

var (
	// ErrTenantNotFound means no company has that id.
	ErrTenantNotFound = errors.New("this tenant doesn't exist")
	// ErrLocationNameTaken means the tenant already has a location with that
	// name, ignoring case.
	ErrLocationNameTaken = errors.New("a location with this name already exists")
)

// ValidationError is input that breaks a business rule. Field names the
// input it's about.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}
