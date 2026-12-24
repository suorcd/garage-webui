package router

import (
	"encoding/json"
	"errors"
	"khairul169/garage-webui/utils"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	loginMaxFailures      = 5
	loginWindow           = 15 * time.Minute
	loginLockout          = 15 * time.Minute
	loginFailureDelay     = 200 * time.Millisecond
	loginMaxBodyBytes     = 64 << 10
	loginMaxAttemptsPerIP = 30
	loginMaxRecords       = 1024
)

type loginRecord struct {
	failures     int
	windowStart  time.Time
	blockedUntil time.Time
}

// ipAttemptRecord counts every login attempt from one IP in the window.
type ipAttemptRecord struct {
	count       int
	windowStart time.Time
}

type loginLimiter struct {
	mu         sync.Mutex
	records    map[string]*loginRecord
	ipAttempts map[string]*ipAttemptRecord
}

var comparePassword = bcrypt.CompareHashAndPassword

// dummyPasswordHash is a valid cost-10 bcrypt hash. The login handler
// compares against it for an unknown username so the unknown-user path runs
// the same bcrypt step as the known-user path.
var dummyPasswordHash = []byte("$2a$10$q0nflrHzJSt/s/xoVZ8AWeNx1r67vqkrpjRCsl3vNGc.Mc/mri.ri")

var loginLimits = &loginLimiter{
	records:    map[string]*loginRecord{},
	ipAttempts: map[string]*ipAttemptRecord{},
}

// AllowIP counts one login attempt from ip and reports whether the IP
// stays under the coarse attempt cap. It counts every attempt, so one
// account's failures alone cannot trip the coarse cap.
func (l *loginLimiter) AllowIP(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	record, ok := l.ipAttempts[ip]
	if !ok || now.Sub(record.windowStart) >= loginWindow {
		record = &ipAttemptRecord{count: 1, windowStart: now}
		l.ipAttempts[ip] = record
	} else {
		record.count++
	}

	l.pruneIPAttempts(now, ip)
	return record.count <= loginMaxAttemptsPerIP
}

// RetryAfterIP returns the time until the IP window resets.
func (l *loginLimiter) RetryAfterIP(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.ipAttempts[ip]
	if !ok {
		return 0
	}

	remaining := loginWindow - time.Since(record.windowStart)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (l *loginLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.records[ip]
	if !ok {
		return true
	}

	now := time.Now()
	if now.Before(record.blockedUntil) {
		return false
	}
	if now.Sub(record.windowStart) < loginWindow {
		return record.failures < loginMaxFailures
	}

	delete(l.records, ip)
	return true
}

func (l *loginLimiter) Fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	record, ok := l.records[ip]
	if !ok || now.Sub(record.windowStart) >= loginWindow {
		record = &loginRecord{windowStart: now}
		l.records[ip] = record
	}

	record.failures++
	if record.failures >= loginMaxFailures {
		record.blockedUntil = now.Add(loginLockout)
	}

	l.pruneRecords(now, ip)
}

// pruneRecords drops expired account records, then evicts the oldest live
// record while the map stays over the cap. The caller must hold the lock.
// The kept key is never evicted. An evicted record loses its failure
// history, but the coarse per-IP cap still bounds the source.
func (l *loginLimiter) pruneRecords(now time.Time, keep string) {
	if len(l.records) <= loginMaxRecords {
		return
	}
	for key, item := range l.records {
		if now.Sub(item.windowStart) >= loginWindow && !now.Before(item.blockedUntil) {
			delete(l.records, key)
		}
	}
	for len(l.records) > loginMaxRecords {
		oldest := ""
		var oldestStart time.Time
		first := true
		for key, item := range l.records {
			if key == keep {
				continue
			}
			if first || item.windowStart.Before(oldestStart) {
				oldest, oldestStart, first = key, item.windowStart, false
			}
		}
		if oldest == "" {
			return
		}
		delete(l.records, oldest)
	}
}

