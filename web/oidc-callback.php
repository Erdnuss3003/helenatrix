<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/oidc.php';
try {
    if (!oidcAvailable()) throw new RuntimeException('SSO ist nicht konfiguriert.');
    $flow = $_SESSION['oidc_flow'] ?? null; unset($_SESSION['oidc_flow']);
    if (!is_array($flow) || time() - (int) ($flow['created'] ?? 0) > 600) throw new RuntimeException('SSO-Anmeldung ist abgelaufen.');
    if (!is_string($_GET['state'] ?? null) || !hash_equals((string) $flow['state'], (string) $_GET['state'])) throw new RuntimeException('OIDC-State ist ungültig.');
    if (isset($_GET['error'])) throw new RuntimeException('Anmeldung wurde vom Identitätsanbieter abgelehnt.');
    $code = (string) ($_GET['code'] ?? ''); if ($code === '') throw new RuntimeException('Autorisierungscode fehlt.');
    $discovery = oidcDiscovery(); $config = oidcConfig();
    $form = ['grant_type' => 'authorization_code', 'code' => $code, 'redirect_uri' => oidcRedirectUri(), 'client_id' => $config['client_id'], 'code_verifier' => (string) $flow['verifier']];
    if ($config['client_secret'] !== '') $form['client_secret'] = $config['client_secret'];
    $tokens = oidcHttp((string) $discovery['token_endpoint'], ['form' => $form]);
    if (!is_string($tokens['id_token'] ?? null)) throw new RuntimeException('ID-Token fehlt.');
    $claims = oidcValidateIdToken($tokens['id_token'], $discovery, (string) $flow['nonce']); $user = oidcSignIn($claims);
    audit('auth.oidc-login', (string) $user['username'], ['issuer' => $config['issuer']]); header('Location: index.php');
} catch (Throwable $error) { audit('auth.oidc-login-failed', null, ['error' => $error->getMessage()]); $_SESSION['oidc_error'] = 'Die Identität konnte nicht bestätigt werden. Details wurden im Audit-Protokoll gespeichert.'; header('Location: login.php'); }
