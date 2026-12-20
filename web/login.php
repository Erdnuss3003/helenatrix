<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
require_once __DIR__ . '/includes/oidc.php';
header('Cache-Control: no-store, no-cache, must-revalidate, max-age=0');
header('Pragma: no-cache');
if (userCount() === 0) {
    header('Location: setup.php');
    exit;
}
if (currentUser()) {
    header('Location: index.php');
    exit;
}

$error = '';
$oidcError = $_SESSION['oidc_error'] ?? '';
unset($_SESSION['oidc_error']);
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $username = trim((string) ($_POST['username'] ?? ''));
    $password = (string) ($_POST['password'] ?? '');
    $blockedUntil = (int) ($_SESSION['login_blocked_until'] ?? 0);
    if (!verifyCsrfToken($_POST['csrf_token'] ?? null)) {
        $error = 'Die Sitzung ist abgelaufen. Bitte erneut versuchen.';
    } elseif ($blockedUntil > time()) {
        $error = 'Zu viele Versuche. Bitte kurz warten.';
    } else {
        $statement = db()->prepare('SELECT id, password_hash FROM users WHERE username = ? AND active = 1');
        $statement->execute([$username]);
        $user = $statement->fetch();
        if ($user && password_verify($password, $user['password_hash'])) {
            session_regenerate_id(true);
            $_SESSION['user_id'] = (int) $user['id'];
            unset($_SESSION['login_failures'], $_SESSION['login_blocked_until']);
            db()->prepare('UPDATE users SET last_login_at = NOW(6) WHERE id = ?')->execute([(int) $user['id']]);
            audit('auth.login');
            header('Location: index.php');
            exit;
        }
        $_SESSION['login_failures'] = (int) ($_SESSION['login_failures'] ?? 0) + 1;
        if ($_SESSION['login_failures'] >= 5) {
            $_SESSION['login_blocked_until'] = time() + 60;
            $_SESSION['login_failures'] = 0;
        }
        usleep(350000);
        $error = 'Benutzername oder Passwort ist falsch.';
    }
}
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Anmelden · Helenatrix</title><link rel="icon" href="assets/favicon.svg" type="image/svg+xml"><link rel="stylesheet" href="assets/app.css"><script src="assets/i18n.js?v=en-default-1" defer></script></head>
<body class="auth-page">
<main class="auth-card compact">
    <div class="auth-brand"><span class="brand-mark">T</span><div><strong>Helenatrix</strong><small>Administration</small></div></div>
    <p class="eyebrow">Geschützter Bereich</p><h1>Anmelden</h1>
    <?php if ($error !== '' || $oidcError !== ''): ?><div class="alert"><?= htmlspecialchars($error !== '' ? $error : 'SSO-Anmeldung fehlgeschlagen: ' . $oidcError, ENT_QUOTES, 'UTF-8') ?></div><?php endif; ?>
    <form method="post" class="auth-form">
        <input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>">
        <label>Benutzername<input name="username" required autocomplete="username" autofocus></label>
        <label>Passwort<input type="password" name="password" required autocomplete="current-password"></label>
        <button class="button primary" type="submit">Anmelden</button>
    </form>
    <?php if (oidcAvailable()): ?><div class="auth-separator"><span>oder</span></div><a class="button secondary auth-sso-button" href="oidc-login.php"><?= htmlspecialchars(oidcConfig()['label'], ENT_QUOTES, 'UTF-8') ?></a><?php endif; ?>
</main>
</body></html>
