<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/auth.php';
$user = requireSystemAdmin();
$action = (string)($_GET['action'] ?? 'preview');
if (!in_array($action, ['preview', 'download'], true)) { http_response_code(404); exit; }
$case = preg_replace('/[^A-Za-z0-9_-]/', '', (string)($_GET['case'] ?? ''));
$path = $action === 'preview' ? 'support/preview' : 'support/bundle' . ($case !== '' ? '?case=' . rawurlencode($case) : '');
$curl = curl_init(helenatrixApiUrl($path));
curl_setopt_array($curl, [CURLOPT_RETURNTRANSFER => true, CURLOPT_CONNECTTIMEOUT => 3, CURLOPT_TIMEOUT => 30, CURLOPT_HTTPHEADER => ['Accept: application/json, application/gzip']]);
$body = curl_exec($curl); $status = (int)curl_getinfo($curl, CURLINFO_RESPONSE_CODE); $type = (string)curl_getinfo($curl, CURLINFO_CONTENT_TYPE); curl_close($curl);
http_response_code($status ?: 502);
if ($action === 'download' && $status === 200) {
    header('Content-Type: application/gzip');
    header('Content-Disposition: attachment; filename="helenatrix-support-' . ($case ?: gmdate('Ymd-His')) . '.tar.gz"');
    header('Cache-Control: no-store');
    audit('support.bundle-download', $case ?: 'generated');
} else { header('Content-Type: ' . ($type ?: 'application/json') . '; charset=utf-8'); }
echo is_string($body) ? $body : json_encode(['error' => 'support API unavailable']);
