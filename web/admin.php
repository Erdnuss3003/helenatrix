<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
require_once __DIR__ . '/includes/customer-api.php';
$user = requireSystemAdmin();
$apiBase = 'api-proxy.php?resource=';

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    if (!verifyCsrfToken($_POST['csrf_token'] ?? null)) {
        $_SESSION['admin_flash'] = ['type' => 'error', 'message' => 'Ungültige oder abgelaufene Sitzung.'];
        header('Location: admin.php');
        exit;
    }
    $action = (string) ($_POST['action'] ?? '');
    try {
        if ($action === 'create_api_token') {
            $result = createCustomerApiToken((int) $user['id'], (string) ($_POST['token_name'] ?? ''), (array) ($_POST['scopes'] ?? []), ($_POST['expires_at'] ?? '') !== '' ? (string) $_POST['expires_at'] : null);
            audit('api-token.create', (string) $result['id'], ['name' => (string) ($_POST['token_name'] ?? '')]);
            $_SESSION['new_api_token'] = $result['token'];
            adminSuccess('API-Token wurde erzeugt. Der geheime Wert wird nur dieses eine Mal angezeigt.');
        }
        if ($action === 'toggle_api_token') {
            $tokenId = (int) ($_POST['token_id'] ?? 0);
            if ($tokenId < 1) throw new RuntimeException('API-Token wurde nicht gefunden.');
            ensureApiTokenSchema();
            $statement = db()->prepare('SELECT revoked_at FROM api_tokens WHERE id=?');
            $statement->execute([$tokenId]);
            $disabledAt = $statement->fetchColumn();
            if ($disabledAt === false) throw new RuntimeException('API-Token wurde nicht gefunden.');
            $enable = $disabledAt !== null;
            db()->prepare('UPDATE api_tokens SET revoked_at=? WHERE id=?')->execute([$enable ? null : gmdate('Y-m-d H:i:s'), $tokenId]);
            audit($enable ? 'api-token.enable' : 'api-token.disable', (string) $tokenId);
            adminSuccess($enable ? 'API-Token wurde aktiviert.' : 'API-Token wurde deaktiviert.');
        }
        if ($action === 'update_api_token') {
            $tokenId = (int) ($_POST['token_id'] ?? 0);
            $scopes = array_values(array_unique(array_map('strval', (array) ($_POST['scopes'] ?? []))));
            $expiresAt = trim((string) ($_POST['expires_at'] ?? ''));
            if ($tokenId < 1) throw new RuntimeException('API-Token wurde nicht gefunden.');
            if ($scopes === [] || array_diff($scopes, CUSTOMER_API_SCOPES) !== []) {
                throw new RuntimeException('Wähle mindestens eine gültige Berechtigung aus.');
            }
            ensureApiTokenSchema();
            $expiry = null;
            if ($expiresAt !== '') {
                $timestamp = strtotime($expiresAt);
                if ($timestamp === false || $timestamp <= time()) throw new RuntimeException('Das Ablaufdatum muss in der Zukunft liegen.');
                $expiry = gmdate('Y-m-d H:i:s', $timestamp);
            }
            $statement = db()->prepare('SELECT scopes_json, expires_at FROM api_tokens WHERE id=?');
            $statement->execute([$tokenId]);
            $existing = $statement->fetch();
            if (!is_array($existing)) throw new RuntimeException('API-Token wurde nicht gefunden.');
            db()->prepare('UPDATE api_tokens SET scopes_json=?, expires_at=? WHERE id=?')->execute([json_encode($scopes, JSON_THROW_ON_ERROR), $expiry, $tokenId]);
            audit('api-token.update', (string) $tokenId, ['old_scopes' => json_decode((string) $existing['scopes_json'], true), 'new_scopes' => $scopes, 'old_expires_at' => $existing['expires_at'], 'new_expires_at' => $expiry]);
            adminSuccess('Berechtigungen und Ablaufdatum des API-Tokens wurden gespeichert.');
        }
        if ($action === 'delete_api_token') {
            $tokenId = (int) ($_POST['token_id'] ?? 0);
            if ($tokenId < 1) throw new RuntimeException('API-Token wurde nicht gefunden.');
            ensureApiTokenSchema();
            $statement = db()->prepare('SELECT name, token_prefix, revoked_at FROM api_tokens WHERE id=?');
            $statement->execute([$tokenId]);
            $existing = $statement->fetch();
            if (!is_array($existing)) throw new RuntimeException('API-Token wurde nicht gefunden.');
            audit('api-token.delete', (string) $tokenId, ['name' => $existing['name'], 'token_prefix' => $existing['token_prefix'], 'was_revoked' => $existing['revoked_at'] !== null]);
            db()->prepare('DELETE FROM api_tokens WHERE id=?')->execute([$tokenId]);
            adminSuccess('API-Token wurde dauerhaft gelöscht.');
        }
        if ($action === 'create_user') {
            $username = trim((string) ($_POST['username'] ?? ''));
            $displayName = trim((string) ($_POST['display_name'] ?? ''));
            $password = (string) ($_POST['password'] ?? '');
            $systemRole = (string) ($_POST['system_role'] ?? 'user');
            if (!preg_match('/^[a-zA-Z0-9._-]{3,100}$/', $username) || $displayName === '' || strlen($password) < 12 || !in_array($systemRole, ['system_admin', 'user'], true)) {
                throw new RuntimeException('Benutzerdaten sind ungültig oder das Passwort ist zu kurz.');
            }
            $statement = db()->prepare('INSERT INTO users (username, display_name, password_hash, system_role) VALUES (?, ?, ?, ?)');
            $statement->execute([$username, $displayName, password_hash($password, PASSWORD_DEFAULT), $systemRole]);
            audit('user.create', (string) db()->lastInsertId(), ['username' => $username, 'system_role' => $systemRole]);
            adminSuccess('Benutzer wurde angelegt.');
        }
        if ($action === 'change_user_type') {
            $userId = (int) ($_POST['user_id'] ?? 0);
            $systemRole = (string) ($_POST['system_role'] ?? '');
            if ($userId < 1 || !in_array($systemRole, ['system_admin', 'user'], true)) {
                throw new RuntimeException('Der ausgewählte Benutzertyp ist ungültig.');
            }
            if ($userId === (int) $user['id']) {
                throw new RuntimeException('Der Typ des eigenen Kontos kann nicht geändert werden.');
            }
            $statement = db()->prepare('SELECT system_role FROM users WHERE id = ?');
            $statement->execute([$userId]);
            $oldRole = $statement->fetchColumn();
            if ($oldRole === false) {
                throw new RuntimeException('Der Benutzer wurde nicht gefunden.');
            }
            db()->prepare('UPDATE users SET system_role = ? WHERE id = ?')->execute([$systemRole, $userId]);
            audit('user.change-type', (string) $userId, ['old_role' => $oldRole, 'new_role' => $systemRole]);
            adminSuccess('Benutzertyp wurde geändert.');
        }
        if ($action === 'toggle_user') {
            $userId = (int) ($_POST['user_id'] ?? 0);
            if ($userId === (int) $user['id']) {
                throw new RuntimeException('Das eigene Konto kann nicht deaktiviert werden.');
            }
			$target = db()->prepare('SELECT active FROM users WHERE id = ?');
			$target->execute([$userId]);
			$currentlyActive = $target->fetchColumn();
			if ($currentlyActive === false) {
				throw new RuntimeException('Der Benutzer wurde nicht gefunden.');
			}
            db()->prepare('UPDATE users SET active = NOT active WHERE id = ?')->execute([$userId]);
            audit('user.toggle-active', (string) $userId);
            adminSuccess('Kontostatus wurde geändert.');
        }
        if ($action === 'delete_user') {
            $userId = (int) ($_POST['user_id'] ?? 0);
            if ($userId < 1) {
                throw new RuntimeException('Der Benutzer wurde nicht gefunden.');
            }
            if ($userId === (int) $user['id']) {
                throw new RuntimeException('Das eigene Konto kann nicht gelöscht werden.');
            }
            $database = db();
            $database->beginTransaction();
            try {
                $target = $database->prepare('SELECT username, display_name, system_role, active FROM users WHERE id = ? FOR UPDATE');
                $target->execute([$userId]);
                $targetUser = $target->fetch();
                if (!is_array($targetUser)) {
                    throw new RuntimeException('Der Benutzer wurde nicht gefunden.');
                }
                if ($targetUser['system_role'] === 'system_admin' && (bool) $targetUser['active']) {
                    $activeAdministrators = (int) $database->query("SELECT COUNT(*) FROM users WHERE system_role = 'system_admin' AND active = 1")->fetchColumn();
                    if ($activeAdministrators <= 1) {
                        throw new RuntimeException('Der letzte aktive Administrator kann nicht gelöscht werden.');
                    }
                }
                audit('user.delete', (string) $userId, [
                    'username' => (string) $targetUser['username'],
                    'display_name' => (string) $targetUser['display_name'],
                    'system_role' => (string) $targetUser['system_role'],
                ]);
                $database->prepare('DELETE FROM users WHERE id = ?')->execute([$userId]);
                $database->commit();
            } catch (Throwable $exception) {
                if ($database->inTransaction()) {
                    $database->rollBack();
                }
                throw $exception;
            }
            adminSuccess('Benutzer wurde dauerhaft gelöscht.');
        }
        if ($action === 'reset_password') {
            $userId = (int) ($_POST['user_id'] ?? 0);
            $password = (string) ($_POST['password'] ?? '');
            if ($userId < 1 || strlen($password) < 12) {
                throw new RuntimeException('Das neue Passwort muss mindestens 12 Zeichen lang sein.');
            }
            db()->prepare('UPDATE users SET password_hash = ? WHERE id = ?')->execute([password_hash($password, PASSWORD_DEFAULT), $userId]);
            audit('user.password-reset', (string) $userId);
            adminSuccess('Passwort wurde geändert.');
        }
        throw new RuntimeException('Unbekannte Aktion.');
    } catch (PDOException $exception) {
        $_SESSION['admin_flash'] = ['type' => 'error', 'message' => $exception->getCode() === '23000' ? 'Der Benutzername existiert bereits.' : 'Datenbankaktion fehlgeschlagen.'];
    } catch (RuntimeException $exception) {
        $_SESSION['admin_flash'] = ['type' => 'error', 'message' => $exception->getMessage()];
    }
    header('Location: admin.php');
    exit;
}

