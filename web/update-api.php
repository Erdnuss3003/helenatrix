<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';

header('Content-Type: application/json; charset=utf-8');
header('X-Content-Type-Options: nosniff');
$user = requireApiLogin();
if ($user['system_role'] !== 'system_admin') {
    http_response_code(403);
    echo json_encode(['error' => 'administrator permission required']);
    exit;
}
if (!in_array($_SERVER['REQUEST_METHOD'], ['GET', 'POST'], true)) {
    http_response_code(405);
    header('Allow: GET, POST');
    echo json_encode(['error' => 'method not allowed']);
    exit;
}

if ($_SERVER['REQUEST_METHOD'] === 'POST' && !verifyCsrfToken($_SERVER['HTTP_X_CSRF_TOKEN'] ?? null)) {
    http_response_code(403);
    echo json_encode(['error' => 'invalid csrf token']);
    exit;
}

$action = (string) ($_GET['action'] ?? '');
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $target = $action === 'install' ? 'update/install' : 'update/stage';
} else {
    $target = $action === 'install-status' ? 'update/install' : 'update';
}
$curl = curl_init(helenatrixApiUrl($target));
curl_setopt_array($curl, [
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_CONNECTTIMEOUT => 3,
	CURLOPT_TIMEOUT => $_SERVER['REQUEST_METHOD'] === 'POST' ? 1800 : 15,
	CURLOPT_CUSTOMREQUEST => $_SERVER['REQUEST_METHOD'],
    CURLOPT_HTTPHEADER => ['Accept: application/json'],
]);
$response = curl_exec($curl);
$status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
$error = curl_error($curl);
curl_close($curl);
if (!is_string($response) || $status === 0) {
    http_response_code(502);
    echo json_encode(['error' => 'update API unavailable', 'detail' => $error]);
    exit;
}
http_response_code($status);
echo $response;
