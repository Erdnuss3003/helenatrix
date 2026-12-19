<?php
declare(strict_types=1);

function configurationBackupUsers(): array
{
    $rows = db()->query(
        'SELECT username, display_name, password_hash, system_role, active FROM users ORDER BY username'
    )->fetchAll();
    return array_map(static fn (array $row): array => [
        'username' => (string) $row['username'],
        'displayName' => (string) $row['display_name'],
        'passwordHash' => (string) $row['password_hash'],
        'systemRole' => (string) $row['system_role'],
        'active' => (bool) $row['active'],
    ], $rows);
}

function validatedBackupUsers(array $backup): ?array
{
    $version = (int) ($backup['version'] ?? 0);
    if ($version === 1) {
        return null;
    }
    if (!in_array($version, [2, 3], true) || !isset($backup['users']) || !is_array($backup['users'])) {
        throw new RuntimeException('Das Backup enthält keine gültige Benutzerliste.');
    }
    if ($backup['users'] === [] || count($backup['users']) > 1000) {
        throw new RuntimeException('Das Backup muss zwischen 1 und 1000 Benutzer enthalten.');
    }

    $users = [];
    $usernames = [];
    $activeAdministrators = 0;
    foreach ($backup['users'] as $entry) {
        if (!is_array($entry)) {
            throw new RuntimeException('Ein Benutzer im Backup ist ungültig.');
        }
        $username = (string) ($entry['username'] ?? '');
        $displayName = trim((string) ($entry['displayName'] ?? ''));
        $passwordHash = (string) ($entry['passwordHash'] ?? '');
        $systemRole = (string) ($entry['systemRole'] ?? '');
        $active = $entry['active'] ?? null;
        $hashInfo = password_get_info($passwordHash);
        $usernameKey = function_exists('mb_strtolower') ? mb_strtolower($username, 'UTF-8') : strtolower($username);

        if (!preg_match('/^[a-zA-Z0-9._-]{3,100}$/D', $username)
            || $displayName === '' || strlen($displayName) > 150
            || strlen($passwordHash) > 255 || ($hashInfo['algoName'] ?? 'unknown') === 'unknown'
            || !in_array($systemRole, ['system_admin', 'user'], true)
            || !is_bool($active)
            || isset($usernames[$usernameKey])) {
            throw new RuntimeException('Mindestens ein Benutzer im Backup enthält ungültige Daten.');
        }
        $usernames[$usernameKey] = true;
        if ($active && $systemRole === 'system_admin') {
            $activeAdministrators++;
        }
        $users[] = compact('username', 'displayName', 'passwordHash', 'systemRole', 'active');
    }
    if ($activeAdministrators === 0) {
        throw new RuntimeException('Das Backup muss mindestens einen aktiven Administrator enthalten.');
    }
    return $users;
}

function validatedBackupLanguage(array $backup): ?string
{
    $version = (int) ($backup['version'] ?? 0);
    $language = (string) ($backup['interfaceLanguage'] ?? '');
    if ($version === 1 || $language === '') {
        return null;
    }
    if (!in_array($version, [2, 3], true) || !in_array($language, HELENATRIX_SUPPORTED_LANGUAGES, true)) {
        throw new RuntimeException('Das Backup enthält eine ungültige Oberflächensprache.');
    }
    return $language;
}

function stageBackupUsers(PDO $database, array $users): void
{
    $upsert = $database->prepare(
        'INSERT INTO users (username, display_name, password_hash, system_role, active) VALUES (?, ?, ?, ?, ?) '
        . 'ON DUPLICATE KEY UPDATE display_name = VALUES(display_name), password_hash = VALUES(password_hash), '
        . 'system_role = VALUES(system_role), active = VALUES(active)'
    );
    $usernames = [];
    foreach ($users as $entry) {
        $upsert->execute([
            $entry['username'], $entry['displayName'], $entry['passwordHash'], $entry['systemRole'], $entry['active'] ? 1 : 0,
        ]);
        $usernames[] = $entry['username'];
    }
    $placeholders = implode(', ', array_fill(0, count($usernames), '?'));
    $database->prepare('DELETE FROM users WHERE username NOT IN (' . $placeholders . ')')->execute($usernames);
}

function synchronizeBackupSession(string $previousUsername): void
{
    $statement = db()->prepare('SELECT id FROM users WHERE username = ? AND active = 1');
    $statement->execute([$previousUsername]);
    $userId = $statement->fetchColumn();
    if ($userId === false) {
        unset($_SESSION['user_id']);
        return;
    }
    $_SESSION['user_id'] = (int) $userId;
}
