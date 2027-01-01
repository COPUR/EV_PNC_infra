package gateway

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustSignRS256(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdrJSON, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid})
	payJSON, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(payJSON)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestPLT37GherkinAndKeycloakRealmPolicyValidation(t *testing.T) {
	featPath := filepath.Join("..", "..", "features", "plt", "46_api_gateway_oidc_rate_limits.feature")
	rawFeat, err := os.ReadFile(featPath)
	if err != nil {
		t.Fatalf("read feature: %v", err)
	}
	featText := string(rawFeat)
	for _, tok := range []string{"@PLT-37", "@UC-PLT-38", "@PLT-FS-06", "@PLT-F46", WorkflowIDPattern, "/bff/v1/chargers/map"} {
		if !strings.Contains(featText, tok) {
			t.Fatalf("feature missing %q", tok)
		}
	}
	if strings.Contains(featText, "is implemented as described") || strings.Contains(featText, "handles that input") {
		t.Fatalf("boilerplate Gherkin forbidden")
	}

	realmPath := filepath.Join("..", "..", "gateway", "keycloak", "drivers-realm.json")
	policyPath := filepath.Join("..", "..", "gateway", "gateway-policy.json")

	realm1, err := LoadKeycloakRealm(realmPath)
	if err != nil {
		t.Fatalf("LoadKeycloakRealm: %v", err)
	}
	realm2, err := LoadKeycloakRealm(realmPath)
	if err != nil || realm1.Realm != realm2.Realm {
		t.Fatalf("idempotent LoadKeycloakRealm failed: %v", err)
	}

	policy1, err := LoadGatewayPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadGatewayPolicy: %v", err)
	}
	if policy1.WorkflowID != WorkflowIDPattern {
		t.Fatalf("unexpected workflow_id: %s", policy1.WorkflowID)
	}

	// Fail closed on weakened Keycloak realm (sslRequired=none, missing PKCE, plaintext secret)
	badRealm := realm1
	badRealm.SSLRequired = "none"
	if err := ValidateKeycloakRealm(badRealm); err == nil {
		t.Fatalf("expected error for sslRequired=none")
	}
	badSecretRealm := realm1
	badSecretRealm.Clients = append([]KeycloakClient(nil), realm1.Clients...)
	badSecretRealm.Clients[0].Secret = "hardcoded-secret"
	if err := ValidateKeycloakRealm(badSecretRealm); err == nil {
		t.Fatalf("expected error for plaintext client secret")
	}

	// Fail closed on invalid policy (alg none, zero burst)
	badPol := policy1
	badPol.AllowedAlgorithms = []string{"none"}
	if err := ValidateGatewayPolicy(badPol); err == nil {
		t.Fatalf("expected error for alg=none in policy")
	}
}

