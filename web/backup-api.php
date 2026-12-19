<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';

header('X-Content-Type-Options: nosniff');
$user = requireApiLogin();
if ($user['system_role'] !== 'system_admin') {
    http_response_code(403);
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => 'administrator permission required']);
    exit;
}

$method = (string) ($_SERVER['REQUEST_METHOD'] ?? 'GET');
$action = (string) ($_GET['action'] ?? 'list');

function callBackupApi(string $path, string $method = 'GET', ?string $body = null): array
{
    $curl = curl_init(helenatrixApiUrl($path));
    $options = [CURLOPT_CUSTOMREQUEST => $method, CURLOPT_RETURNTRANSFER => true, CURLOPT_CONNECTTIMEOUT => 3, CURLOPT_TIMEOUT => 15, CURLOPT_HTTPHEADER => ['Accept: application/json']];
    if ($body !== null) {
        $options[CURLOPT_POSTFIELDS] = $body;
        $options[CURLOPT_HTTPHEADER][] = 'Content-Type: application/json';
    }
    curl_setopt_array($curl, $options);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    curl_close($curl);
    return ['body' => is_string($response) ? $response : '', 'status' => $status ?: 502];
}

if ($method === 'GET' && $action === 'download') {
    $name = (string) ($_GET['name'] ?? '');
    if (!preg_match('/^(?:helenatrix|tftp-helenatrix)-[0-9]{8}-[0-9]{6}\.tar\.gz(?:\.enc)?$/D', $name)) {
        http_response_code(400);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'invalid backup name']);
        exit;
    }
    session_write_close();
    header('Content-Type: application/octet-stream');
    header('Content-Disposition: attachment; filename="' . $name . '"');
    header('Cache-Control: no-store, max-age=0');
    $curl = curl_init(helenatrixApiUrl('backups/download?name=' . rawurlencode($name)));
    curl_setopt_array($curl, [
        CURLOPT_RETURNTRANSFER => false,
        CURLOPT_CONNECTTIMEOUT => 3,
        CURLOPT_TIMEOUT => 0,
        CURLOPT_WRITEFUNCTION => static function ($handle, string $data): int {
            echo $data;
            return strlen($data);
        },
    ]);
    $ok = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    curl_close($curl);
    if ($ok === false || $status < 200 || $status >= 300) {
        error_log('Helenatrix backup download failed with API status ' . $status);
    }
    exit;
}

