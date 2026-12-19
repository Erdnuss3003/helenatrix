<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';

$user = currentUser();
if ($user === null) {
    http_response_code(401);
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => 'authentication required']);
    exit;
}
if ($_SERVER['REQUEST_METHOD'] !== 'GET') {
    http_response_code(405);
    header('Allow: GET');
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => 'method not allowed']);
    exit;
}

$resource = ltrim((string) ($_GET['resource'] ?? ''), '/');
$allowed = [
    'status' => 'status',
    'metrics' => 'metrics',
    'backup-status' => 'backup-status',
    'transfers' => 'transfers',
    'transfers/active' => 'transfers/active',
    'operations/status' => 'operations/status',
    'files' => 'files',
	'storages' => 'storages',
];
if (!isset($allowed[$resource])) {
    http_response_code(404);
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => 'unknown API resource']);
    exit;
}
if ($resource === 'files' && !hasPermission($user, 'files.read')) {
    http_response_code(403);
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => 'permission denied']);
    exit;
}

$target = helenatrixApiUrl($allowed[$resource]);
if ($resource === 'files' && isset($_GET['storage'])) { $target .= '?storage=' . rawurlencode((string) $_GET['storage']); }
$curl = curl_init($target);
curl_setopt_array($curl, [
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_CONNECTTIMEOUT => 3,
    CURLOPT_TIMEOUT => 15,
    CURLOPT_HTTPHEADER => ['Accept: application/json'],
]);
$response = curl_exec($curl);
$status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
$contentType = (string) curl_getinfo($curl, CURLINFO_CONTENT_TYPE);
$error = curl_error($curl);
curl_close($curl);

header('Content-Type: ' . ($contentType !== '' ? $contentType : 'application/json; charset=utf-8'));
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');
if ($response === false || $status === 0) {
    http_response_code(502);
    echo json_encode(['error' => 'local TFTP API unavailable', 'detail' => $error]);
    exit;
}
http_response_code($status);
echo $response;
