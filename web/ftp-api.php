<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/auth.php';
header('X-Content-Type-Options: nosniff');
header('Content-Type: application/json; charset=utf-8');
$user = currentUser();
if ($user === null) { http_response_code(401); exit(json_encode(['error' => 'authentication required'])); }
if (($user['system_role'] ?? '') !== 'system_admin') { http_response_code(403); exit(json_encode(['error' => 'administrator permission required'])); }

$method = strtoupper((string) ($_SERVER['REQUEST_METHOD'] ?? 'GET'));
$action = (string) ($_GET['action'] ?? 'config');
$routes = [
    'config' => ['GET' => 'ftp/config', 'PUT' => 'ftp/config'],
    'status' => ['GET' => 'ftp/status'],
    'users' => ['GET' => 'ftp/users', 'POST' => 'ftp/users', 'DELETE' => 'ftp/users'],
    'start' => ['POST' => 'ftp/start'], 'stop' => ['POST' => 'ftp/stop'], 'restart' => ['POST' => 'ftp/restart'],
    'certificate' => ['GET' => 'ftp/certificate'],
    'certificate-generate' => ['POST' => 'ftp/certificate/generate'],
    'certificate-import' => ['POST' => 'ftp/certificate/import'],
];
if (!isset($routes[$action][$method])) { http_response_code(isset($routes[$action]) ? 405 : 404); exit(json_encode(['error' => isset($routes[$action]) ? 'method not allowed' : 'unknown FTP action'])); }
if ($method !== 'GET') requireApiCsrf();
$path = $routes[$action][$method];
if ($action === 'users' && $method === 'DELETE') {
    $username = trim((string) ($_GET['username'] ?? ''));
    if ($username === '') { http_response_code(400); exit(json_encode(['error' => 'FTP username is required'])); }
    $path .= '?username=' . rawurlencode($username);
}
$curl = curl_init(helenatrixApiUrl($path));
$headers = ['Accept: application/json'];
$options = [CURLOPT_CUSTOMREQUEST => $method, CURLOPT_RETURNTRANSFER => true, CURLOPT_CONNECTTIMEOUT => 3, CURLOPT_TIMEOUT => 20];
if (in_array($method, ['PUT', 'POST'], true) && in_array($action, ['config', 'users', 'certificate-generate', 'certificate-import'], true)) {
    $body = (string) file_get_contents('php://input');
    $maximum = $action === 'certificate-import' ? 3145728 : 32768;
    if (strlen($body) > $maximum) { http_response_code(413); exit(json_encode(['error' => 'FTP request is too large'])); }
    $options[CURLOPT_POSTFIELDS] = $body; $headers[] = 'Content-Type: application/json';
}
$options[CURLOPT_HTTPHEADER] = $headers; curl_setopt_array($curl, $options);
$response = curl_exec($curl); $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE); $error = curl_error($curl); curl_close($curl);
if (!is_string($response) || $status === 0) { http_response_code(502); exit(json_encode(['error' => 'FTP management API unavailable', 'detail' => $error])); }
http_response_code($status);
if ($status >= 200 && $status < 300 && $method !== 'GET') audit('ftp.' . $action, $action === 'users' ? (string) ($_GET['username'] ?? 'account') : 'service');
echo $response;
