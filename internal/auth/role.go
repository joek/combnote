// Package auth identifies users and API tokens and defines roles.
package auth

import "github.com/joek/combnote/internal/api"

var ranks = map[api.Role]int{api.Viewer: 1, api.Editor: 2, api.Owner: 3}

// Allows reports whether role has at least the permissions of required.
// Unknown roles never allow and are never allowed.
func Allows(role, required api.Role) bool {
	return ranks[required] > 0 && ranks[role] >= ranks[required]
}

// Lower returns the role with fewer permissions.
func Lower(a, b api.Role) api.Role {
	if ranks[a] < ranks[b] {
		return a
	}
	return b
}

// Higher returns the role with more permissions.
func Higher(a, b api.Role) api.Role {
	if ranks[a] > ranks[b] {
		return a
	}
	return b
}