$flash = $_SESSION['admin_flash'] ?? null;
unset($_SESSION['admin_flash']);
$users = db()->query('SELECT id, username, display_name, system_role, active, last_login_at, created_at FROM users ORDER BY username')->fetchAll();
ensureApiTokenSchema();
$apiTokens = db()->query('SELECT t.id,t.name,t.token_prefix,t.scopes_json,t.expires_at,t.last_used_at,t.last_used_ip,t.revoked_at,t.created_at,u.username FROM api_tokens t JOIN users u ON u.id=t.user_id ORDER BY t.id DESC')->fetchAll();
$newApiToken = $_SESSION['new_api_token'] ?? null;
unset($_SESSION['new_api_token']);
$auditEntries = db()->query('SELECT a.action, a.target, a.ip_address, a.created_at, u.username FROM audit_log a LEFT JOIN users u ON u.id = a.user_id ORDER BY a.id DESC LIMIT 100')->fetchAll();
foreach (serviceAuditEntries() as $entry) {
    $auditEntries[] = $entry;
}
usort($auditEntries, static fn(array $left, array $right): int => strcmp((string) $right['created_at'], (string) $left['created_at']));
$auditEntries = array_slice($auditEntries, 0, 100);

function serviceAuditEntries(): array
{
    if (!function_exists('curl_init')) {
        return [];
    }
    $curl = curl_init(helenatrixApiUrl('audit?limit=100'));
    if ($curl === false) {
        return [];
    }
    curl_setopt_array($curl, [
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_CONNECTTIMEOUT_MS => 500,
        CURLOPT_TIMEOUT_MS => 1500,
        CURLOPT_HTTPHEADER => ['Accept: application/json'],
    ]);
    $response = curl_exec($curl);
    $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
    curl_close($curl);
    if (!is_string($response) || $status !== 200) {
        return [];
    }
    $payload = json_decode($response, true);
    if (!is_array($payload) || !is_array($payload['entries'] ?? null)) {
        return [];
    }
    $entries = [];
    foreach ($payload['entries'] as $entry) {
        if (!is_array($entry) || !is_string($entry['action'] ?? null) || !is_string($entry['createdAt'] ?? null)) {
            continue;
        }
        $timestamp = strtotime($entry['createdAt']);
        $entries[] = [
            'action' => $entry['action'],
            'target' => is_string($entry['target'] ?? null) ? $entry['target'] : null,
            'ip_address' => is_string($entry['ipAddress'] ?? null) ? $entry['ipAddress'] : null,
            'created_at' => $timestamp === false ? $entry['createdAt'] : gmdate('Y-m-d H:i:s', $timestamp),
            'username' => is_string($entry['username'] ?? null) && $entry['username'] !== '' ? $entry['username'] : 'System',
        ];
    }
    return $entries;
}

