package ir

import (
	"fmt"
	"regexp"
)

// APIError identifies the source property that prevents registration of a CRD
type APIError struct {
	Property string
	reason   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api.%s %s", e.Property, e.reason)
}

// Match the Kubernetes CRD naming rules without linking the API server into the CLI
var (
	groupPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)+$`)
	labelPattern = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?$`)
	kindPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
)

func (a API) validateNames() error {
	if !groupPattern.MatchString(a.Group) {
		return &APIError{"group", "must be a lowercase DNS subdomain with at least one dot"}
	}
	if len(a.Version) > 63 || !labelPattern.MatchString(a.Version) {
		return &APIError{"version", "must be a DNS label starting with a lowercase letter (up to 63 characters)"}
	}
	if !kindPattern.MatchString(a.Kind) || len(a.Kind+"List") > 63 {
		return &APIError{"kind", "must start with a letter and contain only letters and digits (up to 59 characters to leave room for the List suffix)"}
	}
	if len(a.Plural) > 63 || !labelPattern.MatchString(a.Plural) {
		return fmt.Errorf("invalid CRD plural %q", a.Plural)
	}
	if len(a.Plural+"."+a.Group) > 253 {
		return &APIError{"group", "makes the CRD name longer than 253 characters"}
	}
	return nil
}
