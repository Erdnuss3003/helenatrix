<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';

if (userCount() > 0) {
    header('Location: login.php');
    exit;
}

$error = '';
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $username = trim((string) ($_POST['username'] ?? ''));
    $displayName = trim((string) ($_POST['display_name'] ?? ''));
    $password = (string) ($_POST['password'] ?? '');
    $confirmation = (string) ($_POST['password_confirmation'] ?? '');
    if (!verifyCsrfToken($_POST['csrf_token'] ?? null)) {
        $error = 'Die Sitzung ist abgelaufen. Bitte erneut versuchen.';
    } elseif (!preg_match('/^[a-zA-Z0-9._-]{3,100}$/', $username)) {
        $error = 'Der Benutzername muss mindestens 3 Zeichen lang sein.';
    } elseif ($displayName === '') {
        $error = 'Bitte einen Anzeigenamen eingeben.';
    } elseif (strlen($password) < 12) {
        $error = 'Das Passwort muss mindestens 12 Zeichen lang sein.';
    } elseif ($password !== $confirmation) {
        $error = 'Die Passwörter stimmen nicht überein.';
    } else {
        $database = db();
        try {
            $statement = $database->prepare(
                "INSERT INTO users (username, display_name, password_hash, system_role) VALUES (?, ?, ?, 'system_admin')"
            );
            $statement->execute([$username, $displayName, password_hash($password, PASSWORD_DEFAULT)]);
            $userId = (int) $database->lastInsertId();
            session_regenerate_id(true);
            $_SESSION['user_id'] = $userId;
            audit('system.setup', 'first-administrator');
            header('Location: index.php');
            exit;
        } catch (Throwable $exception) {
            $error = 'Die Einrichtung konnte nicht abgeschlossen werden.';
        }
    }
}
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Ersteinrichtung · Helenatrix</title><link rel="icon" href="assets/favicon.svg" type="image/svg+xml"><link rel="stylesheet" href="assets/app.css"><script src="assets/i18n.js?v=en-default-1" defer></script></head>
<body class="auth-page">
<main class="auth-card">
    <div class="auth-brand"><span class="brand-mark">T</span><div><strong>Helenatrix</strong><small>Ersteinrichtung</small></div></div>
    <p class="eyebrow">Willkommen</p><h1>Administrator anlegen</h1>
    <p class="auth-intro">Dieser Benutzer erhält Zugriff auf die System- und Benutzerverwaltung.</p>
    <?php if ($error !== ''): ?><div class="alert"><?= htmlspecialchars($error, ENT_QUOTES, 'UTF-8') ?></div><?php endif; ?>
    <form method="post" class="auth-form">
        <input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>">
        <label>Anzeigename<input name="display_name" required maxlength="150" autocomplete="name"></label>
        <label>Benutzername<input name="username" required minlength="3" maxlength="100" autocomplete="username"></label>
        <label>Passwort<input type="password" name="password" required minlength="12" autocomplete="new-password"></label>
        <label>Passwort bestätigen<input type="password" name="password_confirmation" required minlength="12" autocomplete="new-password"></label>
        <button class="button primary" type="submit">Einrichtung abschließen</button>
    </form>
</main>
</body></html>
