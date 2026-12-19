<?php
declare(strict_types=1);

require_once __DIR__ . '/auth.php';

function oidcConfig(): array
{
    $configuration = [
        'enabled' => filter_var(getenv('HELENATRIX_OIDC_ENABLED') ?: 'false', FILTER_VALIDATE_BOOLEAN),
        'issuer' => rtrim(trim((string) getenv('HELENATRIX_OIDC_ISSUER')), '/'),
        'client_id' => trim((string) getenv('HELENATRIX_OIDC_CLIENT_ID')),
        'client_secret' => (string) getenv('HELENATRIX_OIDC_CLIENT_SECRET'),
        'label' => trim((string) (getenv('HELENATRIX_OIDC_LABEL') ?: 'Mit SSO anmelden')),
        'admin_group' => trim((string) getenv('HELENATRIX_OIDC_ADMIN_GROUP')),
        'username_claim' => trim((string) (getenv('HELENATRIX_OIDC_USERNAME_CLAIM') ?: 'preferred_username')),
        'display_name_claim' => trim((string) (getenv('HELENATRIX_OIDC_DISPLAY_NAME_CLAIM') ?: 'name')),
        'email_claim' => trim((string) (getenv('HELENATRIX_OIDC_EMAIL_CLAIM') ?: 'email')),
        'groups_claim' => trim((string) (getenv('HELENATRIX_OIDC_GROUPS_CLAIM') ?: 'groups')),
        'scopes' => trim((string) (getenv('HELENATRIX_OIDC_SCOPES') ?: 'openid profile email')),
        'allow_http' => filter_var(getenv('HELENATRIX_OIDC_ALLOW_HTTP') ?: 'false', FILTER_VALIDATE_BOOLEAN),
    ];
    $path = getenv('HELENATRIX_OIDC_CONFIG_PATH') ?: '/var/lib/helenatrix-web/oidc.json';
    if (is_file($path)) {
        $stored = json_decode((string) file_get_contents($path), true);
        if (is_array($stored)) {
            foreach (['enabled', 'issuer', 'client_id', 'client_secret', 'label', 'admin_group', 'username_claim', 'display_name_claim', 'email_claim', 'groups_claim', 'scopes', 'allow_http'] as $key) {
                if (array_key_exists($key, $stored)) $configuration[$key] = $stored[$key];
            }
        }
    }
    $configuration['enabled'] = (bool) $configuration['enabled'];
    $configuration['allow_http'] = (bool) $configuration['allow_http'];
    foreach (['issuer', 'client_id', 'client_secret', 'label', 'admin_group', 'username_claim', 'display_name_claim', 'email_claim', 'groups_claim', 'scopes'] as $key) $configuration[$key] = trim((string) $configuration[$key]);
    $configuration['issuer'] = rtrim($configuration['issuer'], '/');
    return $configuration;
}

function oidcConfigPath(): string { return getenv('HELENATRIX_OIDC_CONFIG_PATH') ?: '/var/lib/helenatrix-web/oidc.json'; }

