<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/auth.php';
$user = requireApiPermission('system.configure');
header('Content-Type: application/json; charset=utf-8'); header('X-Content-Type-Options: nosniff');
$method = $_SERVER['REQUEST_METHOD']; if (!in_array($method, ['GET','PUT'], true)) { http_response_code(405); exit(json_encode(['error'=>'method not allowed'])); }
if ($method === 'PUT') { requireApiCsrf(); }
$body = $method === 'PUT' ? (string) file_get_contents('php://input') : null;
$curl = curl_init(helenatrixApiUrl('storages')); $headers=['Accept: application/json']; if ($body !== null) {$headers[]='Content-Type: application/json';}
curl_setopt_array($curl,[CURLOPT_CUSTOMREQUEST=>$method,CURLOPT_RETURNTRANSFER=>true,CURLOPT_CONNECTTIMEOUT=>3,CURLOPT_TIMEOUT=>30,CURLOPT_HTTPHEADER=>$headers]); if($body!==null){curl_setopt($curl,CURLOPT_POSTFIELDS,$body);} $response=curl_exec($curl);$status=(int)curl_getinfo($curl,CURLINFO_RESPONSE_CODE);$error=curl_error($curl);curl_close($curl);
if($response===false||$status===0){http_response_code(502);exit(json_encode(['error'=>'storage API unavailable','detail'=>$error]));} if($status>=200&&$status<300&&$method==='PUT'){audit('storage.configuration-update','storages');} http_response_code($status);echo $response;
