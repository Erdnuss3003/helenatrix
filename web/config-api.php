<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
require_once __DIR__ . '/includes/config-backup.php';

function callConfigurationService(string $path, string $method, ?string $body = null, ?string $contentType = null, string $accept = 'application/json'): array
{
    $curl = curl_init(helenatrixApiUrl($path));
    $headers = ['Accept: ' . $accept];
    $options = [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_CONNECTTIMEOUT => 3,
        CURLOPT_TIMEOUT => 15,
    ];
    if ($body !== null) {
        $options[CURLOPT_POSTFIELDS] = $body;
        $headers[] = 'Content-Type: ' . ($contentType ?? 'application/octet-stream');
    }
    $options[CURLOPT_HTTPHEADER] = $headers;
    curl_setopt_array($curl, $options);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    $error = curl_error($curl);
    curl_close($curl);
    return ['body' => $response, 'status' => $status, 'error' => $error];
}

function emitConfigurationServiceResponse(array $result, string $contentType = 'application/json; charset=utf-8'): never
{
    if (!is_string($result['body']) || $result['status'] === 0) {
        http_response_code(502);
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['error' => 'TFTP configuration API unavailable', 'detail' => $result['error']]);
        exit;
    }
    http_response_code((int) $result['status']);
    header('Content-Type: ' . $contentType);
    echo $result['body'];
    exit;
}

header('X-Content-Type-Options: nosniff');
header('Content-Type: application/json; charset=utf-8');
$user = currentUser();
if ($user === null) {
    http_response_code(401);
    echo json_encode(['error' => 'authentication required']);
    exit;
}
if ($user['system_role'] !== 'system_admin') {
    http_response_code(403);
    echo json_encode(['error' => 'administrator permission required']);
    exit;
}

$method = $_SERVER['REQUEST_METHOD'];
$action = (string) ($_GET['action'] ?? 'config');
$serviceActions = ['start', 'stop', 'restart', 'syslog-test', 'sftp-key', 'sftp-host-key-discover', 'sftp-test', 'mounted-backup-test', 'backup-export', 'backup-import'];
if (in_array($action, $serviceActions, true)) {
    $allowed = ['POST'];
} elseif ($action === 'status') {
    $allowed = ['GET'];
} else {
    $action = 'config';
    $allowed = ['GET', 'PUT'];
}
if (!in_array($method, $allowed, true)) {
    http_response_code(405);
    header('Allow: ' . implode(', ', $allowed));
    echo json_encode(['error' => 'method not allowed']);
    exit;
}
if ($method !== 'GET') {
    requireApiCsrf();
}

