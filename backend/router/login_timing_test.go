package router

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestLoginUnknownUsernameRunsPasswordComparison(t *testing.T) {
	t.Cleanup(func() { loginLimits.ResetAll() })

	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("cannot hash the test password: %v", err)
	}

	t.Setenv("AUTH_USER_PASS", "admin:"+string(hash))
	t.Setenv("AUTH_DISABLED", "")

	handler := newTestAPIHandler()

	previous := comparePassword
	calls := 0
	var compared []byte
	comparePassword = func(hash, password []byte) error {
		calls++
		compared = append([]byte(nil), hash...)
		return previous(hash, password)
	}
	t.Cleanup(func() { comparePassword = previous })

	if code := loginAttempt(t, handler, "192.0.2.90:1234", "", "", "ghost", "wrong-password"); code != 401 {
		t.Fatalf("expected unknown username to return 401, got %d", code)
	}
	if calls != 1 {
		t.Fatalf("expected the unknown-username path to run one bcrypt comparison, got %d", calls)
	}
	if _, err := bcrypt.Cost(compared); err != nil {
		t.Fatalf("expected the unknown-username comparison to use a valid bcrypt hash, got %q: %v", compared, err)
	}

	calls = 0
	compared = nil
	if code := loginAttempt(t, handler, "192.0.2.91:1234", "", "", "admin", "wrong-password"); code != 401 {
		t.Fatalf("expected a wrong password to return 401, got %d", code)
	}
	if calls != 1 {
		t.Fatalf("expected the known-user path to run one bcrypt comparison, got %d", calls)
	}
	if _, err := bcrypt.Cost(compared); err != nil {
		t.Fatalf("expected the known-user comparison to use a valid bcrypt hash, got %q: %v", compared, err)
	}
}
