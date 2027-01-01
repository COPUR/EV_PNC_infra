@PLT-37 @UC-PLT-38 @PLT-FS-06 @PLT-F46 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-37
Feature: API Gateway with Keycloak OIDC, JWT Validation, Per-Client Rate Limits, and Charger Map BFF
  As a platform and backend engineer securing EV PnC driver traffic
  I want an API gateway backed by a Keycloak driver realm that validates RS256 JWTs, enforces per-client rate limits, and serves the charger map BFF route
  So that only authenticated drivers within their client quota can query charger availability without exposing upstream services

  Background:
    Given the Keycloak driver realm "ev-pnc-drivers" requires PKCE S256, RS256 tokens, and refresh-token rotation
    And the workflow trace pattern is "/plt/api-gateway-oidc/evpnc-platform-infra/mvp-1/keycloak-jwt-rate-limits/v01/enforce-gateway-policy"

  @happy @oidc @bff
  Scenario: Authenticated driver accesses the charger map BFF route within rate limits
    Given a driver holds a valid RS256 JWT issued by the "ev-pnc-drivers" Keycloak realm with role "ev-driver"
    When the driver requests "GET /bff/v1/chargers/map?lat=40.735&lon=31.606&radius_km=25"
    Then the API gateway validates the JWT signature and claims and forwards the request to the charger map BFF
    And the response returns HTTP 200 with rate-limit headers

  @rate-limit
  Scenario: Per-client rate limit throttles an abusive client without impacting other clients
    Given client "driver-mobile-app" has a burst limit of 2 requests
    When client "driver-mobile-app" sends 3 consecutive valid requests to "/bff/v1/chargers/map"
    Then the 3rd request fails closed with HTTP 429 and a "Retry-After" header without invoking the upstream BFF
    And a concurrent request from client "charger-map-bff" still returns HTTP 200

  @negative @security @fail-closed
  Scenario: Missing, expired, algorithm-downgraded, or unauthorized JWTs and invalid map bounds fail closed
    Given an unauthenticated request, an expired or alg-none JWT, a JWT lacking driver roles, or an out-of-range charger map radius
    When the API gateway evaluates the request
    Then it rejects the request with HTTP 401, 403, or 400 and never forwards traffic to the upstream charger map BFF

  @idempotency
  Scenario: Re-running realm and gateway policy validation is deterministic and side-effect free
    Given valid "gateway/keycloak/drivers-realm.json" and "gateway/gateway-policy.json" files
    When the gateway policy validators run repeatedly
    Then every run returns an identical zero-error result with zero mutated state
