package middleware

import (
	"net/http"

	"khairul169/garage-webui/utils"
)

// SecurityHeadersMiddleware adds browser hardening headers to API responses.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		utils.SetSecurityHeaders(w)
		next.ServeHTTP(w, r)
	})
}