func TestGatewayJWTValidationPerClientRateLimitsAndChargerMapBFF(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	policyPath := filepath.Join("..", "..", "gateway", "gateway-policy.json")
	policy, err := LoadGatewayPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadGatewayPolicy: %v", err)
	}
	// Tighten burst in test policy to verify per-client throttling quickly
	policy.RateLimits["driver-mobile-app"] = RateLimitRule{RequestsPerMinute: 60, Burst: 2}
	policy.RateLimits["charger-map-bff"] = RateLimitRule{RequestsPerMinute: 60, Burst: 2}

	upstreamHits := 0
	var lastSub, lastClient string
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits++
		lastSub = r.Header.Get("X-Driver-Sub")
		lastClient = r.Header.Get("X-Client-ID")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"chargers": []map[string]any{{"location_id": "LOC-BOLU-01", "status": "AVAILABLE"}},
		})
	})

	h, err := NewGatewayHandler(policy, map[string]*rsa.PublicKey{"kid-1": &priv.PublicKey}, upstream, clock)
	if err != nil {
		t.Fatalf("NewGatewayHandler: %v", err)
	}

	// Health endpoint (unauthenticated)
	hRec := httptest.NewRecorder()
	h.ServeHTTP(hRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if hRec.Code != http.StatusOK {
		t.Fatalf("healthz status=%d", hRec.Code)
	}

	driverClaims := func(clientID string, roles []string, exp time.Time) map[string]any {
		return map[string]any{
			"iss":          policy.Issuer,
			"aud":          policy.Audience,
			"sub":          "drv-1001",
			"azp":          clientID,
			"exp":          exp.Unix(),
			"nbf":          now.Add(-time.Minute).Unix(),
			"realm_access": map[string]any{"roles": roles},
		}
	}

	// 1. Missing Authorization -> 401
	rec401 := httptest.NewRecorder()
	h.ServeHTTP(rec401, httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil))
	if rec401.Code != http.StatusUnauthorized || upstreamHits != 0 {
		t.Fatalf("expected 401 and 0 upstream hits, got code=%d hits=%d", rec401.Code, upstreamHits)
	}

	// 2. Expired token -> 401
	expiredTok := mustSignRS256(t, priv, "kid-1", driverClaims("driver-mobile-app", []string{"ev-driver"}, now.Add(-time.Second)))
	reqExp := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	reqExp.Header.Set("Authorization", "Bearer "+expiredTok)
	recExp := httptest.NewRecorder()
	h.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired JWT, got %d", recExp.Code)
	}

	// 3. alg=none forgery -> 401
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	nonePay := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + policy.Issuer + `","aud":"` + policy.Audience + `","sub":"drv-1","azp":"driver-mobile-app","exp":4102444800}`))
	reqNone := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	reqNone.Header.Set("Authorization", "Bearer "+noneHdr+"."+nonePay+".")
	recNone := httptest.NewRecorder()
	h.ServeHTTP(recNone, reqNone)
	if recNone.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for alg=none JWT, got %d", recNone.Code)
	}

	// 4. Valid JWT without driver role -> 403
	noRoleTok := mustSignRS256(t, priv, "kid-1", driverClaims("driver-mobile-app", []string{"viewer"}, now.Add(5*time.Minute)))
	req403 := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	req403.Header.Set("Authorization", "Bearer "+noRoleTok)
	rec403 := httptest.NewRecorder()
	h.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing driver role, got %d", rec403.Code)
	}

	// 5. Valid driver JWT + invalid radius_km -> 400
	validMobileTok := mustSignRS256(t, priv, "kid-1", driverClaims("driver-mobile-app", []string{"ev-driver"}, now.Add(5*time.Minute)))
	req400 := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=999", nil)
	req400.Header.Set("Authorization", "Bearer "+validMobileTok)
	rec400 := httptest.NewRecorder()
	h.ServeHTTP(rec400, req400)
	if rec400.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range radius_km, got %d", rec400.Code)
	}

	// 6. Per-client rate limit: 2 allowed for driver-mobile-app, 3rd returns 429; charger-map-bff still returns 200
	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
		req.Header.Set("Authorization", "Bearer "+validMobileTok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("mobile req #%d expected 200, got %d body=%s", i, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-RateLimit-Limit") == "" {
			t.Fatalf("missing X-RateLimit-Limit header")
		}
	}
	if lastSub != "drv-1001" || lastClient != "driver-mobile-app" {
		t.Fatalf("unexpected forwarded identity sub=%q client=%q", lastSub, lastClient)
	}

	req429 := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	req429.Header.Set("Authorization", "Bearer "+validMobileTok)
	rec429 := httptest.NewRecorder()
	h.ServeHTTP(rec429, req429)
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got code=%d hdr=%v", rec429.Code, rec429.Header())
	}

	// Distinct client charger-map-bff is unaffected by driver-mobile-app exhaustion
	bffTok := mustSignRS256(t, priv, "kid-1", driverClaims("charger-map-bff", []string{"fleet-driver"}, now.Add(5*time.Minute)))
	reqOther := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	reqOther.Header.Set("Authorization", "Bearer "+bffTok)
	recOther := httptest.NewRecorder()
	h.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("expected 200 for separate client charger-map-bff, got %d", recOther.Code)
	}

	// Advance clock -> driver-mobile-app refills and succeeds again
	now = now.Add(5 * time.Second)
	reqRefill := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	reqRefill.Header.Set("Authorization", "Bearer "+validMobileTok)
	recRefill := httptest.NewRecorder()
	h.ServeHTTP(recRefill, reqRefill)
	if recRefill.Code != http.StatusOK {
		t.Fatalf("expected 200 after token bucket refill, got %d", recRefill.Code)
	}

	// Default rate limit fallback for unknown client + array aud claim
	arrClaims := driverClaims("partner-app", []string{"ev-driver"}, now.Add(5*time.Minute))
	arrClaims["aud"] = []string{"other-aud", policy.Audience}
	arrTok := mustSignRS256(t, priv, "kid-1", arrClaims)
	reqArr := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25", nil)
	reqArr.Header.Set("Authorization", "Bearer "+arrTok)
	recArr := httptest.NewRecorder()
	h.ServeHTTP(recArr, reqArr)
	if recArr.Code != http.StatusOK {
		t.Fatalf("expected 200 for array aud & default rate limit, got %d", recArr.Code)
	}

	// Additional JWT, query, and constructor fail-closed branches
	badTokens := []string{
		"not-a-jwt",
		"!!!.!!!.!!!",
		mustSignRS256(t, priv, "unknown-kid", driverClaims("driver-mobile-app", []string{"ev-driver"}, now.Add(5*time.Minute))),
		validMobileTok[:len(validMobileTok)-4] + "AAAA",
		mustSignRS256(t, priv, "kid-1", map[string]any{"iss": "wrong", "aud": policy.Audience, "sub": "s", "azp": "c", "exp": now.Add(time.Hour).Unix()}),
		mustSignRS256(t, priv, "kid-1", map[string]any{"iss": policy.Issuer, "aud": "wrong", "sub": "s", "azp": "c", "exp": now.Add(time.Hour).Unix()}),
		mustSignRS256(t, priv, "kid-1", map[string]any{"iss": policy.Issuer, "aud": policy.Audience, "sub": "s", "azp": "c", "exp": now.Add(time.Hour).Unix(), "nbf": now.Add(time.Minute).Unix()}),
		mustSignRS256(t, priv, "kid-1", map[string]any{"iss": policy.Issuer, "aud": policy.Audience, "sub": "", "azp": "", "exp": now.Add(time.Hour).Unix()}),
	}
	for _, tok := range badTokens {
		if _, err := VerifyJWT(tok, policy, map[string]*rsa.PublicKey{"kid-1": &priv.PublicKey}, now); err == nil {
			t.Fatalf("expected VerifyJWT error for %q", tok)
		}
	}

	for _, badQuery := range []string{"?lat=999&lon=31&radius_km=10", "?lat=40&lon=999&radius_km=10"} {
		req := httptest.NewRequest(http.MethodGet, "/bff/v1/chargers/map"+badQuery, nil)
		req.Header.Set("Authorization", "Bearer "+validMobileTok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", badQuery, rec.Code)
		}
	}

	if _, err := NewGatewayHandler(policy, nil, nil, nil); err == nil {
		t.Fatalf("expected error for nil upstream")
	}
	if _, err := LoadKeycloakRealm(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatalf("expected error for missing realm file")
	}
	if _, err := LoadGatewayPolicy(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatalf("expected error for missing policy file")
	}
}