function adminSuccess(string $message): never
{
    $_SESSION['admin_flash'] = ['type' => 'success', 'message' => $message];
    header('Location: admin.php');
    exit;
}

function customerApiScopeGroups(): array
{
    return [
        'Status und Übertragungen' => [
            'system:read' => ['Systemstatus lesen', 'Dienststatus, Ressourcenmetriken sowie FTP- und SFTP-Status abrufen.'],
            'transfers:read' => ['Transfers lesen', 'Aktive und abgeschlossene Dateiübertragungen anzeigen.'],
        ],
        'Dateien und Storages' => [
            'files:read' => ['Dateien lesen', 'Dateilisten und Dateiinhalte aus freigegebenen Storages abrufen.'],
            'files:write' => ['Dateien hochladen und ändern', 'Dateien hochladen, umbenennen und über die Dateiverwaltung bearbeiten.'],
            'files:delete' => ['Dateien löschen', 'Dateien dauerhaft aus einem Storage entfernen.'],
            'storages:read' => ['Storages lesen', 'Konfigurierte Speicherziele und deren Eigenschaften anzeigen.'],
            'storages:write' => ['Storages verwalten', 'Speicherziele anlegen, ändern, sortieren und löschen.'],
        ],
        'Konfiguration und Dienste' => [
            'config:read' => ['Konfiguration lesen', 'Allgemeine Konfiguration, Protokolleinstellungen, Zertifikatsstatus und Konfigurationsbackups abrufen.'],
            'config:write' => ['Konfiguration ändern', 'System-, Protokoll-, Syslog-, Backup- und Zertifikatseinstellungen verändern.'],
            'services:control' => ['Dienste steuern', 'TFTP-, FTP-, FTPS- und SFTP-Dienste starten, stoppen oder neu starten.'],
            'security:write' => ['Sicherheit und SSO ändern', 'OIDC-/SSO-Einstellungen und andere sicherheitsrelevante Konfiguration ändern.'],
        ],
        'Benutzer und Nachvollziehbarkeit' => [
            'users:read' => ['Benutzer lesen', 'Web- und FTP-Benutzerkonten anzeigen.'],
            'users:write' => ['Benutzer verwalten', 'Benutzer anlegen, ändern, aktivieren und Passwörter zurücksetzen.'],
            'users:delete' => ['Benutzer löschen', 'Web- oder FTP-Benutzerkonten dauerhaft entfernen.'],
            'audit:read' => ['Audit-Protokoll lesen', 'Administrative und dienstseitige Audit-Ereignisse abrufen.'],
            'support:read' => ['Support-Diagnose lesen', 'Bereinigte Diagnosevorschauen und Supportpakete ohne Kundendateien abrufen.'],
        ],
        'Backups und Updates' => [
            'backups:read' => ['Backups lesen', 'Backupstatus, vorhandene Sicherungen und Backup-Dateien abrufen.'],
            'backups:write' => ['Backups ausführen', 'Backups erstellen, prüfen und auf externe Speicher übertragen.'],
            'backups:restore' => ['Backups wiederherstellen', 'Eine Sicherung einspielen und dabei bestehende Daten ersetzen.'],
            'updates:read' => ['Updates lesen', 'Verfügbare Updates und den Installationsstatus anzeigen.'],
            'updates:write' => ['Updates vorbereiten', 'Updatepakete herunterladen und für die Installation bereitstellen.'],
            'updates:install' => ['Updates installieren', 'Vorbereitete Updates installieren und damit die laufende Installation verändern.'],
        ],
    ];
}

