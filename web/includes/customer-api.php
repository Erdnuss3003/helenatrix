<?php
declare(strict_types=1);

require_once __DIR__ . '/config.php';

const CUSTOMER_API_SCOPES = [
    'system:read', 'transfers:read', 'files:read', 'files:write', 'files:delete',
    'storages:read', 'storages:write', 'config:read', 'config:write',
    'services:control', 'users:read', 'users:write', 'backups:read',
    'backups:write', 'backups:restore', 'updates:read', 'updates:write', 'updates:install', 'audit:read',
    'users:delete', 'security:write', 'support:read',
];

function ensureApiTokenSchema(): void
{
    // The container entrypoint applies versioned database migrations before the web server starts.
}

function createCustomerApiToken(int $userId, string $name, array $scopes, ?string $expiresAt): array
{
    ensureApiTokenSchema();
    $name = trim($name);
    if ($name === '' || strlen($name) > 120) throw new InvalidArgumentException('Ungültiger Tokenname.');
    $scopes = array_values(array_unique(array_map('strval', $scopes)));
    if ($scopes === [] || array_diff($scopes, CUSTOMER_API_SCOPES) !== []) throw new InvalidArgumentException('Ungültige API-Berechtigungen.');
    $expiry = null;
    if ($expiresAt !== null && trim($expiresAt) !== '') {
        $timestamp = strtotime($expiresAt);
        if ($timestamp === false || $timestamp <= time()) throw new InvalidArgumentException('Das Ablaufdatum muss in der Zukunft liegen.');
        $expiry = gmdate('Y-m-d H:i:s', $timestamp);
    }
    $secret = rtrim(strtr(base64_encode(random_bytes(32)), '+/', '-_'), '=');
    $plain = 'htx_pat_' . $secret;
    $statement = db()->prepare('INSERT INTO api_tokens (user_id,name,token_prefix,token_hash,scopes_json,expires_at) VALUES (?,?,?,?,?,?)');
    $statement->execute([$userId, $name, substr($plain, 0, 16), hash('sha256', $plain), json_encode($scopes), $expiry]);
    return ['id' => (int) db()->lastInsertId(), 'token' => $plain];
}

function customerApiBearerToken(): ?string
{
    $header = (string) ($_SERVER['HTTP_AUTHORIZATION'] ?? '');
    if (!preg_match('/^Bearer\s+(htx_pat_[A-Za-z0-9_-]{43})$/D', $header, $match)) return null;
    return $match[1];
}

function requireCustomerApiScope(string $scope): array
{
    ensureApiTokenSchema();
    $plain = customerApiBearerToken();
    if ($plain === null) customerApiError(401, 'authentication_required', 'A valid bearer token is required.');
    $statement = db()->prepare("SELECT t.id,t.name,t.scopes_json,u.id user_id,u.username,u.system_role
        FROM api_tokens t JOIN users u ON u.id=t.user_id
        WHERE t.token_hash=? AND t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at>UTC_TIMESTAMP(6)) AND u.active=1 LIMIT 1");
    $statement->execute([hash('sha256', $plain)]);
    $identity = $statement->fetch();
    if (!is_array($identity)) customerApiError(401, 'invalid_token', 'The bearer token is invalid, expired or revoked.');
    $scopes = json_decode((string) $identity['scopes_json'], true);
    if (!is_array($scopes) || !in_array($scope, $scopes, true)) customerApiError(403, 'insufficient_scope', 'The token does not grant the required scope.', ['required_scope' => $scope]);
    $ordinaryUserScopes = ['system:read', 'transfers:read', 'files:read', 'files:write', 'storages:read'];
    if ($identity['system_role'] !== 'system_admin' && !in_array($scope, $ordinaryUserScopes, true)) customerApiError(403, 'owner_permission_denied', 'The token owner is not allowed to use this operation.');
    enforceCustomerApiRateLimit((int)$identity['id']);
    db()->prepare('UPDATE api_tokens SET last_used_at=UTC_TIMESTAMP(6),last_used_ip=? WHERE id=?')->execute([$_SERVER['REMOTE_ADDR'] ?? null, $identity['id']]);
    return $identity + ['scopes' => $scopes];
}

