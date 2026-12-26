package provider

import (
	"fmt"
	"strings"
)

// findOne returns the single item whose key matches, an error when none or
// several do
func findOne[T any](items []T, kind, want string, key func(T) string) (*T, error) {
	var found []T
	for _, it := range items {
		if key(it) == want {
			found = append(found, it)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no %s named %q", kind, want)
	case 1:
		return &found[0], nil
	default:
		return nil, fmt.Errorf("%d %ss are named %q", len(found), kind, want)
	}
}

// serviceAccountUsername mirrors the backend's build_service_account_username,
// a name that is already a username is kept
func serviceAccountUsername(name string) string {
	if strings.HasPrefix(name, "svc-") {
		return name
	}
	return "svc-" + strings.ReplaceAll(strings.ToLower(name), " ", "-")
}
