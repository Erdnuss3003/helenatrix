<?php
declare(strict_types=1);

require_once dirname(__DIR__, 2) . '/includes/customer-api.php';

$route = trim((string) ($_GET['_route'] ?? ''), '/');
$method = strtoupper((string) ($_SERVER['REQUEST_METHOD'] ?? 'GET'));
$parameters = $_GET;
unset($parameters['_route']);
if ($route === 'files/content' && $method === 'GET') {
    $identity = requireCustomerApiScope('files:read');
    $path = (string)($parameters['path'] ?? '');
    if ($path === '') customerApiError(400, 'invalid_path', 'The path parameter is required.');
    $upstream = 'files/download?path='.rawurlencode($path);
    if (isset($parameters['storage'])) $upstream .= '&storage='.rawurlencode((string)$parameters['storage']);
    customerApiDownload($upstream, $identity, basename($path));
}
if ($route === 'files' && $method === 'POST') {
    $identity = requireCustomerApiScope('files:write');
    $upstream = 'files'.(isset($parameters['storage']) ? '?storage='.rawurlencode((string)$parameters['storage']) : '');
    customerApiUpload($upstream, $identity);
}
if ($route === 'users' && in_array($method,['GET','POST'],true)) {
    $identity=requireCustomerApiScope($method==='GET'?'users:read':'users:write');
    customerApiUsers($method,null,$identity);
}
if (preg_match('#^users/([1-9][0-9]*)$#D',$route,$match) && in_array($method,['PATCH','DELETE'],true)) {
    $identity=requireCustomerApiScope($method==='DELETE'?'users:delete':'users:write');
    customerApiUsers($method,(int)$match[1],$identity);
}
if ($route==='backups/actions' && $method==='POST') {
    $body=(string)file_get_contents('php://input');
    $payload=json_decode($body,true);
    $scope=is_array($payload)&&($payload['action']??'')==='restore'?'backups:restore':'backups:write';
    $identity=requireCustomerApiScope($scope);
    if ($scope === 'backups:restore') customerApiRequireCriticalRequest($identity, 'restore-backup');
    customerApiProxy('backups/actions','POST',$body,$identity);
}
if ($route==='backups/content' && $method==='GET') {
    $identity=requireCustomerApiScope('backups:read');
    $name=(string)($parameters['name']??'');
    if(!preg_match('/^(?:helenatrix|tftp-helenatrix)-[0-9]{8}-[0-9]{6}\.tar\.gz(?:\.enc)?$/D',$name))customerApiError(400,'invalid_backup_name','The backup name is invalid.');
    customerApiDownload('backups/download?name='.rawurlencode($name),$identity,$name);
}
if ($route==='support/bundle' && $method==='GET') {
    $identity=requireCustomerApiScope('support:read');
    $case=preg_replace('/[^A-Za-z0-9_-]/','',(string)($parameters['case']??''));
    customerApiDownload('support/bundle'.($case!==''?'?case='.rawurlencode($case):''),$identity,'helenatrix-support-'.($case?:gmdate('Ymd-His')).'.tar.gz');
}
if ($route==='sso/configuration' && in_array($method,['GET','PUT'],true)) {
    $identity=requireCustomerApiScope($method==='GET'?'config:read':'security:write');customerApiSSO($method,$identity);
}
if ($route==='sso/test' && $method==='POST') {
    $identity=requireCustomerApiScope('security:write');customerApiSSO($method,$identity);
}
$routes = [
    'GET system/status' => ['system:read', 'status'],
    'GET system/metrics' => ['system:read', 'metrics'],
    'GET transfers' => ['transfers:read', 'transfers'],
    'GET transfers/active' => ['transfers:read', 'transfers/active'],
    'GET storages' => ['storages:read', 'storages'],
    'PUT storages' => ['storages:write', 'storages'],
    'GET files' => ['files:read', 'files'],
    'PATCH files' => ['files:write', 'files'],
    'DELETE files' => ['files:delete', 'files'],
    'GET configuration' => ['config:read', 'config'],
    'PUT configuration' => ['config:write', 'config'],
    'GET audit' => ['audit:read', 'audit'],
    'GET support/preview' => ['support:read', 'support/preview'],
    'POST syslog/test' => ['config:write', 'syslog/test'],
    'GET backup-status' => ['backups:read', 'backup-status'],
    'GET updates' => ['updates:read', 'update'],
    'POST updates/stage' => ['updates:write', 'update/stage'],
    'POST updates/install' => ['updates:install', 'update/install'],
    'GET updates/install' => ['updates:read', 'update/install'],
    'GET backups' => ['backups:read', 'backups'],
    'GET backups/operation' => ['backups:read', 'backups/operation'],
    'POST backups/sftp/test' => ['backups:write', 'backups/sftp/test'],
    'POST backups/sftp/upload' => ['backups:write', 'backups/sftp/upload'],
    'POST backups/mounted/test' => ['backups:write', 'backups/mounted/test'],
    'POST backups/mounted/upload' => ['backups:write', 'backups/mounted/upload'],
    'GET configuration/backup' => ['config:read', 'config/backup'],
    'POST configuration/backup' => ['config:read', 'config/backup'],
    'POST configuration/inspect' => ['config:read', 'config/inspect'],
    'POST configuration/restore' => ['backups:restore', 'config/restore'],
    'GET services/ftp/configuration' => ['config:read', 'ftp/config'],
    'PUT services/ftp/configuration' => ['config:write', 'ftp/config'],
    'GET services/ftp/users' => ['users:read', 'ftp/users'],
    'POST services/ftp/users' => ['users:write', 'ftp/users'],
    'DELETE services/ftp/users' => ['users:delete', 'ftp/users'],
    'GET services/ftp/certificate' => ['config:read', 'ftp/certificate'],
    'POST services/ftp/certificate/generate' => ['config:write', 'ftp/certificate/generate'],
    'POST services/ftp/certificate/import' => ['config:write', 'ftp/certificate/import'],
    'GET services/sftp/configuration' => ['config:read', 'sftp/config'],
    'PUT services/sftp/configuration' => ['config:write', 'sftp/config'],
    'GET services/ftp/status' => ['system:read', 'ftp/status'],
    'GET services/sftp/status' => ['system:read', 'sftp/status'],
    'POST services/tftp/start' => ['services:control', 'start'],
    'POST services/tftp/stop' => ['services:control', 'stop'],
    'POST services/tftp/restart' => ['services:control', 'restart'],
    'POST services/ftp/start' => ['services:control', 'ftp/start'],
    'POST services/ftp/stop' => ['services:control', 'ftp/stop'],
    'POST services/ftp/restart' => ['services:control', 'ftp/restart'],
    'POST services/sftp/start' => ['services:control', 'sftp/start'],
    'POST services/sftp/stop' => ['services:control', 'sftp/stop'],
    'POST services/sftp/restart' => ['services:control', 'sftp/restart'],
];

$key = $method . ' ' . $route;
if (!isset($routes[$key])) customerApiError(404, 'not_found', 'The requested API resource does not exist.');
[$scope, $upstream] = $routes[$key];
$identity = requireCustomerApiScope($scope);
if ($key === 'POST updates/install') customerApiRequireCriticalRequest($identity, 'install-update');
if ($key === 'POST configuration/restore') customerApiRequireCriticalRequest($identity, 'restore-configuration');
if ($parameters !== []) $upstream .= '?' . http_build_query($parameters, '', '&', PHP_QUERY_RFC3986);
$contentLength=(int)($_SERVER['CONTENT_LENGTH']??0);
if($contentLength>4*1024*1024)customerApiError(413,'request_too_large','The request body exceeds the 4 MiB management limit.');
$body = in_array($method, ['POST', 'PUT', 'PATCH'], true) ? (string) file_get_contents('php://input') : null;
customerApiProxy($upstream, $method, $body, $identity);