function oidcValidateConfiguration(array $configuration): array
{
    $normalized = [
        'enabled' => (bool) ($configuration['enabled'] ?? false),
        'issuer' => rtrim(trim((string) ($configuration['issuer'] ?? '')), '/'),
        'client_id' => trim((string) ($configuration['client_id'] ?? '')),
        'client_secret' => trim((string) ($configuration['client_secret'] ?? '')),
        'label' => trim((string) ($configuration['label'] ?? 'Mit SSO anmelden')),
        'admin_group' => trim((string) ($configuration['admin_group'] ?? '')),
        'username_claim' => trim((string) ($configuration['username_claim'] ?? 'preferred_username')),
        'display_name_claim' => trim((string) ($configuration['display_name_claim'] ?? 'name')),
        'email_claim' => trim((string) ($configuration['email_claim'] ?? 'email')),
        'groups_claim' => trim((string) ($configuration['groups_claim'] ?? 'groups')),
        'scopes' => trim((string) ($configuration['scopes'] ?? 'openid profile email')),
        'allow_http' => (bool) ($configuration['allow_http'] ?? false),
    ];
    if ($normalized['label'] === '' || strlen($normalized['label']) > 80) throw new RuntimeException('Der Name der SSO-Schaltfläche ist ungültig.');
    foreach (['username_claim', 'display_name_claim', 'email_claim', 'groups_claim'] as $claimKey) {
        if (!preg_match('/^[A-Za-z0-9_.:-]{1,128}$/D', $normalized[$claimKey])) throw new RuntimeException('Die konfigurierten Claim-Namen sind ungültig.');
    }
    if (strlen($normalized['issuer']) > 1024 || strlen($normalized['client_id']) > 255 || strlen($normalized['client_secret']) > 4096 || strlen($normalized['admin_group']) > 255 || strlen($normalized['scopes']) > 512) throw new RuntimeException('Die OIDC-Konfiguration überschreitet die zulässige Länge.');
    if ($normalized['issuer'] !== '') {
        $parts = parse_url($normalized['issuer']); $scheme = strtolower((string) ($parts['scheme'] ?? ''));
        if (!isset($parts['host']) || ($scheme !== 'https' && !($scheme === 'http' && $normalized['allow_http']))) throw new RuntimeException('Die Issuer-URL muss eine gültige HTTPS-Adresse sein.');
        if (isset($parts['user']) || isset($parts['pass']) || isset($parts['fragment']) || isset($parts['query'])) throw new RuntimeException('Die Issuer-URL darf keine Zugangsdaten, Abfrage oder Fragment enthalten.');
    }
    $scopes = preg_split('/\s+/', $normalized['scopes']) ?: [];
    if (!in_array('openid', $scopes, true)) throw new RuntimeException('Der Scope openid ist erforderlich.');
    if ($normalized['enabled'] && ($normalized['issuer'] === '' || $normalized['client_id'] === '')) throw new RuntimeException('Issuer-URL und Client-ID sind zum Aktivieren erforderlich.');
    return $normalized;
}

