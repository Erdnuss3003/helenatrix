<?php
declare(strict_types=1);

require_once __DIR__ . '/config.php';
require_once __DIR__ . '/i18n.php';

function configuredWebProtocol(): ?string
{
    $curl = curl_init(helenatrixApiUrl('config'));
    curl_setopt_array($curl, [
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_CONNECTTIMEOUT_MS => 250,
        CURLOPT_TIMEOUT_MS => 500,
        CURLOPT_HTTPHEADER => ['Accept: application/json'],
    ]);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    curl_close($curl);
    if (!is_string($response) || $status !== 200) {
        return null;
    }
    $configuration = json_decode($response, true);
    $protocol = is_array($configuration) ? ($configuration['webProtocol'] ?? null) : null;
    return in_array($protocol, ['http', 'https'], true) ? $protocol : 'http';
}

function currentRequestProtocol(): string
{
    $https = isset($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== '' && $_SERVER['HTTPS'] !== 'off';
    $trustProxy = filter_var(getenv('HELENATRIX_TRUST_PROXY') ?: 'false', FILTER_VALIDATE_BOOLEAN);
    if ($trustProxy && isset($_SERVER['HTTP_X_FORWARDED_PROTO'])) {
        $forwarded = strtolower(trim(explode(',', (string) $_SERVER['HTTP_X_FORWARDED_PROTO'])[0]));
        if (in_array($forwarded, ['http', 'https'], true)) {
            return $forwarded;
        }
    }
    return $https ? 'https' : 'http';
}

function enforceConfiguredWebProtocol(): void
{
    if (PHP_SAPI === 'cli') {
        return;
    }
    $desired = configuredWebProtocol();
    if ($desired === null || $desired === currentRequestProtocol()) {
        return;
    }
    $host = (string) ($_SERVER['HTTP_HOST'] ?? '');
    if (!preg_match('/^(?:\[[0-9a-fA-F:]+\]|[A-Za-z0-9.-]+)(?::[0-9]{1,5})?$/D', $host)) {
        http_response_code(400);
        exit('Invalid host header');
    }
    if (str_starts_with($host, '[')) {
        $closingBracket = strpos($host, ']');
        $hostname = substr($host, 0, $closingBracket + 1);
    } else {
        $hostname = explode(':', $host, 2)[0];
    }
    $portVariable = $desired === 'https' ? 'HELENATRIX_HTTPS_PORT' : 'HELENATRIX_HTTP_PORT';
    $defaultPort = $desired === 'https' ? 443 : 80;
    $port = (int) (getenv($portVariable) ?: $defaultPort);
    if ($port < 1 || $port > 65535) {
        $port = $defaultPort;
    }
    $standardPort = ($desired === 'https' && $port === 443) || ($desired === 'http' && $port === 80);
    $host = $hostname . ($standardPort ? '' : ':' . $port);
    $uri = (string) ($_SERVER['REQUEST_URI'] ?? '/');
    $method = strtoupper((string) ($_SERVER['REQUEST_METHOD'] ?? 'GET'));
    if (!in_array($method, ['GET', 'HEAD'], true)) {
        http_response_code(409);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'web protocol changed; reload the page']);
        exit;
    }
    // A Secure cookie cannot be replaced by the HTTP endpoint. Remove it on
    // the still-secure response before redirecting from HTTPS back to HTTP,
    // otherwise every form submission receives a new session and fails CSRF.
    if ($desired === 'http' && currentRequestProtocol() === 'https') {
        setcookie('helenatrix_session', '', [
            'expires' => 1,
            'path' => getenv('HELENATRIX_SESSION_PATH') ?: '/helenatrix/',
            'secure' => true,
            'httponly' => true,
            'samesite' => 'Lax',
        ]);
    }
    header('Location: ' . $desired . '://' . $host . $uri, true, 302);
    exit;
}

enforceConfiguredWebProtocol();

if (PHP_SAPI !== 'cli' && !headers_sent()) {
    header("Content-Security-Policy: default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'");
    header('Referrer-Policy: no-referrer');
    header('Permissions-Policy: camera=(), microphone=(), geolocation=()');
    header('X-Content-Type-Options: nosniff');
    header('X-Frame-Options: DENY');
}

ini_set('session.use_strict_mode', '1');
ini_set('session.use_only_cookies', '1');
session_name('helenatrix_session');
session_set_cookie_params([
    'lifetime' => 0,
    'path' => getenv('HELENATRIX_SESSION_PATH') ?: '/helenatrix/',
    'secure' => currentRequestProtocol() === 'https',
    'httponly' => true,
    // OIDC returns through a top-level cross-site redirect. Lax keeps that
    // callback session-bound while still withholding cookies from subrequests.
    'samesite' => 'Lax',
]);
if (session_status() !== PHP_SESSION_ACTIVE) {
    session_start();
}