function enforceCustomerApiRateLimit(int $tokenId): void
{
    $database=db();
    $database->prepare("INSERT INTO api_token_rate_limits (token_id,window_started_at,request_count) VALUES (?,UTC_TIMESTAMP(6),1)
        ON DUPLICATE KEY UPDATE request_count=IF(window_started_at<UTC_TIMESTAMP(6)-INTERVAL 1 MINUTE,1,request_count+1),window_started_at=IF(window_started_at<UTC_TIMESTAMP(6)-INTERVAL 1 MINUTE,UTC_TIMESTAMP(6),window_started_at)")->execute([$tokenId]);
    $statement=$database->prepare('SELECT request_count FROM api_token_rate_limits WHERE token_id=?');$statement->execute([$tokenId]);
    if((int)$statement->fetchColumn()>600){header('Retry-After: 60');customerApiError(429,'rate_limit_exceeded','The token exceeded 600 requests per minute.');}
}

function customerApiError(int $status, string $code, string $message, array $extra = []): never
{
    http_response_code($status);
    header('Content-Type: application/json; charset=utf-8');
    header('Cache-Control: no-store');
    customerApiContractHeaders();
    if ($status === 401) header('WWW-Authenticate: Bearer realm="Helenatrix Customer API"');
    $requestId = customerApiRequestId();
    header('X-Request-ID: ' . $requestId);
    echo json_encode(['error' => (['code' => $code, 'message' => $message, 'request_id' => $requestId] + $extra)], JSON_UNESCAPED_SLASHES);
    exit;
}

function customerApiContractHeaders(): void
{
    header('X-Helenatrix-API-Version: 1');
    header('X-Content-Type-Options: nosniff');
}

function customerApiRequireConfirmation(string $operation): void
{
    $value = strtolower(trim((string) ($_SERVER['HTTP_X_HELENATRIX_CONFIRM'] ?? '')));
    if (!hash_equals($operation, $value)) {
        customerApiError(428, 'confirmation_required', 'This critical operation requires explicit confirmation.', [
            'confirmation_header' => 'X-Helenatrix-Confirm',
            'confirmation_value' => $operation,
        ]);
    }
}

function customerApiRequireIdempotency(array $identity, string $operation): void
{
    $key = trim((string) ($_SERVER['HTTP_IDEMPOTENCY_KEY'] ?? ''));
    if (!preg_match('/^[A-Za-z0-9._:-]{16,128}$/D', $key)) {
        customerApiError(428, 'idempotency_key_required', 'A valid Idempotency-Key header is required for this operation.');
    }
    try {
        db()->prepare('INSERT INTO api_idempotency_keys (token_id,idempotency_key,operation) VALUES (?,?,?)')
            ->execute([(int) $identity['id'], hash('sha256', $key), $operation]);
    } catch (PDOException $error) {
        if ($error->getCode() === '23000') {
            customerApiError(409, 'idempotency_replayed', 'This operation was already accepted and will not be executed again.');
        }
        throw $error;
    }
}

function customerApiRequireCriticalRequest(array $identity, string $operation): void
{
    customerApiRequireConfirmation($operation);
    customerApiRequireIdempotency($identity, $operation);
}

function customerApiRequestId(): string
{
    $candidate = (string) ($_SERVER['HTTP_X_REQUEST_ID'] ?? '');
    return preg_match('/^[A-Za-z0-9._-]{1,64}$/D', $candidate) ? $candidate : bin2hex(random_bytes(8));
}

function customerApiProxy(string $path, string $method, ?string $body, array $identity, string $requestContentType = 'application/json'): never
{
    $requestId = customerApiRequestId();
    $curl = curl_init(helenatrixApiUrl($path));
    $headers = ['Accept: application/json', 'X-Request-ID: ' . $requestId];
    if ($body !== null) $headers[] = 'Content-Type: ' . $requestContentType;
    curl_setopt_array($curl, [CURLOPT_CUSTOMREQUEST=>$method, CURLOPT_RETURNTRANSFER=>true, CURLOPT_CONNECTTIMEOUT=>3, CURLOPT_TIMEOUT=>60, CURLOPT_HTTPHEADER=>$headers]);
    if ($body !== null) curl_setopt($curl, CURLOPT_POSTFIELDS, $body);
    $response = curl_exec($curl); $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE); $responseContentType=(string)curl_getinfo($curl,CURLINFO_CONTENT_TYPE); curl_close($curl);
    if ($response === false || $status === 0) customerApiError(502, 'upstream_unavailable', 'The Helenatrix service is unavailable.');
    if ($status >= 200 && $status < 300) {
        customerApiAudit($identity, $method, $path, $status);
    }
    http_response_code($status); header('Content-Type: '.($responseContentType!==''?$responseContentType:'application/json; charset=utf-8')); header('Cache-Control: no-store'); header('X-Request-ID: ' . $requestId); customerApiContractHeaders(); echo $response; exit;
}

