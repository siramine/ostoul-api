package validate

import (
	"fmt"
	"strings"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// RequireNonEmpty fails when a required string is blank.
func RequireNonEmpty(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return apperr.Validation("validation failed", apperr.FieldIssue{
			Field: field,
			Issue: "required",
		})
	}
	return nil
}

// RequirePositive fails when n <= 0.
func RequirePositive(field string, n int) error {
	if n <= 0 {
		return apperr.Validation("validation failed", apperr.FieldIssue{
			Field: field,
			Issue: fmt.Sprintf("must be > 0, got %d", n),
		})
	}
	return nil
}