if ($action === 'backup-export') {
    $payload = json_encode([
        'interfaceLanguage' => currentLanguage(),
        'users' => configurationBackupUsers(),
		'includeIdentity' => ($_GET['includeIdentity'] ?? '') === '1',
    ], JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
    if (!is_string($payload)) {
        http_response_code(500);
        echo json_encode(['error' => 'could not encode backup users']);
        exit;
    }
    $result = callConfigurationService('config/backup', 'POST', $payload, 'application/json', 'application/yaml');
    if (is_string($result['body']) && $result['status'] >= 200 && $result['status'] < 300) {
        audit('config.backup-export', 'configuration', ['users' => userCount()]);
        header('Content-Disposition: attachment; filename="helenatrix-backup-' . gmdate('Ymd-His') . '.yaml"');
        header('Cache-Control: no-store, max-age=0');
        header('Pragma: no-cache');
    }
    emitConfigurationServiceResponse($result, $result['status'] >= 200 && $result['status'] < 300 ? 'application/yaml; charset=utf-8' : 'application/json; charset=utf-8');
}

if ($action === 'backup-import') {
    $body = (string) file_get_contents('php://input');
    if (strlen($body) > 262144) {
        http_response_code(413);
        echo json_encode(['error' => 'backup file is too large']);
        exit;
    }
    $inspection = callConfigurationService('config/inspect', 'POST', $body, 'application/yaml');
    if (!is_string($inspection['body']) || $inspection['status'] < 200 || $inspection['status'] >= 300) {
        emitConfigurationServiceResponse($inspection);
    }
    $backup = json_decode($inspection['body'], true);
    try {
        if (!is_array($backup)) {
            throw new RuntimeException('Das Backup konnte nicht geprüft werden.');
        }
        $backupUsers = validatedBackupUsers($backup);
        $backupLanguage = validatedBackupLanguage($backup);
    } catch (RuntimeException $exception) {
        http_response_code(400);
        echo json_encode(['error' => $exception->getMessage()], JSON_UNESCAPED_UNICODE);
        exit;
    }

    $database = db();
    try {
        if ($backupUsers !== null) {
            $database->beginTransaction();
            stageBackupUsers($database, $backupUsers);
        }
        $result = callConfigurationService('config/restore', 'POST', $body, 'application/yaml');
        if (!is_string($result['body']) || $result['status'] < 200 || $result['status'] >= 300) {
            if ($database->inTransaction()) {
                $database->rollBack();
            }
            emitConfigurationServiceResponse($result);
        }
        if ($database->inTransaction()) {
            $database->commit();
        }
    } catch (Throwable $exception) {
        if ($database->inTransaction()) {
            $database->rollBack();
        }
        http_response_code(500);
        echo json_encode(['error' => 'Benutzer konnten nicht wiederhergestellt werden.'], JSON_UNESCAPED_UNICODE);
        exit;
    }
    synchronizeBackupSession((string) $user['username']);
    if ($backupLanguage !== null) {
        setCurrentLanguage($backupLanguage);
        header('X-TFTP-Interface-Language: ' . $backupLanguage);
    }
    $details = json_decode($result['body'], true);
    audit('config.backup-import', 'configuration', [
        'format_version' => (int) ($backup['version'] ?? 0),
		'installation_identity_restored' => isset($backup['identity']),
        'users_restored' => $backupUsers === null ? 0 : count($backupUsers),
        'configuration' => is_array($details) ? $details : null,
    ]);
    emitConfigurationServiceResponse($result);
}

$apiPath = match ($action) {
    'syslog-test' => 'syslog/test',
    'sftp-key' => 'backups/sftp/key',
    'sftp-host-key-discover' => 'backups/sftp/discover-host-key',
    'sftp-test' => 'backups/sftp/test',
    'mounted-backup-test' => 'backups/mounted/test',
    default => $action,
};
$body = null;
$contentType = null;
if ($method === 'PUT') {
    $body = (string) file_get_contents('php://input');
    $contentType = 'application/json';
}
if ($action === 'sftp-key') {
    $body = (string) file_get_contents('php://input');
    if ($body === '' || strlen($body) > 65536) {
        http_response_code(400);
        exit(json_encode(['error' => 'invalid SFTP private key']));
    }
    $contentType = 'application/octet-stream';
}
if ($action === 'sftp-host-key-discover') {
    $body = (string) file_get_contents('php://input');
    if ($body === '' || strlen($body) > 8192) {
        http_response_code(400);
        exit(json_encode(['error' => 'invalid SFTP host key discovery request']));
    }
    $contentType = 'application/json';
}
$result = callConfigurationService($apiPath, $method, $body, $contentType);
if (is_string($result['body']) && $result['status'] >= 200 && $result['status'] < 300) {
    if ($method === 'PUT') {
        $details = json_decode($result['body'], true);
        audit('tftp.config-update', 'runtime', is_array($details) ? $details : null);
    }
    if (in_array($action, ['start', 'stop', 'restart'], true)) {
        audit('tftp.' . $action, 'listener');
    }
    if ($action === 'syslog-test') {
        audit('syslog.test', 'collector');
    }
    if ($action === 'sftp-key') audit('backup.sftp-key', 'private-key');
    if ($action === 'sftp-host-key-discover') audit('backup.sftp-host-key-discover', 'untrusted-host-key');
    if ($action === 'sftp-test') audit('backup.sftp-test', 'connection');
    if ($action === 'mounted-backup-test') audit('backup.mounted-test', 'storage');
}
emitConfigurationServiceResponse($result);
