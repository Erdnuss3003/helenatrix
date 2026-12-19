<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
$fileUser = requireApiPermission('files.read');

$apiBase = helenatrixApiUrl('files');
$storage = preg_replace('/[^a-z0-9-]/', '', strtolower((string) ($_GET['storage'] ?? '')));
$storageQuery = $storage !== '' ? '&storage=' . rawurlencode($storage) : '';

$action = (string) ($_GET['action'] ?? '');

if ($action === 'download' && $_SERVER['REQUEST_METHOD'] === 'GET') {
    $path = (string) ($_GET['path'] ?? '');
    if ($path === '') {
        http_response_code(400);
        exit('Missing path');
    }
    $url = $apiBase . '/download?path=' . rawurlencode($path) . $storageQuery;
    $probe = curl_init($url);
    curl_setopt_array($probe, [CURLOPT_NOBODY => true, CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 15]);
    curl_exec($probe);
    $status = (int) curl_getinfo($probe, CURLINFO_RESPONSE_CODE);
    $length = (int) curl_getinfo($probe, CURLINFO_CONTENT_LENGTH_DOWNLOAD);
    curl_close($probe);
    if ($status !== 200) {
        http_response_code($status ?: 502);
        exit('Download unavailable');
    }
	 audit('file.download', $path);

    header('Content-Type: application/octet-stream');
    header('Content-Disposition: attachment; filename="' . addcslashes(basename($path), '"\\') . '"');
    if ($length >= 0) {
        header('Content-Length: ' . $length);
    }
    header('X-Content-Type-Options: nosniff');
    $curl = curl_init($url);
    curl_setopt_array($curl, [
        CURLOPT_WRITEFUNCTION => static function ($handle, string $data): int {
            echo $data;
            return strlen($data);
        },
        CURLOPT_TIMEOUT => 0,
    ]);
    curl_exec($curl);
    curl_close($curl);
    exit;
}

header('Content-Type: application/json; charset=utf-8');
header('X-Content-Type-Options: nosniff');
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    http_response_code(405);
    echo json_encode(['error' => 'method not allowed']);
    exit;
}
$requiredPermission = $action === 'delete' ? 'files.delete' : 'files.write';
if (!hasPermission($fileUser, $requiredPermission)) {
    http_response_code(403);
    echo json_encode(['error' => 'permission denied']);
    exit;
}
requireApiCsrf();

$payload = json_decode((string) file_get_contents('php://input'), true);
if (!is_array($payload) || !isset($payload['path'])) {
    http_response_code(400);
    echo json_encode(['error' => 'invalid request']);
    exit;
}

if ($action === 'delete') {
    $url = $apiBase . '?path=' . rawurlencode((string) $payload['path']) . $storageQuery;
    proxyRequest($url, 'DELETE', null, 'file.delete', (string) $payload['path']);
}

if ($action === 'rename' && isset($payload['newName'])) {
    proxyRequest($apiBase . ($storage !== '' ? '?storage=' . rawurlencode($storage) : ''), 'PATCH', json_encode([
        'path' => (string) $payload['path'],
        'newName' => (string) $payload['newName'],
    ], JSON_UNESCAPED_SLASHES), 'file.rename', (string) $payload['path']);
}

http_response_code(400);
echo json_encode(['error' => 'unknown action']);

function proxyRequest(string $url, string $method, ?string $body = null, ?string $auditAction = null, ?string $auditTarget = null): never
{
    $curl = curl_init($url);
    $options = [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_CONNECTTIMEOUT => 3,
        CURLOPT_TIMEOUT => 30,
        CURLOPT_HTTPHEADER => ['Accept: application/json'],
    ];
    if ($body !== null) {
        $options[CURLOPT_POSTFIELDS] = $body;
        $options[CURLOPT_HTTPHEADER][] = 'Content-Type: application/json';
    }
    curl_setopt_array($curl, $options);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    $error = curl_error($curl);
    curl_close($curl);
    if ($response === false || $status === 0) {
        http_response_code(502);
        echo json_encode(['error' => 'file API unavailable', 'detail' => $error]);
        exit;
    }
	if ($status >= 200 && $status < 300 && $auditAction !== null) {
		audit($auditAction, $auditTarget);
	}
    http_response_code($status);
    echo $response;
    exit;
}
