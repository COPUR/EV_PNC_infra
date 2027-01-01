// Package gateway implements the EV PnC API Gateway OIDC realm/policy validators,
// RS256 JWT verification, per-client token-bucket rate limiting, and charger map BFF route.
//
// Trace: PLT-37 / UC-PLT-38 / PLT-FS-06 / PLT-F46
// WorkflowIdPattern: /plt/api-gateway-oidc/evpnc-platform-infra/mvp-1/keycloak-jwt-rate-limits/v01/enforce-gateway-policy
package gateway

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// WorkflowIDPattern is the canonical PLT-37 / UC-PLT-38 workflow trace identifier.
const WorkflowIDPattern = "/plt/api-gateway-oidc/evpnc-platform-infra/mvp-1/keycloak-jwt-rate-limits/v01/enforce-gateway-policy"

// KeycloakRole defines a Keycloak realm role entry.
type KeycloakRole struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// KeycloakClient defines a Keycloak OIDC client entry.
type KeycloakClient struct {
	ClientID                  string            `json:"clientId"`
	Name                      string            `json:"name"`
	Enabled                   bool              `json:"enabled"`
	Protocol                  string            `json:"protocol"`
	PublicClient              bool              `json:"publicClient"`
	StandardFlowEnabled       bool              `json:"standardFlowEnabled"`
	DirectAccessGrantsEnabled bool              `json:"directAccessGrantsEnabled"`
	Secret                    string            `json:"secret,omitempty"`
	Attributes                map[string]string `json:"attributes"`
}

// KeycloakRealm represents the declarative Keycloak OIDC realm export for drivers.
type KeycloakRealm struct {
	Realm                     string `json:"realm"`
	Enabled                   bool   `json:"enabled"`
	SSLRequired               string `json:"sslRequired"`
	RevokeRefreshToken        bool   `json:"revokeRefreshToken"`
	DefaultSignatureAlgorithm string `json:"defaultSignatureAlgorithm"`
	AccessTokenLifespan       int    `json:"accessTokenLifespan"`
	Roles                     struct {
		Realm []KeycloakRole `json:"realm"`
	} `json:"roles"`
	Clients []KeycloakClient `json:"clients"`
}

// RateLimitRule defines token-bucket quotas for an OIDC client.
type RateLimitRule struct {
	RequestsPerMinute int `json:"requests_per_minute"`
	Burst             int `json:"burst"`
}

// BFFRoute defines a gateway-managed BFF route entry.
type BFFRoute struct {
	Path            string   `json:"path"`
	UpstreamService string   `json:"upstream_service"`
	RequireJWT      bool     `json:"require_jwt"`
	RequiredRoles   []string `json:"required_roles"`
	MaxRadiusKM     float64  `json:"max_radius_km"`
}

// GatewayPolicy represents the declarative API Gateway OIDC, rate-limit, and BFF policy.
type GatewayPolicy struct {
	WorkflowID        string                   `json:"workflow_id"`
	Realm             string                   `json:"realm"`
	Issuer            string                   `json:"issuer"`
	Audience          string                   `json:"audience"`
	AllowedAlgorithms []string                 `json:"allowed_algorithms"`
	DefaultRateLimit  RateLimitRule            `json:"default_rate_limit"`
	RateLimits        map[string]RateLimitRule `json:"rate_limits"`
	BFFRoutes         []BFFRoute               `json:"bff_routes"`
}

// VerifiedClaims holds validated driver JWT claims.
type VerifiedClaims struct {
	Subject  string
	ClientID string
	Roles    map[string]bool
}

// LoadKeycloakRealm reads and validates a Keycloak realm JSON export fail-closed.
func LoadKeycloakRealm(path string) (KeycloakRealm, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return KeycloakRealm{}, fmt.Errorf("read keycloak realm %s: %w", path, err)
	}
	var realm KeycloakRealm
	if err := json.Unmarshal(raw, &realm); err != nil {
		return KeycloakRealm{}, fmt.Errorf("decode keycloak realm %s: %w", path, err)
	}
	if err := ValidateKeycloakRealm(realm); err != nil {
		return KeycloakRealm{}, err
	}
	return realm, nil
}

