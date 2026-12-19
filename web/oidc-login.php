<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/oidc.php';
if (!oidcAvailable()) { http_response_code(404); exit('SSO ist nicht konfiguriert.'); }
try {
    $discovery = oidcDiscovery(); $state = bin2hex(random_bytes(32)); $nonce = bin2hex(random_bytes(32)); $verifier = rtrim(strtr(base64_encode(random_bytes(48)), '+/', '-_'), '=');
    $_SESSION['oidc_flow'] = ['state' => $state, 'nonce' => $nonce, 'verifier' => $verifier, 'created' => time()];
    $query = http_build_query(['response_type' => 'code', 'client_id' => oidcConfig()['client_id'], 'redirect_uri' => oidcRedirectUri(), 'scope' => oidcConfig()['scopes'], 'state' => $state, 'nonce' => $nonce, 'code_challenge' => rtrim(strtr(base64_encode(hash('sha256', $verifier, true)), '+/', '-_'), '='), 'code_challenge_method' => 'S256']);
    header('Location: ' . $discovery['authorization_endpoint'] . '?' . $query, true, 302);
} catch (Throwable $error) { audit('auth.oidc-start-failed', null, ['error' => $error->getMessage()]); http_response_code(502); exit('SSO konnte nicht gestartet werden.'); }