// pruneIPAttempts drops expired IP records, then evicts the oldest live
// record while the map stays over the cap. The caller must hold the lock.
// The kept IP is never evicted.
func (l *loginLimiter) pruneIPAttempts(now time.Time, keep string) {
	if len(l.ipAttempts) <= loginMaxRecords {
		return
	}
	for key, item := range l.ipAttempts {
		if now.Sub(item.windowStart) >= loginWindow {
			delete(l.ipAttempts, key)
		}
	}
	for len(l.ipAttempts) > loginMaxRecords {
		oldest := ""
		var oldestStart time.Time
		first := true
		for key, item := range l.ipAttempts {
			if key == keep {
				continue
			}
			if first || item.windowStart.Before(oldestStart) {
				oldest, oldestStart, first = key, item.windowStart, false
			}
		}
		if oldest == "" {
			return
		}
		delete(l.ipAttempts, oldest)
	}
}

func (l *loginLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.records, ip)
}

// ResetAll clears every limiter record. Tests call it in cleanup so one
// test cannot lock out the next.
func (l *loginLimiter) ResetAll() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.records = map[string]*loginRecord{}
	l.ipAttempts = map[string]*ipAttemptRecord{}
}

func (l *loginLimiter) RetryAfter(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.records[ip]
	if !ok {
		return 0
	}

	remaining := time.Until(record.blockedUntil)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (c *Auth) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if !c.trustedProxies.contains(host) {
		return host
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			if net.ParseIP(candidate) == nil || c.trustedProxies.contains(candidate) {
				continue
			}
			return candidate
		}
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(realIP) != nil {
		return realIP
	}
	return host
}

// trustedProxies holds the parsed TRUSTED_PROXIES list. The list is parsed
// once when the router is built, so a request never re-reads the variable.
// TRUSTED_PROXIES holds IPs and CIDRs, comma separated. Empty means no
// proxy is trusted, so forwarded headers are ignored.
type trustedProxies struct {
	cidrs  []*net.IPNet
	ips    []net.IP
	others []string
}

func parseTrustedProxies(value string) *trustedProxies {
	parsed := &trustedProxies{}
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			parsed.cidrs = append(parsed.cidrs, network)
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			parsed.ips = append(parsed.ips, ip)
			continue
		}
		// Unparseable entries (hostnames, zone-scoped addresses) compare
		// case-insensitively: DNS names are case-insensitive, and a zone
		// suffix keeps an address from parsing.
		parsed.others = append(parsed.others, entry)
	}
	return parsed
}

// contains reports whether ip is a configured trusted proxy.
func (t *trustedProxies) contains(ip string) bool {
	if t == nil {
		return false
	}
	parsed := net.ParseIP(ip)
	for _, network := range t.cidrs {
		if parsed != nil && network.Contains(parsed) {
			return true
		}
	}
	for _, entry := range t.ips {
		if parsed != nil && entry.Equal(parsed) {
			return true
		}
	}
	for _, entry := range t.others {
		if strings.EqualFold(entry, ip) {
			return true
		}
	}
	return false
}

// loginLimitKey keys the limiter on the client IP and the username. Failures
// for one username cannot lock out another user behind the same ingress IP.
// The NUL separator cannot appear in an IP, so the split is unambiguous.
func loginLimitKey(ip, username string) string {
	return ip + "\x00" + username
}

type Auth struct {
	trustedProxies *trustedProxies
}

type loginCredential struct {
	username string
	hash     string
	role     string
}

// configuredLogins returns the admin login and the optional read-only
// login. The admin entry comes first, so a duplicate username resolves
// to the admin role.
func configuredLogins() []loginCredential {
	entries := []struct {
		env  string
		role string
	}{
		{"AUTH_USER_PASS", "admin"},
		{"AUTH_READONLY_USER_PASS", "readonly"},
	}

	result := make([]loginCredential, 0, len(entries))
	for _, entry := range entries {
		value := utils.GetEnv(entry.env, "")
		if value == "" {
			continue
		}

		parts := strings.SplitN(value, ":", 2)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}

		result = append(result, loginCredential{
			username: parts[0],
			hash:     parts[1],
			role:     entry.role,
		})
	}

	return result
}