function customerApiUpload(string $path, array $identity): never
{
    if (!isset($_FILES['file']) || !is_array($_FILES['file']) || $_FILES['file']['error'] !== UPLOAD_ERR_OK || !is_uploaded_file($_FILES['file']['tmp_name'])) {
        customerApiError(400, 'invalid_upload', 'A valid multipart file field named file is required.');
    }
    $file = $_FILES['file'];
    $curl = curl_init(helenatrixApiUrl($path));
    curl_setopt_array($curl, [CURLOPT_POST=>true, CURLOPT_POSTFIELDS=>['file'=>new CURLFile($file['tmp_name'], $file['type'] ?: 'application/octet-stream', basename((string)$file['name']))], CURLOPT_RETURNTRANSFER=>true, CURLOPT_CONNECTTIMEOUT=>3, CURLOPT_TIMEOUT=>0, CURLOPT_HTTPHEADER=>['Accept: application/json', 'X-Request-ID: '.customerApiRequestId()]]);
    $response=curl_exec($curl); $status=(int)curl_getinfo($curl,CURLINFO_RESPONSE_CODE); curl_close($curl);
    if (!is_string($response) || $status===0) customerApiError(502,'upstream_unavailable','The Helenatrix service is unavailable.');
    if ($status>=200 && $status<300) customerApiAudit($identity,'post',$path,$status);
    http_response_code($status); header('Content-Type: application/json; charset=utf-8'); header('Cache-Control: no-store'); echo $response; exit;
}

function customerApiDownload(string $path, array $identity, string $filename): never
{
    $probe=curl_init(helenatrixApiUrl($path));
    curl_setopt_array($probe,[CURLOPT_NOBODY=>true,CURLOPT_RETURNTRANSFER=>true,CURLOPT_CONNECTTIMEOUT=>3,CURLOPT_TIMEOUT=>15]);
    curl_exec($probe); $status=(int)curl_getinfo($probe,CURLINFO_RESPONSE_CODE); $length=(int)curl_getinfo($probe,CURLINFO_CONTENT_LENGTH_DOWNLOAD); curl_close($probe);
    if ($status!==200) customerApiError($status ?: 502,'download_unavailable','The requested download is unavailable.');
    http_response_code(200); header('Content-Type: application/octet-stream'); header('Content-Disposition: attachment; filename="'.addcslashes(basename($filename),'"\\').'"'); header('Cache-Control: no-store'); header('X-Content-Type-Options: nosniff');
    if ($length>=0) header('Content-Length: '.$length);
    $curl=curl_init(helenatrixApiUrl($path)); curl_setopt_array($curl,[CURLOPT_WRITEFUNCTION=>static function($handle,string $data):int{echo $data;return strlen($data);},CURLOPT_CONNECTTIMEOUT=>3,CURLOPT_TIMEOUT=>0]);
    $ok=curl_exec($curl); curl_close($curl); if($ok!==false) customerApiAudit($identity,'get',$path,200); exit;
}

