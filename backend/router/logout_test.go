package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestReadOnlyViewerCanLogout(t *testing.T) {
	t.Cleanup(func() { loginLimits.ResetAll() })

	adminHash, err := bcrypt.GenerateFromPassword([]byte("admin-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("cannot hash the admin password: %v", err)
	}
	viewerHash, err := bcrypt.GenerateFromPassword([]byte("viewer-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("cannot hash the viewer password: %v", err)
	}

	t.Setenv("AUTH_USER_PASS", "admin:"+string(adminHash))
	t.Setenv("AUTH_READONLY_USER_PASS", "viewer:"+string(viewerHash))
	t.Setenv("AUTH_DISABLED", "")

	handler := newTestAPIHandler()

	loginReq := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"viewer","password":"viewer-password"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	loginReq.RemoteAddr = "192.0.2.80:1234"
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected login status 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}

	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected a session cookie from the viewer login, got none")
	}

	mutationReq := httptest.NewRequest(http.MethodPost, "/v2/DeleteKey", strings.NewReader(`{"id":"key-1"}`))
	mutationReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	mutationReq.RemoteAddr = "192.0.2.80:1234"
	for _, cookie := range cookies {
		mutationReq.AddCookie(cookie)
	}
	mutationRec := httptest.NewRecorder()
	handler.ServeHTTP(mutationRec, mutationReq)

	if mutationRec.Code != http.StatusForbidden {
		t.Fatalf("expected a read-only mutation to return 403, got %d: %s", mutationRec.Code, mutationRec.Body.String())
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	logoutReq.RemoteAddr = "192.0.2.80:1234"
	for _, cookie := range cookies {
		logoutReq.AddCookie(cookie)
	}
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)

	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected logout status 200, got %d: %s", logoutRec.Code, logoutRec.Body.String())
	}

	var response bool
	if err := json.Unmarshal(logoutRec.Body.Bytes(), &response); err != nil {
		t.Fatalf("cannot decode logout response: %v", err)
	}
	if !response {
		t.Fatalf("expected logout to return true, got false")
	}

	afterReq := httptest.NewRequest(http.MethodGet, "/config", nil)
	afterReq.RemoteAddr = "192.0.2.80:1234"
	for _, cookie := range cookies {
		afterReq.AddCookie(cookie)
	}
	afterRec := httptest.NewRecorder()
	handler.ServeHTTP(afterRec, afterReq)

	if afterRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected the logged-out session token to return 401, got %d: %s", afterRec.Code, afterRec.Body.String())
	}
}