func (c *Auth) Login(w http.ResponseWriter, r *http.Request) {
	utils.SetNoStore(w)
	ip := c.clientIP(r)

	// The coarse counter bounds every attempt from one IP, including
	// malformed bodies, which never reach the per-account limiter.
	if !loginLimits.AllowIP(ip) {
		seconds := int(loginLimits.RetryAfterIP(ip).Seconds())
		if seconds < 1 {
			seconds = 1
		}

		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		utils.ResponseErrorStatus(w, errors.New("too many login attempts; try again later"), http.StatusTooManyRequests)
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, loginMaxBodyBytes)).Decode(&body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			utils.ResponseErrorStatus(w, errors.New("request body too large"), http.StatusRequestEntityTooLarge)
		} else {
			utils.ResponseErrorStatus(w, errors.New("invalid request body"), http.StatusBadRequest)
		}
		return
	}

	key := loginLimitKey(ip, strings.TrimSpace(body.Username))
	if !loginLimits.Allow(key) {
		seconds := int(loginLimits.RetryAfter(key).Seconds())
		if seconds < 1 {
			seconds = 1
		}

		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		utils.ResponseErrorStatus(w, errors.New("too many login attempts; try again later"), http.StatusTooManyRequests)
		return
	}

	credentials := configuredLogins()
	if len(credentials) == 0 {
		utils.ResponseErrorStatus(w, errors.New("AUTH_USER_PASS not set"), http.StatusInternalServerError)
		return
	}

	username := strings.TrimSpace(body.Username)
	var matched *loginCredential
	for i := range credentials {
		if credentials[i].username == username {
			matched = &credentials[i]
			break
		}
	}

	hash := dummyPasswordHash
	if matched != nil {
		hash = []byte(matched.hash)
	}
	valid := comparePassword(hash, []byte(body.Password)) == nil
	if matched == nil || !valid {
		loginLimits.Fail(key)
		time.Sleep(loginFailureDelay)
		utils.ResponseErrorStatus(w, errors.New("invalid username or password"), http.StatusUnauthorized)
		return
	}

	loginLimits.Reset(key)
	if err := utils.Session.RenewToken(r); err != nil {
		utils.ResponseErrorStatus(w, errors.New("cannot rotate the session token"), http.StatusInternalServerError)
		return
	}
	utils.Session.Set(r, "authenticated", true)
	utils.Session.Set(r, "username", matched.username)
	utils.Session.Set(r, "role", matched.role)
	utils.ResponseSuccess(w, map[string]interface{}{
		"authenticated": true,
		"role":          matched.role,
	})
}

func (c *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	utils.SetNoStore(w)
	if err := utils.Session.Destroy(r); err != nil {
		utils.ResponseError(w, err)
		return
	}
	utils.ResponseSuccess(w, true)
}

type authStatus struct {
	Enabled       bool   `json:"enabled"`
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
	Role          string `json:"role,omitempty"`
}

func (c *Auth) GetStatus(w http.ResponseWriter, r *http.Request) {
	utils.SetNoStore(w)
	authDisabled := utils.GetEnv("AUTH_DISABLED", "") == "true"
	enabled := utils.GetEnv("AUTH_USER_PASS", "") != "" && !authDisabled
	status := authStatus{
		Enabled:       enabled,
		Authenticated: !enabled,
	}
	if !enabled {
		status.Role = "admin"
	}

	if authSession, ok := utils.Session.Get(r, "authenticated").(bool); ok && authSession && !authDisabled {
		status.Authenticated = true
		if role, ok := utils.Session.Get(r, "role").(string); ok {
			status.Role = role
		}
		if username, ok := utils.Session.Get(r, "username").(string); ok {
			status.Username = username
		}
	}

	utils.ResponseSuccess(w, status)
}