function customerApiAudit(array $identity, string $method, string $path, int $status): void
{
    $statement=db()->prepare('INSERT INTO audit_log (user_id,action,target,ip_address,details_json) VALUES (?,?,?,?,?)');
    $statement->execute([(int)$identity['user_id'],'customer-api.'.strtolower($method),$path,$_SERVER['REMOTE_ADDR']??null,json_encode(['token_id'=>(int)$identity['id'],'status'=>$status])]);
}

function customerApiJsonBody(int $maximum = 32768): array
{
    $body = (string)file_get_contents('php://input');
    if ($body === '' || strlen($body) > $maximum) customerApiError(400,'invalid_request','A non-empty JSON request body is required.');
    try { $payload=json_decode($body,true,32,JSON_THROW_ON_ERROR); } catch(JsonException) { customerApiError(400,'invalid_json','The JSON request body is invalid.'); }
    if (!is_array($payload)) customerApiError(400,'invalid_request','A JSON object is required.');
    return $payload;
}

function customerApiUsers(string $method, ?int $userId, array $identity): never
{
    if ($method==='GET' && $userId===null) {
        $rows=db()->query('SELECT id,username,display_name,system_role,active,last_login_at,created_at,updated_at FROM users ORDER BY username')->fetchAll();
        customerApiAudit($identity,'get','users',200); header('Content-Type: application/json; charset=utf-8'); header('Cache-Control: no-store'); echo json_encode(['users'=>$rows],JSON_UNESCAPED_SLASHES); exit;
    }
    $payload=$method==='DELETE' ? [] : customerApiJsonBody();
    if ($method==='POST' && $userId===null) {
        $username=trim((string)($payload['username']??'')); $displayName=trim((string)($payload['displayName']??'')); $password=(string)($payload['password']??''); $role=(string)($payload['systemRole']??'user');
        if(!preg_match('/^[a-zA-Z0-9._-]{3,100}$/D',$username)||$displayName===''||strlen($displayName)>150||strlen($password)<12||!in_array($role,['system_admin','user'],true)) customerApiError(422,'invalid_user','The supplied user data is invalid.');
        try{$statement=db()->prepare('INSERT INTO users (username,display_name,password_hash,system_role) VALUES (?,?,?,?)');$statement->execute([$username,$displayName,password_hash($password,PASSWORD_DEFAULT),$role]);}catch(PDOException $error){customerApiError($error->getCode()==='23000'?409:500,'user_create_failed',$error->getCode()==='23000'?'The username already exists.':'The user could not be created.');}
        $id=(int)db()->lastInsertId(); customerApiAudit($identity,'post','users/'.$id,201); http_response_code(201); header('Content-Type: application/json; charset=utf-8'); echo json_encode(['id'=>$id,'username'=>$username]); exit;
    }
    if ($userId===null || $userId<1) customerApiError(404,'user_not_found','The user does not exist.');
    $target=db()->prepare('SELECT id,system_role,active FROM users WHERE id=?');$target->execute([$userId]);$existing=$target->fetch();if(!is_array($existing))customerApiError(404,'user_not_found','The user does not exist.');
    if ($method==='PATCH') {
        $fields=[];$values=[];
        if(array_key_exists('displayName',$payload)){ $name=trim((string)$payload['displayName']);if($name===''||strlen($name)>150)customerApiError(422,'invalid_display_name','The display name is invalid.');$fields[]='display_name=?';$values[]=$name; }
        if(array_key_exists('systemRole',$payload)){ $role=(string)$payload['systemRole'];if(!in_array($role,['system_admin','user'],true))customerApiError(422,'invalid_role','The system role is invalid.');$fields[]='system_role=?';$values[]=$role; }
        if(array_key_exists('active',$payload)){ if(!is_bool($payload['active']))customerApiError(422,'invalid_active_state','The active field must be boolean.');$fields[]='active=?';$values[]=$payload['active']?1:0; }
        if(array_key_exists('password',$payload)){ $password=(string)$payload['password'];if(strlen($password)<12)customerApiError(422,'invalid_password','The password must contain at least 12 characters.');$fields[]='password_hash=?';$values[]=password_hash($password,PASSWORD_DEFAULT); }
        if($fields===[])customerApiError(422,'empty_update','No supported user field was supplied.');
        if($userId===(int)$identity['user_id'] && ((isset($payload['active'])&&!$payload['active'])||(($payload['systemRole']??'system_admin')!=='system_admin')))customerApiError(409,'self_lockout','The token owner cannot remove its own administrator access.');
        $values[]=$userId;db()->prepare('UPDATE users SET '.implode(',',$fields).' WHERE id=?')->execute($values);customerApiAudit($identity,'patch','users/'.$userId,200);header('Content-Type: application/json; charset=utf-8');echo json_encode(['updated'=>true,'id'=>$userId]);exit;
    }
    if ($method==='DELETE') {
        customerApiRequireCriticalRequest($identity, 'delete-user');
        if($userId===(int)$identity['user_id'])customerApiError(409,'self_delete','The token owner cannot delete itself.');
        if($existing['system_role']==='system_admin'&&(bool)$existing['active']&&(int)db()->query("SELECT COUNT(*) FROM users WHERE system_role='system_admin' AND active=1")->fetchColumn()<=1)customerApiError(409,'last_administrator','The last active administrator cannot be deleted.');
        customerApiAudit($identity,'delete','users/'.$userId,200);db()->prepare('DELETE FROM users WHERE id=?')->execute([$userId]);header('Content-Type: application/json; charset=utf-8');echo json_encode(['deleted'=>true,'id'=>$userId]);exit;
    }
    customerApiError(405,'method_not_allowed','The HTTP method is not supported.');
}