// ValidateKeycloakRealm enforces security invariants on the drivers OIDC realm.
func ValidateKeycloakRealm(r KeycloakRealm) error {
	if strings.TrimSpace(r.Realm) == "" || !r.Enabled {
		return fmt.Errorf("keycloak realm must be named and enabled")
	}
	if strings.EqualFold(strings.TrimSpace(r.SSLRequired), "none") || strings.TrimSpace(r.SSLRequired) == "" {
		return fmt.Errorf("keycloak realm sslRequired must not be none")
	}
	if !r.RevokeRefreshToken {
		return fmt.Errorf("keycloak realm must enable refresh token rotation (revokeRefreshToken=true)")
	}
	if r.DefaultSignatureAlgorithm != "RS256" {
		return fmt.Errorf("keycloak realm defaultSignatureAlgorithm must be RS256, got %q", r.DefaultSignatureAlgorithm)
	}
	if r.AccessTokenLifespan <= 0 || r.AccessTokenLifespan > 900 {
		return fmt.Errorf("keycloak realm accessTokenLifespan must be in 1..900s, got %d", r.AccessTokenLifespan)
	}
	hasDriverRole := false
	for _, role := range r.Roles.Realm {
		if role.Name == "ev-driver" {
			hasDriverRole = true
		}
	}
	if !hasDriverRole {
		return fmt.Errorf("keycloak realm missing required role 'ev-driver'")
	}
	if len(r.Clients) == 0 {
		return fmt.Errorf("keycloak realm must define at least one OIDC client")
	}
	for _, c := range r.Clients {
		if strings.TrimSpace(c.Secret) != "" {
			return fmt.Errorf("keycloak client %q must not embed a plaintext secret in git", c.ClientID)
		}
		if c.Attributes["pkce.code.challenge.method"] != "S256" {
			return fmt.Errorf("keycloak client %q must enforce PKCE S256", c.ClientID)
		}
		if c.DirectAccessGrantsEnabled {
			return fmt.Errorf("keycloak client %q must disable directAccessGrantsEnabled", c.ClientID)
		}
	}
	return nil
}

// LoadGatewayPolicy reads and validates the API Gateway policy JSON fail-closed.
func LoadGatewayPolicy(path string) (GatewayPolicy, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return GatewayPolicy{}, fmt.Errorf("read gateway policy %s: %w", path, err)
	}
	var pol GatewayPolicy
	if err := json.Unmarshal(raw, &pol); err != nil {
		return GatewayPolicy{}, fmt.Errorf("decode gateway policy %s: %w", path, err)
	}
	if err := ValidateGatewayPolicy(pol); err != nil {
		return GatewayPolicy{}, err
	}
	return pol, nil
}

// ValidateGatewayPolicy checks JWT algorithm safety, rate limits, and charger map BFF route invariants.
func ValidateGatewayPolicy(p GatewayPolicy) error {
	if strings.TrimSpace(p.Issuer) == "" || strings.TrimSpace(p.Audience) == "" {
		return fmt.Errorf("gateway policy requires non-empty issuer and audience")
	}
	if len(p.AllowedAlgorithms) == 0 {
		return fmt.Errorf("gateway policy requires at least one allowed JWT algorithm")
	}
	for _, alg := range p.AllowedAlgorithms {
		if alg != "RS256" {
			return fmt.Errorf("gateway policy only permits RS256, got %q", alg)
		}
	}
	if p.DefaultRateLimit.RequestsPerMinute < 1 || p.DefaultRateLimit.Burst < 1 {
		return fmt.Errorf("gateway default_rate_limit must have positive requests_per_minute and burst")
	}
	for cid, rl := range p.RateLimits {
		if rl.RequestsPerMinute < 1 || rl.Burst < 1 {
			return fmt.Errorf("rate limit for client %q must have positive requests_per_minute and burst", cid)
		}
	}
	hasMapRoute := false
	for _, rt := range p.BFFRoutes {
		if rt.Path == "/bff/v1/chargers/map" && rt.RequireJWT {
			hasMapRoute = true
		}
	}
	if !hasMapRoute {
		return fmt.Errorf("gateway policy missing JWT-protected '/bff/v1/chargers/map' BFF route")
	}
	return nil
}

