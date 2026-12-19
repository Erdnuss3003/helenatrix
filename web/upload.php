<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
requireApiPermission('files.write');
requireApiCsrf();

header('Content-Type: application/json; charset=utf-8');
header('X-Content-Type-Options: nosniff');

if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    http_response_code(405);
    header('Allow: POST');
    echo json_encode(['error' => 'method not allowed']);
    exit;
}

if (!isset($_FILES['file'])) {
    http_response_code(413);
    echo json_encode(['error' => 'upload missing or request too large']);
    exit;
}

$file = $_FILES['file'];
if (!is_array($file) || $file['error'] !== UPLOAD_ERR_OK || !is_uploaded_file($file['tmp_name'])) {
    http_response_code(400);
    echo json_encode(['error' => 'browser upload failed']);
    exit;
}

$storage = preg_replace('/[^a-z0-9-]/', '', strtolower((string) ($_GET['storage'] ?? '')));
$target = helenatrixApiUrl('files') . ($storage !== '' ? '?storage=' . rawurlencode($storage) : '');
$curl = curl_init($target);
$upload = new CURLFile(
    $file['tmp_name'],
    $file['type'] ?: 'application/octet-stream',
    basename((string) $file['name'])
);
curl_setopt_array($curl, [
    CURLOPT_POST => true,
    CURLOPT_POSTFIELDS => ['file' => $upload],
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_CONNECTTIMEOUT => 3,
    CURLOPT_TIMEOUT => 0,
    CURLOPT_HTTPHEADER => ['Accept: application/json'],
]);

$response = curl_exec($curl);
$status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
$error = curl_error($curl);
curl_close($curl);

if ($response === false || $status === 0) {
    http_response_code(502);
    echo json_encode(['error' => 'TFTP upload API unavailable', 'detail' => $error]);
    exit;
}

if ($status >= 200 && $status < 300) {
    audit('file.upload', basename((string) $file['name']), ['size' => (int) $file['size']]);
}

http_response_code($status);
echo $response;
