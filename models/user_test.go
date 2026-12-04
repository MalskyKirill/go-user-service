package models

import "testing"

func TestUserValidate(t *testing.T) {
	for _, tt := range []struct {
		name, userName, email string
		valid                 bool
	}{
		{"valid", "Alice", "alice@example.com", true},
		{"email alias", "Alice", "alice+audit@example.com", true},
		{"whitespace", " Alice ", " alice@example.com ", true},
		{"empty name", "", "alice@example.com", false},
		{"blank name", " \t\n", "alice@example.com", false},
		{"empty email", "Alice", "", false},
		{"blank email", "Alice", " \t", false},
		{"missing domain", "Alice", "alice@", false},
		{"missing at", "Alice", "example.com", false},
		{"display name", "Alice", "Alice <alice@example.com>", false},
		{"angle brackets", "Alice", "<alice@example.com>", false},
		{"multiple emails", "Alice", "alice@example.com,bob@example.com", false},
		{"newline", "Alice", "alice@example.com\nBcc: bob@example.com", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := User{Name: tt.userName, Email: tt.email}
			if err := u.Validate(); (err == nil) != tt.valid {
				t.Fatalf("Validate() = %v; valid = %v", err, tt.valid)
			}
		})
	}
}