if ($method === 'GET' && $action === 'list') {
    $backups = callBackupApi('backups');
    $configuration = callBackupApi('config');
    if ($configuration['status'] < 200 || $configuration['status'] >= 300) {
        http_response_code($configuration['status']);
        header('Content-Type: application/json; charset=utf-8');
        header('Cache-Control: no-store');
        echo $configuration['body'] !== '' ? $configuration['body'] : json_encode(['error' => 'configuration API unavailable']);
        exit;
    }
    $response = $backups['body'];
    if ($backups['status'] >= 200 && $backups['status'] < 300 && $configuration['status'] >= 200 && $configuration['status'] < 300) {
        $payload = json_decode($response, true);
        $settings = json_decode($configuration['body'], true);
        if (is_array($payload) && is_array($settings)) {
            $payload['rehearsalEnabled'] = (bool) ($settings['backupRehearsalEnabled'] ?? false);
            $payload['encryptionEnabled'] = (bool) ($settings['backupEncryptionEnabled'] ?? true);
            $response = (string) json_encode($payload, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
        }
    }
    http_response_code($backups['status']);
    header('Content-Type: application/json; charset=utf-8');
    header('Cache-Control: no-store');
    echo $response !== '' ? $response : json_encode(['error' => 'backup API unavailable']);
    exit;
}

if ($method === 'POST' && $action === 'rehearsal-setting') {
    requireApiCsrf();
    $input = json_decode((string) file_get_contents('php://input'), true);
    if (!is_array($input) || !array_key_exists('enabled', $input) || !is_bool($input['enabled'])) {
        http_response_code(400);
        header('Content-Type: application/json; charset=utf-8');
        exit(json_encode(['error' => 'invalid backup test setting']));
    }
    $current = callBackupApi('config');
    $configuration = json_decode($current['body'], true);
    if ($current['status'] < 200 || $current['status'] >= 300 || !is_array($configuration)) {
        http_response_code($current['status']);
        header('Content-Type: application/json; charset=utf-8');
        exit($current['body'] !== '' ? $current['body'] : json_encode(['error' => 'configuration API unavailable']));
    }
    $configuration['backupRehearsalEnabled'] = $input['enabled'];
    $result = callBackupApi('config', 'PUT', (string) json_encode($configuration, JSON_UNESCAPED_SLASHES));
    if ($result['status'] >= 200 && $result['status'] < 300) {
        audit('backup.rehearsal-setting', $input['enabled'] ? 'enabled' : 'disabled');
    }
    http_response_code($result['status']);
    header('Content-Type: application/json; charset=utf-8');
    echo $result['body'] !== '' ? $result['body'] : json_encode(['error' => 'configuration API unavailable']);
    exit;
}

if ($method === 'POST' && $action === 'encryption-setting') {
    requireApiCsrf();
    $input = json_decode((string) file_get_contents('php://input'), true);
    if (!is_array($input) || !array_key_exists('enabled', $input) || !is_bool($input['enabled'])) {
        http_response_code(400);
        header('Content-Type: application/json; charset=utf-8');
        exit(json_encode(['error' => 'invalid backup encryption setting']));
    }
    $current = callBackupApi('config');
    $configuration = json_decode($current['body'], true);
    if ($current['status'] < 200 || $current['status'] >= 300 || !is_array($configuration)) {
        http_response_code($current['status']);
        header('Content-Type: application/json; charset=utf-8');
        exit($current['body'] !== '' ? $current['body'] : json_encode(['error' => 'configuration API unavailable']));
    }
    $configuration['backupEncryptionEnabled'] = $input['enabled'];
    $result = callBackupApi('config', 'PUT', (string) json_encode($configuration, JSON_UNESCAPED_SLASHES));
    if ($result['status'] >= 200 && $result['status'] < 300) {
        audit('backup.encryption-setting', $input['enabled'] ? 'enabled' : 'disabled');
    }
    http_response_code($result['status']);
    header('Content-Type: application/json; charset=utf-8');
    echo $result['body'] !== '' ? $result['body'] : json_encode(['error' => 'configuration API unavailable']);
    exit;
}

if ($method === 'POST' && $action === 'run') {
    requireApiCsrf();
    $body = (string) file_get_contents('php://input');
    if (strlen($body) > 16384) {
        http_response_code(413);
        exit(json_encode(['error' => 'request too large']));
    }
    $input = json_decode($body, true);
    $operation = is_array($input) ? (string) ($input['action'] ?? '') : '';
    $name = is_array($input) ? (string) ($input['name'] ?? '') : '';
    if (!in_array($operation, ['create', 'verify', 'restore'], true)) {
        http_response_code(400);
        exit(json_encode(['error' => 'invalid backup action']));
    }
    $payload = json_encode(['action' => $operation, 'name' => $name], JSON_UNESCAPED_SLASHES);
    $curl = curl_init(helenatrixApiUrl('backups/actions'));
    curl_setopt_array($curl, [CURLOPT_CUSTOMREQUEST => 'POST', CURLOPT_RETURNTRANSFER => true, CURLOPT_CONNECTTIMEOUT => 3, CURLOPT_TIMEOUT => 15, CURLOPT_POSTFIELDS => $payload, CURLOPT_HTTPHEADER => ['Accept: application/json', 'Content-Type: application/json']]);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    curl_close($curl);
    if ($status >= 200 && $status < 300) {
        audit('backup.' . $operation, $name !== '' ? $name : 'appliance');
    }
    http_response_code($status ?: 502);
    header('Content-Type: application/json; charset=utf-8');
    echo is_string($response) ? $response : json_encode(['error' => 'backup API unavailable']);
    exit;
}

http_response_code(405);
header('Allow: GET, POST');
header('Content-Type: application/json; charset=utf-8');
echo json_encode(['error' => 'method not allowed']);
