package authheader

import "testing"

func TestAdminAcceptsBothRoleForms(t *testing.T) {
	for role, want := range map[string]bool{"ADMIN": true, "ROLE_ADMIN": true, "admin": true, "USER": false, "ROLE_USER": false, "": false} {
		if got := (User{ID: "U", Role: role}).Admin(); got != want {
			t.Errorf("Admin(%q) = %v, want %v", role, got, want)
		}
	}
}