function customerApiScopeTitle(string $scope): string
{
    foreach (customerApiScopeGroups() as $definitions) {
        if (isset($definitions[$scope])) return $definitions[$scope][0];
    }
    return $scope;
}
$language = currentLanguage();
?>
<!doctype html><html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Benutzerverwaltung · Helenatrix</title><link rel="icon" href="assets/favicon.svg" type="image/svg+xml"><link rel="stylesheet" href="assets/app.css?v=20260905-1"><script src="assets/i18n.js?v=20260819-1" defer></script><script src="assets/admin-page.js?v=20260905-1" defer></script></head><body data-api-base="<?= htmlspecialchars($apiBase, ENT_QUOTES, 'UTF-8') ?>">
<div class="app-shell"><aside class="sidebar"><a class="brand" href="index.php"><span class="brand-mark">T</span><span><strong>Helenatrix</strong><small>Administration</small></span></a><nav class="navigation"><a class="nav-item" href="index.php"><span class="nav-icon">⌂</span> Dashboard</a><a class="nav-item" href="transfers.php"><span class="nav-icon">⇄</span> Transfers</a><a class="nav-item" href="storage.php"><span class="nav-icon">▤</span> Dateien</a><a class="nav-item active" href="admin.php"><span class="nav-icon">⚙</span> Benutzer</a><a class="nav-item" href="config.php"><span class="nav-icon">≡</span> Konfiguration</a><a class="nav-item" href="backups.php"><span class="nav-icon">↻</span> Backups</a><a class="nav-item" href="https://github.com/erdnuss3003/helenatrix">Quellcode · AGPLv3</a><a class="nav-item" href="updates.php"><span class="nav-icon">↑</span> Updates</a><a class="nav-item" href="support.php"><span class="nav-icon">⊕</span> Diagnose</a></nav><div class="sidebar-footer"><div class="user-summary"><strong><?= htmlspecialchars($user['display_name'], ENT_QUOTES, 'UTF-8') ?></strong><span><?= htmlspecialchars($user['username'], ENT_QUOTES, 'UTF-8') ?></span></div><div class="connection-state"><span class="status-dot" id="connectionDot"></span><span id="connectionText">Verbindung wird geprüft</span></div><small>REST API · über Webserver</small></div></aside>
<main class="main-content admin-content"><header class="topbar"><div><p class="eyebrow">Systemverwaltung</p><h1>Benutzerverwaltung</h1></div><div class="topbar-actions"><a class="button secondary" href="index.php">Zum Dashboard</a><form method="post" action="logout.php"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><button class="button secondary" type="submit">Abmelden</button></form></div></header>
<?php if (is_array($flash)): ?><div class="alert <?= $flash['type'] === 'success' ? 'success' : '' ?>"><?= htmlspecialchars($flash['message'], ENT_QUOTES, 'UTF-8') ?></div><?php endif; ?>
<section class="panel admin-form-panel"><div class="panel-heading"><div><p class="eyebrow">Neues Konto</p><h2>Benutzer anlegen</h2></div></div><form method="post" class="admin-form horizontal"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="create_user"><label>Anzeigename<input name="display_name" required maxlength="150"></label><label>Benutzername<input name="username" required minlength="3" maxlength="100"></label><label>Initiales Passwort<input type="password" name="password" required minlength="12" autocomplete="new-password"></label><label>Typ<select name="system_role" required><option value="user">Benutzer</option><option value="system_admin">Administrator</option></select></label><button class="button primary" type="submit">Benutzer anlegen</button></form></section>
<section class="panel"><div class="panel-heading"><div><p class="eyebrow">Konten</p><h2>Benutzer</h2></div><span class="history-hint"><?= count($users) ?> Einträge</span></div><div class="table-wrap"><table><thead><tr><th>Benutzer</th><th>Typ</th><th>Status</th><th>Letzte Anmeldung</th><th>Passwort ändern</th><th>Aktion</th></tr></thead><tbody><?php foreach ($users as $entry): ?><tr><td><span class="file-name"><?= htmlspecialchars($entry['display_name'], ENT_QUOTES, 'UTF-8') ?></span><br><small><?= htmlspecialchars($entry['username'], ENT_QUOTES, 'UTF-8') ?></small></td><td><?php if ((int) $entry['id'] === (int) $user['id']): ?><span><?= $entry['system_role'] === 'system_admin' ? 'Administrator' : 'Benutzer' ?></span><?php else: ?><form method="post" class="inline-form role-form"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="change_user_type"><input type="hidden" name="user_id" value="<?= (int) $entry['id'] ?>"><select name="system_role" aria-label="Typ für <?= htmlspecialchars($entry['username'], ENT_QUOTES, 'UTF-8') ?>"><option value="user" <?= $entry['system_role'] === 'user' ? 'selected' : '' ?>>Benutzer</option><option value="system_admin" <?= $entry['system_role'] === 'system_admin' ? 'selected' : '' ?>>Administrator</option></select><button class="button secondary" type="submit">Speichern</button></form><?php endif; ?></td><td><span class="status-label <?= $entry['active'] ? 'completed' : 'failed' ?>"><?= $entry['active'] ? 'Aktiv' : 'Deaktiviert' ?></span></td><td><?= $entry['last_login_at'] ? htmlspecialchars($entry['last_login_at'], ENT_QUOTES, 'UTF-8') : '–' ?></td><td><form method="post" class="inline-form"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="reset_password"><input type="hidden" name="user_id" value="<?= (int) $entry['id'] ?>"><input type="password" name="password" required minlength="12" placeholder="Neues Passwort" autocomplete="new-password"><button class="button secondary" type="submit">Ändern</button></form></td><td><?php if ((int) $entry['id'] !== (int) $user['id']): ?><div class="user-actions"><form method="post"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="toggle_user"><input type="hidden" name="user_id" value="<?= (int) $entry['id'] ?>"><button class="button secondary" type="submit"><?= $entry['active'] ? 'Deaktivieren' : 'Aktivieren' ?></button></form><form method="post" class="delete-user-form" data-username="<?= htmlspecialchars($entry['username'], ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="delete_user"><input type="hidden" name="user_id" value="<?= (int) $entry['id'] ?>"><button class="button danger" type="submit">Löschen</button></form></div><?php endif; ?></td></tr><?php endforeach; ?></tbody></table></div></section>
<?php if (is_string($newApiToken)): ?><div class="alert success api-token-secret"><strong>Neuer API-Token – jetzt sicher kopieren:</strong><div class="api-token-secret-row"><code id="newApiTokenValue"><?= htmlspecialchars($newApiToken, ENT_QUOTES, 'UTF-8') ?></code><button class="button secondary copy-api-token" type="button" data-copy-target="newApiTokenValue">Token kopieren</button></div><small>Der vollständige Token wird aus Sicherheitsgründen nur dieses eine Mal angezeigt. Helenatrix speichert danach ausschließlich seinen kryptografischen Hash.</small><span class="copy-api-token-result" role="status" aria-live="polite"></span></div><?php endif; ?>
<section class="panel"><div class="panel-heading"><div><p class="eyebrow">Kunden-API</p><h2>Zugriffstokens</h2><p class="panel-description">Tokens steuern ausschließlich die getrennte PHP-Kunden-API unter <code>/api/v1</code>. Sie gewähren keinen direkten Zugriff auf die interne Go-API.</p></div></div>
<form method="post" class="admin-form api-token-create"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="create_api_token"><div class="api-token-basics"><label>Bezeichnung<input name="token_name" required maxlength="120" placeholder="z. B. Provisionierung Produktion"></label><label>Ablaufdatum (optional)<input type="datetime-local" name="expires_at"></label></div><fieldset><legend>Berechtigungen auswählen</legend><p class="field-help">Vergib nur die Rechte, die die angebundene Anwendung tatsächlich benötigt. Besonders weitreichende Rechte sind farblich hervorgehoben.</p><div class="api-scope-groups"><?php foreach (customerApiScopeGroups() as $group => $definitions): ?><section class="api-scope-group"><h3><?= htmlspecialchars($group, ENT_QUOTES, 'UTF-8') ?></h3><?php foreach ($definitions as $scope => [$title, $description]): ?><label class="api-scope-option <?= in_array($scope, ['files:delete','users:delete','backups:restore','updates:install','security:write','services:control'], true) ? 'high-risk' : '' ?>"><input type="checkbox" name="scopes[]" value="<?= htmlspecialchars($scope, ENT_QUOTES, 'UTF-8') ?>"><span><strong><?= htmlspecialchars($title, ENT_QUOTES, 'UTF-8') ?></strong><small><?= htmlspecialchars($description, ENT_QUOTES, 'UTF-8') ?></small><code><?= htmlspecialchars($scope, ENT_QUOTES, 'UTF-8') ?></code></span></label><?php endforeach; ?></section><?php endforeach; ?></div></fieldset><button class="button primary" type="submit">Token erzeugen</button></form>
<div class="table-wrap"><table class="api-token-table"><thead><tr><th>Token</th><th>Besitzer</th><th>Berechtigungen und Ablauf</th><th>Letzte Verwendung</th><th>Status</th><th>Aktionen</th></tr></thead><tbody><?php if ($apiTokens === []): ?><tr><td colspan="6">Noch keine API-Tokens vorhanden.</td></tr><?php endif; ?><?php foreach ($apiTokens as $token): $scopes = json_decode((string)$token['scopes_json'], true); $scopes = is_array($scopes) ? $scopes : []; $expired = $token['expires_at'] !== null && strtotime((string)$token['expires_at']) <= time(); ?><tr><td><strong><?= htmlspecialchars($token['name'], ENT_QUOTES, 'UTF-8') ?></strong><br><code><?= htmlspecialchars($token['token_prefix'], ENT_QUOTES, 'UTF-8') ?>…</code><br><small>Vollständiger Wert nur bei Erstellung sichtbar<br>Erstellt: <?= htmlspecialchars($token['created_at'], ENT_QUOTES, 'UTF-8') ?></small></td><td><?= htmlspecialchars($token['username'], ENT_QUOTES, 'UTF-8') ?></td><td><div class="api-scope-summary"><?php foreach ($scopes as $scope): ?><span><?= htmlspecialchars(customerApiScopeTitle((string)$scope), ENT_QUOTES, 'UTF-8') ?></span><?php endforeach; ?></div><details class="api-token-editor"><summary>Berechtigungen und Ablauf bearbeiten (<?= count($scopes) ?> Rechte)</summary><form method="post"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="update_api_token"><input type="hidden" name="token_id" value="<?= (int)$token['id'] ?>"><label class="api-token-expiry">Ablaufdatum (UTC, leer = unbegrenzt)<input type="datetime-local" name="expires_at" value="<?= htmlspecialchars($token['expires_at'] ? str_replace(' ', 'T', substr((string)$token['expires_at'], 0, 16)) : '', ENT_QUOTES, 'UTF-8') ?>"></label><div class="api-scope-editor-grid"><?php foreach (customerApiScopeGroups() as $group => $definitions): ?><fieldset><legend><?= htmlspecialchars($group, ENT_QUOTES, 'UTF-8') ?></legend><?php foreach ($definitions as $scope => [$title, $description]): ?><label title="<?= htmlspecialchars($description, ENT_QUOTES, 'UTF-8') ?>"><input type="checkbox" name="scopes[]" value="<?= htmlspecialchars($scope, ENT_QUOTES, 'UTF-8') ?>" <?= in_array($scope, $scopes, true) ? 'checked' : '' ?>> <span><?= htmlspecialchars($title, ENT_QUOTES, 'UTF-8') ?></span></label><?php endforeach; ?></fieldset><?php endforeach; ?></div><button class="button primary" type="submit">Änderungen speichern</button></form></details></td><td><?= htmlspecialchars($token['last_used_at'] ?? 'Nie', ENT_QUOTES, 'UTF-8') ?><br><small><?= htmlspecialchars($token['last_used_ip'] ?? '', ENT_QUOTES, 'UTF-8') ?></small></td><td><span class="status-label <?= $token['revoked_at'] || $expired ? 'failed' : 'completed' ?>"><?= $token['revoked_at'] ? 'Deaktiviert' : ($expired ? 'Abgelaufen' : 'Aktiv') ?></span><br><small>Ablauf: <?= htmlspecialchars($token['expires_at'] ?? 'Unbegrenzt', ENT_QUOTES, 'UTF-8') ?></small></td><td><div class="user-actions"><form method="post"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="toggle_api_token"><input type="hidden" name="token_id" value="<?= (int)$token['id'] ?>"><button class="button secondary" type="submit"><?= $token['revoked_at'] ? 'Aktivieren' : 'Deaktivieren' ?></button></form><form method="post" class="delete-api-token-form" data-token-name="<?= htmlspecialchars($token['name'], ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><input type="hidden" name="action" value="delete_api_token"><input type="hidden" name="token_id" value="<?= (int)$token['id'] ?>"><button class="button danger" type="submit">Dauerhaft löschen</button></form></div></td></tr><?php endforeach; ?></tbody></table></div></section>
<section class="panel"><div class="panel-heading"><div><p class="eyebrow">Nachvollziehbarkeit</p><h2>Audit-Protokoll</h2></div><span class="history-hint">Letzte 100 Ereignisse</span></div><div class="table-wrap"><table><thead><tr><th>Zeit</th><th>Benutzer</th><th>Aktion</th><th>Ziel</th><th>IP-Adresse</th></tr></thead><tbody><?php foreach ($auditEntries as $entry): ?><tr><td><?= htmlspecialchars($entry['created_at'], ENT_QUOTES, 'UTF-8') ?></td><td><?= htmlspecialchars($entry['username'] ?? 'System', ENT_QUOTES, 'UTF-8') ?></td><td><?= htmlspecialchars($entry['action'], ENT_QUOTES, 'UTF-8') ?></td><td><?= htmlspecialchars($entry['target'] ?? '–', ENT_QUOTES, 'UTF-8') ?></td><td><?= htmlspecialchars($entry['ip_address'] ?? '–', ENT_QUOTES, 'UTF-8') ?></td></tr><?php endforeach; ?></tbody></table></div></section>
</main></div><script src="assets/connection-status.js?v=20260813-1" defer></script></body></html>