function csrfToken(): string
{
    if (!isset($_SESSION['csrf_token'])) {
        $_SESSION['csrf_token'] = bin2hex(random_bytes(32));
    }
    return (string) $_SESSION['csrf_token'];
}

function verifyCsrfToken(?string $token): bool
{
    return is_string($token) && hash_equals(csrfToken(), $token);
}

function userCount(): int
{
    return (int) db()->query('SELECT COUNT(*) FROM users')->fetchColumn();
}


function currentUser(): ?array
{
    if (!isset($_SESSION['user_id'])) {
        return null;
    }
    $statement = db()->prepare('SELECT id, username, display_name, system_role FROM users WHERE id = ? AND active = 1');
    $statement->execute([(int) $_SESSION['user_id']]);
    $user = $statement->fetch();
    if (!$user) {
        $_SESSION = [];
        return null;
    }
    return $user;
}

function requireLogin(): array
{
    if (userCount() === 0) {
        header('Location: setup.php');
        exit;
    }
    $user = currentUser();
    if (!$user) {
        header('Location: login.php');
        exit;
    }
    return $user;
}

function requireApiLogin(): array
{
    $user = currentUser();
    if (!$user) {
        http_response_code(401);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'authentication required']);
        exit;
    }
    return $user;
}

function requireApiCsrf(): void
{
    $token = $_SERVER['HTTP_X_CSRF_TOKEN'] ?? null;
    if (!verifyCsrfToken(is_string($token) ? $token : null)) {
        http_response_code(403);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'invalid CSRF token']);
        exit;
    }
}

function hasPermission(array $user, string $permission): bool
{
	if ($user['system_role'] === 'system_admin') {
		return true;
	}
	return in_array($permission, ['files.read', 'files.write'], true);
}

function requireApiPermission(string $permission): array
{
    $user = requireApiLogin();
    if (!hasPermission($user, $permission)) {
        http_response_code(403);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'permission denied']);
        exit;
    }
    return $user;
}

function requireSystemAdmin(): array
{
    $user = requireLogin();
    if ($user['system_role'] !== 'system_admin') {
        http_response_code(403);
        exit('Permission denied');
    }
    return $user;
}

function audit(string $action, ?string $target = null, ?array $details = null): void
{
    $statement = db()->prepare(
        'INSERT INTO audit_log (user_id, action, target, ip_address, details_json) VALUES (?, ?, ?, ?, ?)'
    );
    $statement->execute([
        $_SESSION['user_id'] ?? null,
        $action,
        $target,
        $_SERVER['REMOTE_ADDR'] ?? null,
        $details === null ? null : json_encode($details, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE),
    ]);
    pruneAuditLog();
    forwardAuditToService($action, $target, $details);
}

function pruneAuditLog(): void
{
    static $completed = false;
    if ($completed) return;
    $completed = true;
    db()->exec("DELETE FROM audit_log WHERE created_at < DATE_SUB(UTC_TIMESTAMP(6), INTERVAL 90 DAY)");
    db()->exec("DELETE FROM audit_log WHERE id <= COALESCE((SELECT cutoff FROM (SELECT id AS cutoff FROM audit_log ORDER BY id DESC LIMIT 1 OFFSET 99999) AS retained), 0)");
}

function forwardAuditToService(string $action, ?string $target, ?array $details): void
{
    if (!function_exists('curl_init')) {
        return;
    }
    try {
        $user = currentUser();
        $payload = json_encode([
            'action' => $action,
            'target' => $target ?? '',
            'username' => $user['username'] ?? '',
            'ipAddress' => $_SERVER['REMOTE_ADDR'] ?? '',
            'details' => $details,
        ], JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
        if (!is_string($payload)) {
            return;
        }
        $curl = curl_init(helenatrixApiUrl('log'));
        if ($curl === false) {
            return;
        }
        curl_setopt_array($curl, [
            CURLOPT_POST => true,
            CURLOPT_POSTFIELDS => $payload,
            CURLOPT_HTTPHEADER => ['Content-Type: application/json', 'Accept: application/json'],
            CURLOPT_RETURNTRANSFER => true,
            CURLOPT_CONNECTTIMEOUT_MS => 300,
            CURLOPT_TIMEOUT_MS => 800,
        ]);
        curl_exec($curl);
        curl_close($curl);
    } catch (Throwable) {
        // Auditing in MySQL remains authoritative; remote forwarding must not
        // break login or administration when the local API is unavailable.
    }
}