function oidcSaveConfiguration(array $configuration): void
{
    $path = oidcConfigPath(); $directory = dirname($path);
    if (!is_dir($directory) && !mkdir($directory, 0700, true) && !is_dir($directory)) throw new RuntimeException('SSO-Konfigurationsverzeichnis konnte nicht angelegt werden.');
    $temporary = $path . '.tmp-' . bin2hex(random_bytes(6));
    $json = json_encode($configuration, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
    if (file_put_contents($temporary, $json . "\n", LOCK_EX) === false) throw new RuntimeException('SSO-Konfiguration konnte nicht geschrieben werden.');
    chmod($temporary, 0600);
    if (!rename($temporary, $path)) { @unlink($temporary); throw new RuntimeException('SSO-Konfiguration konnte nicht aktiviert werden.'); }
}

function oidcPublicConfiguration(array $configuration): array
{
    return ['enabled' => $configuration['enabled'], 'issuer' => $configuration['issuer'], 'clientId' => $configuration['client_id'], 'clientSecretConfigured' => $configuration['client_secret'] !== '', 'label' => $configuration['label'], 'adminGroup' => $configuration['admin_group'], 'usernameClaim' => $configuration['username_claim'], 'displayNameClaim' => $configuration['display_name_claim'], 'emailClaim' => $configuration['email_claim'], 'groupsClaim' => $configuration['groups_claim'], 'scopes' => $configuration['scopes'], 'allowHttp' => $configuration['allow_http']];
}

function oidcAvailable(): bool
{
    $config = oidcConfig();
    return $config['enabled'] && $config['issuer'] !== '' && $config['client_id'] !== '' && in_array('openid', preg_split('/\s+/', $config['scopes']) ?: [], true);
}

function oidcBase64UrlDecode(string $value): string
{
    $decoded = base64_decode(strtr($value, '-_', '+/') . str_repeat('=', (4 - strlen($value) % 4) % 4), true);
    if (!is_string($decoded)) throw new RuntimeException('Ungültige Base64URL-Daten.');
    return $decoded;
}

function oidcJson(string $value): array
{
    $decoded = json_decode($value, true, 32, JSON_THROW_ON_ERROR);
    if (!is_array($decoded)) throw new RuntimeException('Ungültige OIDC-Antwort.');
    return $decoded;
}

function oidcHttp(string $url, array $options = [], ?bool $allowHttp = null): array
{
    $config = oidcConfig();
    $allowHttp ??= $config['allow_http'];
    $scheme = strtolower((string) (parse_url($url)['scheme'] ?? ''));
    if ($scheme !== 'https' && !($scheme === 'http' && $allowHttp)) throw new RuntimeException('OIDC-Endpunkte müssen HTTPS verwenden.');
    $curl = curl_init($url);
    if ($curl === false) throw new RuntimeException('OIDC-Verbindung konnte nicht vorbereitet werden.');
    curl_setopt_array($curl, [CURLOPT_RETURNTRANSFER => true, CURLOPT_CONNECTTIMEOUT => 5, CURLOPT_TIMEOUT => 15, CURLOPT_FOLLOWLOCATION => false, CURLOPT_HTTPHEADER => array_merge(['Accept: application/json'], $options['headers'] ?? [])]);
    if (isset($options['form'])) curl_setopt_array($curl, [CURLOPT_POST => true, CURLOPT_POSTFIELDS => http_build_query($options['form'])]);
    $body = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    $error = curl_error($curl);
    curl_close($curl);
    if (!is_string($body) || $status < 200 || $status >= 300) throw new RuntimeException('OIDC-Anbieter nicht erreichbar' . ($error !== '' ? ': ' . $error : ' (HTTP ' . $status . ')'));
    return oidcJson($body);
}

function oidcDiscovery(?array $configuration = null, ?callable $httpClient = null): array
{
    $config = $configuration ?? oidcConfig();
    $httpClient ??= 'oidcHttp';
    $document = $httpClient($config['issuer'] . '/.well-known/openid-configuration', [], (bool) $config['allow_http']);
    if (!hash_equals($config['issuer'], rtrim((string) ($document['issuer'] ?? ''), '/'))) throw new RuntimeException('Der OIDC-Issuer stimmt nicht überein.');
    foreach (['authorization_endpoint', 'token_endpoint', 'jwks_uri'] as $field) if (!isset($document[$field]) || !is_string($document[$field])) throw new RuntimeException('OIDC-Discovery ist unvollständig.');
    return $document;
}

function oidcRedirectUri(): string
{
    $override = trim((string) getenv('HELENATRIX_OIDC_REDIRECT_URI'));
    if ($override !== '') return $override;
    $host = (string) ($_SERVER['HTTP_HOST'] ?? '');
    if (!preg_match('/^(?:\[[0-9a-fA-F:]+\]|[A-Za-z0-9.-]+)(?::[0-9]{1,5})?$/D', $host)) throw new RuntimeException('Ungültiger Host-Header.');
    return currentRequestProtocol() . '://' . $host . rtrim(dirname((string) ($_SERVER['SCRIPT_NAME'] ?? '/')), '/\\') . '/oidc-callback.php';
}

function oidcAsn1Length(int $length): string
{
    if ($length < 128) return chr($length);
    $bytes = ltrim(pack('N', $length), "\0");
    return chr(0x80 | strlen($bytes)) . $bytes;
}

function oidcAsn1(string $tag, string $value): string { return $tag . oidcAsn1Length(strlen($value)) . $value; }

function oidcRsaPublicKeyPem(string $modulus, string $exponent): string
{
    $n = oidcBase64UrlDecode($modulus); $e = oidcBase64UrlDecode($exponent);
    if ((ord($n[0]) & 0x80) !== 0) $n = "\0" . $n;
    if ((ord($e[0]) & 0x80) !== 0) $e = "\0" . $e;
    $rsa = oidcAsn1("\x30", oidcAsn1("\x02", $n) . oidcAsn1("\x02", $e));
    $algorithm = hex2bin('300d06092a864886f70d0101010500');
    $spki = oidcAsn1("\x30", $algorithm . oidcAsn1("\x03", "\0" . $rsa));
    return "-----BEGIN PUBLIC KEY-----\n" . chunk_split(base64_encode($spki), 64, "\n") . "-----END PUBLIC KEY-----\n";
}

function oidcValidateIdToken(string $token, array $discovery, string $expectedNonce, ?callable $httpClient = null, ?int $currentTime = null): array
{
    $parts = explode('.', $token);
    if (count($parts) !== 3) throw new RuntimeException('Ungültiges ID-Token.');
    $header = oidcJson(oidcBase64UrlDecode($parts[0])); $claims = oidcJson(oidcBase64UrlDecode($parts[1]));
    if (($header['alg'] ?? '') !== 'RS256' || !is_string($header['kid'] ?? null)) throw new RuntimeException('Nicht unterstützte ID-Token-Signatur.');
    $httpClient ??= 'oidcHttp';
    $jwks = $httpClient((string) $discovery['jwks_uri']); $key = null;
    foreach (($jwks['keys'] ?? []) as $candidate) if (($candidate['kid'] ?? null) === $header['kid'] && ($candidate['kty'] ?? null) === 'RSA') $key = $candidate;
    if (!is_array($key) || !isset($key['n'], $key['e'])) throw new RuntimeException('Signaturschlüssel nicht gefunden.');
    if (openssl_verify($parts[0] . '.' . $parts[1], oidcBase64UrlDecode($parts[2]), oidcRsaPublicKeyPem((string) $key['n'], (string) $key['e']), OPENSSL_ALGO_SHA256) !== 1) throw new RuntimeException('ID-Token-Signatur ist ungültig.');
    $config = oidcConfig(); $audience = $claims['aud'] ?? null; $audiences = is_array($audience) ? $audience : [$audience];
    if (!hash_equals($config['issuer'], rtrim((string) ($claims['iss'] ?? ''), '/')) || !in_array($config['client_id'], $audiences, true)) throw new RuntimeException('ID-Token wurde nicht für Helenatrix ausgestellt.');
    if (count($audiences) > 1 && (!is_string($claims['azp'] ?? null) || !hash_equals($config['client_id'], $claims['azp']))) throw new RuntimeException('ID-Token enthält keine gültige autorisierte Partei.');
    $now = $currentTime ?? time();
    if ((int) ($claims['exp'] ?? 0) < $now - 30 || (int) ($claims['iat'] ?? 0) > $now + 60) throw new RuntimeException('ID-Token ist zeitlich ungültig.');
    if (!is_string($claims['nonce'] ?? null) || !hash_equals($expectedNonce, $claims['nonce'])) throw new RuntimeException('OIDC-Nonce ist ungültig.');
    if (!is_string($claims['sub'] ?? null) || $claims['sub'] === '') throw new RuntimeException('OIDC-Subjekt fehlt.');
    return $claims;
}

function oidcHasActiveLocalAdministrator(?PDO $database = null): bool
{
    $database ??= db();
    $statement = $database->query("SELECT COUNT(*) FROM users u LEFT JOIN oidc_identities i ON i.user_id = u.id WHERE u.system_role = 'system_admin' AND u.active = 1 AND i.user_id IS NULL");
    return (int) $statement->fetchColumn() > 0;
}

function oidcRequireBreakGlassAdministrator(array $configuration, ?PDO $database = null): void
{
    if (($configuration['enabled'] ?? false) && !oidcHasActiveLocalAdministrator($database)) {
        throw new RuntimeException('SSO kann nur mit mindestens einem aktiven lokalen Notfall-Administrator aktiviert werden.');
    }
}

function oidcEnsureSchema(): void
{
    // The container entrypoint applies versioned database migrations before the web server starts.
}

function oidcClaim(array $claims, string $name): mixed
{
    if (array_key_exists($name, $claims)) return $claims[$name];
    $value = $claims;
    foreach (explode('.', $name) as $segment) {
        if (!is_array($value) || !array_key_exists($segment, $value)) return null;
        $value = $value[$segment];
    }
    return $value;
}

function oidcGroups(array $claims, array $config): array
{
    $groupValue = oidcClaim($claims, (string) $config['groups_claim']);
    if (is_array($groupValue)) {
        return array_values(array_unique(array_filter($groupValue, static fn (mixed $group): bool => is_string($group) && $group !== '')));
    }
    if (!is_string($groupValue) || trim($groupValue) === '') return [];
    $groups = preg_split('/[\s,]+/', trim($groupValue)) ?: [];
    return array_values(array_unique(array_filter($groups, static fn (string $group): bool => $group !== '')));
}

function oidcRoleForClaims(array $claims, array $config): string
{
    $adminGroup = trim((string) ($config['admin_group'] ?? ''));
    return $adminGroup !== '' && in_array($adminGroup, oidcGroups($claims, $config), true) ? 'system_admin' : 'user';
}

function oidcSignIn(array $claims): array
{
    oidcEnsureSchema(); $config = oidcConfig(); $subject = (string) $claims['sub'];
    $statement = db()->prepare('SELECT u.id, u.active, u.system_role FROM oidc_identities i JOIN users u ON u.id = i.user_id WHERE i.provider = ? AND i.subject = ?');
    $statement->execute([$config['issuer'], $subject]); $identity = $statement->fetch();
    if (is_array($identity) && (int) $identity['active'] !== 1) throw new RuntimeException('Das Helenatrix-Konto ist deaktiviert.');
    $id = is_array($identity) ? (int) $identity['id'] : 0;
    if (!$id) {
        $emailValue = oidcClaim($claims, $config['email_claim']);
        $email = filter_var($emailValue, FILTER_VALIDATE_EMAIL) ? (string) $emailValue : '';
        $usernameValue = oidcClaim($claims, $config['username_claim']);
        $preferred = is_scalar($usernameValue) ? trim((string) $usernameValue) : $email;
        $username = preg_replace('/[^A-Za-z0-9_.@-]/', '_', $preferred) ?: 'sso_' . substr(hash('sha256', $config['issuer'] . '|' . $subject), 0, 16);
        $displayNameValue = oidcClaim($claims, $config['display_name_claim']);
        $displayName = is_scalar($displayNameValue) ? trim((string) $displayNameValue) : $username;
        if ($displayName === '') $displayName = $username;
        $role = oidcRoleForClaims($claims, $config);
        db()->beginTransaction();
        try {
            $existing = db()->prepare('SELECT id FROM users WHERE username = ?'); $existing->execute([$username]);
            if ($existing->fetchColumn()) throw new RuntimeException('Der SSO-Benutzername ist bereits lokal vergeben.');
            $insert = db()->prepare('INSERT INTO users (username, display_name, password_hash, system_role, active) VALUES (?, ?, ?, ?, 1)');
            $insert->execute([$username, $displayName, password_hash(bin2hex(random_bytes(32)), PASSWORD_DEFAULT), $role]);
            $id = (int) db()->lastInsertId(); db()->prepare('INSERT INTO oidc_identities (provider, subject, user_id) VALUES (?, ?, ?)')->execute([$config['issuer'], $subject, $id]); db()->commit();
        } catch (Throwable $error) { if (db()->inTransaction()) db()->rollBack(); throw $error; }
    } else {
        // The IdP is authoritative for every OIDC-backed account. Re-evaluate
        // the effective role on every login so removed group membership revokes
        // administrator privileges immediately instead of creating role drift.
        $role = oidcRoleForClaims($claims, $config);
        $oldRole = (string) $identity['system_role'];
        if (!hash_equals($oldRole, $role)) {
            db()->prepare('UPDATE users SET system_role = ? WHERE id = ?')->execute([$role, $id]);
            audit('auth.oidc-role-sync', (string) $id, ['old_role' => $oldRole, 'new_role' => $role, 'issuer' => $config['issuer']]);
        }
    }
    db()->prepare('UPDATE users SET last_login_at = NOW(6) WHERE id = ?')->execute([(int) $id]); session_regenerate_id(true); $_SESSION['user_id'] = (int) $id;
    return currentUser() ?? throw new RuntimeException('SSO-Benutzer konnte nicht angemeldet werden.');
}
