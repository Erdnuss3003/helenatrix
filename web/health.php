<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/config.php';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');

$checks = [
    'web' => ['status' => 'healthy'],
    'goApi' => ['status' => 'unhealthy'],
    'database' => ['status' => 'unhealthy'],
    'webConfigVolume' => ['status' => 'unhealthy'],
];

$curl = curl_init(helenatrixApiUrl('health'));
curl_setopt_array($curl, [
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_CONNECTTIMEOUT => 2,
    CURLOPT_TIMEOUT => 5,
    CURLOPT_HTTPHEADER => ['Accept: application/json'],
]);
$body = curl_exec($curl);
$goStatus = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
curl_close($curl);
if (is_string($body)) {
    $goHealth = json_decode($body, true);
    if (is_array($goHealth)) {
        $checks['goApi'] = [
            'status' => $goStatus === 200 ? 'healthy' : 'unhealthy',
            'components' => is_array($goHealth['checks'] ?? null) ? $goHealth['checks'] : [],
        ];
    }
}

try {
    $checks['database']['status'] = (int) db()->query('SELECT 1')->fetchColumn() === 1 ? 'healthy' : 'unhealthy';
} catch (Throwable) {
    $checks['database']['status'] = 'unhealthy';
}

$configPath = getenv('HELENATRIX_OIDC_CONFIG_PATH') ?: '/var/lib/helenatrix-web/oidc.json';
$configDirectory = dirname($configPath);
if (is_dir($configDirectory) && is_readable($configDirectory) && is_writable($configDirectory)) {
    $checks['webConfigVolume']['status'] = 'healthy';
}

$healthy = true;
foreach ($checks as $check) {
    if (($check['status'] ?? 'unhealthy') !== 'healthy') {
        $healthy = false;
        break;
    }
}

http_response_code($healthy ? 200 : 503);
echo json_encode([
    'status' => $healthy ? 'healthy' : 'unhealthy',
    'checkedAt' => gmdate(DATE_RFC3339),
    'checks' => $checks,
], JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