// VerifyJWT cryptographically validates an RS256 JWT against keys and policy claims.
func VerifyJWT(token string, policy GatewayPolicy, keys map[string]*rsa.PublicKey, now time.Time) (VerifiedClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return VerifiedClaims{}, fmt.Errorf("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return VerifiedClaims{}, fmt.Errorf("invalid JWT header encoding")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return VerifiedClaims{}, fmt.Errorf("invalid JWT header JSON")
	}
	if hdr.Alg != "RS256" {
		return VerifiedClaims{}, fmt.Errorf("disallowed JWT alg %q", hdr.Alg)
	}
	pub := keys[hdr.Kid]
	if pub == nil {
		return VerifiedClaims{}, fmt.Errorf("unknown JWT kid %q", hdr.Kid)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return VerifiedClaims{}, fmt.Errorf("invalid JWT signature encoding")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sigBytes); err != nil {
		return VerifiedClaims{}, fmt.Errorf("JWT signature verification failed")
	}

	payBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return VerifiedClaims{}, fmt.Errorf("invalid JWT payload encoding")
	}
	var claims struct {
		Iss         string `json:"iss"`
		Aud         any    `json:"aud"`
		Sub         string `json:"sub"`
		Azp         string `json:"azp"`
		ClientID    string `json:"client_id"`
		Exp         int64  `json:"exp"`
		Nbf         int64  `json:"nbf"`
		RealmAccess struct {
			Roles []string `json:"roles"`
		} `json:"realm_access"`
	}
	if err := json.Unmarshal(payBytes, &claims); err != nil {
		return VerifiedClaims{}, fmt.Errorf("invalid JWT payload JSON")
	}
	if claims.Iss != policy.Issuer {
		return VerifiedClaims{}, fmt.Errorf("JWT issuer mismatch")
	}
	if !audienceMatches(claims.Aud, policy.Audience) {
		return VerifiedClaims{}, fmt.Errorf("JWT audience mismatch")
	}
	if claims.Exp <= now.Unix() {
		return VerifiedClaims{}, fmt.Errorf("JWT expired")
	}
	if claims.Nbf > 0 && claims.Nbf > now.Unix() {
		return VerifiedClaims{}, fmt.Errorf("JWT not yet valid")
	}
	clientID := strings.TrimSpace(claims.Azp)
	if clientID == "" {
		clientID = strings.TrimSpace(claims.ClientID)
	}
	if strings.TrimSpace(claims.Sub) == "" || clientID == "" {
		return VerifiedClaims{}, fmt.Errorf("JWT missing sub or azp/client_id")
	}
	roles := make(map[string]bool, len(claims.RealmAccess.Roles))
	for _, r := range claims.RealmAccess.Roles {
		roles[r] = true
	}
	return VerifiedClaims{Subject: claims.Sub, ClientID: clientID, Roles: roles}, nil
}

