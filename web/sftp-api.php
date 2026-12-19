<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/auth.php';
header('X-Content-Type-Options: nosniff'); header('Content-Type: application/json; charset=utf-8');
$user=currentUser(); if($user===null){http_response_code(401);exit(json_encode(['error'=>'authentication required']));}
if(($user['system_role']??'')!=='system_admin'){http_response_code(403);exit(json_encode(['error'=>'administrator permission required']));}
$method=strtoupper((string)($_SERVER['REQUEST_METHOD']??'GET'));$action=(string)($_GET['action']??'config');
$routes=['config'=>['GET'=>'sftp/config','PUT'=>'sftp/config'],'status'=>['GET'=>'sftp/status'],'start'=>['POST'=>'sftp/start'],'stop'=>['POST'=>'sftp/stop'],'restart'=>['POST'=>'sftp/restart']];
if(!isset($routes[$action][$method])){http_response_code(isset($routes[$action])?405:404);exit(json_encode(['error'=>'unknown SFTP action']));}
if($method!=='GET')requireApiCsrf();$curl=curl_init(helenatrixApiUrl($routes[$action][$method]));$headers=['Accept: application/json'];$options=[CURLOPT_CUSTOMREQUEST=>$method,CURLOPT_RETURNTRANSFER=>true,CURLOPT_CONNECTTIMEOUT=>3,CURLOPT_TIMEOUT=>20];
if($method==='PUT'){$body=(string)file_get_contents('php://input');if(strlen($body)>16384){http_response_code(413);exit(json_encode(['error'=>'SFTP request is too large']));}$options[CURLOPT_POSTFIELDS]=$body;$headers[]='Content-Type: application/json';}
$options[CURLOPT_HTTPHEADER]=$headers;curl_setopt_array($curl,$options);$response=curl_exec($curl);$status=(int)curl_getinfo($curl,CURLINFO_RESPONSE_CODE);$error=curl_error($curl);curl_close($curl);
if(!is_string($response)||$status===0){http_response_code(502);exit(json_encode(['error'=>'SFTP management API unavailable','detail'=>$error]));}http_response_code($status);if($status>=200&&$status<300&&$method!=='GET')audit('sftp.'.$action,'service');echo $response;