function customerApiSSO(string $method, array $identity): never
{
    require_once __DIR__ . '/oidc.php';
    try {
        if($method==='GET'){$result=oidcPublicConfiguration(oidcConfig());customerApiAudit($identity,'get','sso/configuration',200);header('Content-Type: application/json; charset=utf-8');header('Cache-Control: no-store');echo json_encode($result,JSON_UNESCAPED_SLASHES);exit;}
        $payload=customerApiJsonBody();$current=oidcConfig();
        $candidate=oidcValidateConfiguration([
            'enabled'=>$payload['enabled']??false,'issuer'=>$payload['issuer']??'','client_id'=>$payload['clientId']??'',
            'client_secret'=>($payload['clearClientSecret']??false)?'':(((string)($payload['clientSecret']??''))!==''?$payload['clientSecret']:$current['client_secret']),
            'label'=>$payload['label']??'Mit SSO anmelden','admin_group'=>$payload['adminGroup']??'',
            'username_claim'=>$payload['usernameClaim']??'preferred_username','display_name_claim'=>$payload['displayNameClaim']??'name',
            'email_claim'=>$payload['emailClaim']??'email','groups_claim'=>$payload['groupsClaim']??'groups',
            'scopes'=>$payload['scopes']??'openid profile email','allow_http'=>$payload['allowHttp']??false,
        ]);
        $discovery=oidcDiscovery($candidate);
        if($method==='POST'){customerApiAudit($identity,'post','sso/test',200);header('Content-Type: application/json; charset=utf-8');echo json_encode(['success'=>true,'issuer'=>$discovery['issuer'],'authorizationEndpoint'=>$discovery['authorization_endpoint'],'tokenEndpoint'=>$discovery['token_endpoint'],'jwksUri'=>$discovery['jwks_uri']],JSON_UNESCAPED_SLASHES);exit;}
        if($method==='PUT'){oidcRequireBreakGlassAdministrator($candidate);oidcSaveConfiguration($candidate);customerApiAudit($identity,'put','sso/configuration',200);header('Content-Type: application/json; charset=utf-8');header('Cache-Control: no-store');echo json_encode(oidcPublicConfiguration($candidate),JSON_UNESCAPED_SLASHES);exit;}
        customerApiError(405,'method_not_allowed','The HTTP method is not supported.');
    } catch(JsonException|RuntimeException $error){customerApiError(400,'invalid_sso_configuration',$error->getMessage());}
}
