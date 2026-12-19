<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/oidc.php';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');
$user = requireApiLogin();
if ($user['system_role'] !== 'system_admin') { http_response_code(403); exit(json_encode(['error' => 'administrator permission required'])); }
$method = (string) ($_SERVER['REQUEST_METHOD'] ?? 'GET');
if (!in_array($method, ['GET', 'PUT', 'POST'], true)) { http_response_code(405); header('Allow: GET, PUT, POST'); exit(json_encode(['error' => 'method not allowed'])); }
if ($method !== 'GET') requireApiCsrf();

try {
    if ($method === 'GET') { echo json_encode(oidcPublicConfiguration(oidcConfig()), JSON_UNESCAPED_SLASHES); exit; }
    $payload = json_decode((string) file_get_contents('php://input'), true, 16, JSON_THROW_ON_ERROR);
    if (!is_array($payload)) throw new RuntimeException('Ungültige SSO-Konfiguration.');
    $current = oidcConfig();
    $candidate = oidcValidateConfiguration([
        'enabled' => $payload['enabled'] ?? false,
        'issuer' => $payload['issuer'] ?? '',
        'client_id' => $payload['clientId'] ?? '',
        'client_secret' => ($payload['clearClientSecret'] ?? false) ? '' : ((string) ($payload['clientSecret'] ?? '') !== '' ? $payload['clientSecret'] : $current['client_secret']),
        'label' => $payload['label'] ?? 'Mit SSO anmelden',
        'admin_group' => $payload['adminGroup'] ?? '',
        'username_claim' => $payload['usernameClaim'] ?? 'preferred_username',
        'display_name_claim' => $payload['displayNameClaim'] ?? 'name',
        'email_claim' => $payload['emailClaim'] ?? 'email',
        'groups_claim' => $payload['groupsClaim'] ?? 'groups',
        'scopes' => $payload['scopes'] ?? 'openid profile email',
        'allow_http' => $payload['allowHttp'] ?? false,
    ]);
    $mustTest = $method === 'POST' || $candidate['enabled'];
    if ($mustTest && ($candidate['issuer'] === '' || $candidate['client_id'] === '')) throw new RuntimeException('Issuer-URL und Client-ID sind für den Verbindungstest erforderlich.');
    if ($mustTest) {
        $discovery = oidcDiscovery($candidate);
        $result = ['success' => true, 'issuer' => $discovery['issuer'], 'authorizationEndpoint' => $discovery['authorization_endpoint'], 'tokenEndpoint' => $discovery['token_endpoint'], 'jwksUri' => $discovery['jwks_uri']];
    }
    if ($method === 'POST') { audit('auth.oidc-test', $candidate['issuer']); echo json_encode($result, JSON_UNESCAPED_SLASHES); exit; }
    oidcRequireBreakGlassAdministrator($candidate);
    oidcSaveConfiguration($candidate);
    audit('auth.oidc-config-update', $candidate['issuer'], ['enabled' => $candidate['enabled'], 'client_id' => $candidate['client_id'], 'admin_group' => $candidate['admin_group']]);
    echo json_encode(oidcPublicConfiguration($candidate), JSON_UNESCAPED_SLASHES);
} catch (JsonException|RuntimeException $error) {
    http_response_code(400); echo json_encode(['error' => $error->getMessage()], JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
} catch (Throwable $error) {
    http_response_code(500); echo json_encode(['error' => 'SSO-Konfiguration konnte nicht verarbeitet werden.']);
}
