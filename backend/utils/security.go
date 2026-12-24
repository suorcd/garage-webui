package utils

import "net/http"

const uiContentSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// SetSecurityHeaders sets the browser hardening headers shared by the UI
// and API responses.
func SetSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

// SetUIContentSecurityPolicy sets the CSP for the embedded UI. The policy
// allows the inline base-path and theme scripts in index.html.
func SetUIContentSecurityPolicy(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", uiContentSecurityPolicy)
}

// SetNoStore marks a response as containing sensitive data that must not be
// cached.
func SetNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}