func audienceMatches(raw any, want string) bool {
	switch v := raw.(type) {
	case string:
		return v == want
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

// ClientRateLimiter enforces independent per-client token-bucket limits.
type ClientRateLimiter struct {
	mu      sync.Mutex
	policy  GatewayPolicy
	clock   func() time.Time
	buckets map[string]*tokenBucket
}

// NewClientRateLimiter constructs a per-client rate limiter.
func NewClientRateLimiter(policy GatewayPolicy, clock func() time.Time) *ClientRateLimiter {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &ClientRateLimiter{
		policy:  policy,
		clock:   clock,
		buckets: map[string]*tokenBucket{},
	}
}

// Allow checks and consumes 1 token for clientID, returning (allowed, limit, remaining, retryAfterSec).
func (rl *ClientRateLimiter) Allow(clientID string) (bool, int, int, int) {
	rule, ok := rl.policy.RateLimits[clientID]
	if !ok {
		rule = rl.policy.DefaultRateLimit
	}
	now := rl.clock()
	ratePerSec := float64(rule.RequestsPerMinute) / 60.0

	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, exists := rl.buckets[clientID]
	if !exists {
		b = &tokenBucket{tokens: float64(rule.Burst), last: now}
		rl.buckets[clientID] = b
	} else {
		elapsed := now.Sub(b.last).Seconds()
		if elapsed > 0 {
			b.tokens = math.Min(float64(rule.Burst), b.tokens+elapsed*ratePerSec)
			b.last = now
		}
	}
	if b.tokens < 1.0 {
		waitSec := int(math.Ceil((1.0 - b.tokens) / ratePerSec))
		if waitSec < 1 {
			waitSec = 1
		}
		return false, rule.RequestsPerMinute, 0, waitSec
	}
	b.tokens -= 1.0
	return true, rule.RequestsPerMinute, int(math.Floor(b.tokens)), 0
}

// NewGatewayHandler wires JWT validation, per-client rate limiting, and the charger map BFF route.
func NewGatewayHandler(
	policy GatewayPolicy,
	keys map[string]*rsa.PublicKey,
	chargerMapUpstream http.Handler,
	clock func() time.Time,
) (http.Handler, error) {
	if err := ValidateGatewayPolicy(policy); err != nil {
		return nil, err
	}
	if chargerMapUpstream == nil {
		return nil, fmt.Errorf("chargerMapUpstream must not be nil")
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	limiter := NewClientRateLimiter(policy, clock)

	var mapRoute BFFRoute
	for _, rt := range policy.BFFRoutes {
		if rt.Path == "/bff/v1/chargers/map" {
			mapRoute = rt
			break
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "workflow_id": policy.WorkflowID})
	})

	mux.HandleFunc("GET /bff/v1/chargers/map", func(w http.ResponseWriter, r *http.Request) {
		authHdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHdr, "Bearer ") {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing_bearer_token"})
			return
		}
		claims, err := VerifyJWT(strings.TrimSpace(authHdr[7:]), policy, keys, clock())
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_token"})
			return
		}
		if len(mapRoute.RequiredRoles) > 0 && !hasAnyRole(claims.Roles, mapRoute.RequiredRoles) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "insufficient_driver_role"})
			return
		}
		if err := validateMapQuery(r, mapRoute.MaxRadiusKM); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		allowed, limit, remaining, retryAfter := limiter.Allow(claims.ClientID)
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "rate_limit_exceeded"})
			return
		}

		fwd := r.Clone(r.Context())
		fwd.Header = r.Header.Clone()
		fwd.Header.Del("Authorization")
		fwd.Header.Set("X-Driver-Sub", claims.Subject)
		fwd.Header.Set("X-Client-ID", claims.ClientID)
		chargerMapUpstream.ServeHTTP(w, fwd)
	})

	return mux, nil
}

func hasAnyRole(actual map[string]bool, required []string) bool {
	for _, r := range required {
		if actual[r] {
			return true
		}
	}
	return false
}

func validateMapQuery(r *http.Request, maxRadiusKM float64) error {
	if maxRadiusKM <= 0 {
		maxRadiusKM = 200
	}
	lat, err := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	if err != nil || lat < -90 || lat > 90 {
		return fmt.Errorf("invalid lat parameter")
	}
	lon, err := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	if err != nil || lon < -180 || lon > 180 {
		return fmt.Errorf("invalid lon parameter")
	}
	radius, err := strconv.ParseFloat(r.URL.Query().Get("radius_km"), 64)
	if err != nil || radius <= 0 || radius > maxRadiusKM {
		return fmt.Errorf("radius_km must be within (0, %.0f]", maxRadiusKM)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
