<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
$user = requireLogin();
$apiBase = 'api-proxy.php?resource=';
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="dark">
    <title>Transfers · Helenatrix</title>
    <link rel="icon" href="assets/favicon.svg" type="image/svg+xml">
    <link rel="stylesheet" href="assets/app.css?v=20260813-6">
    <script src="assets/i18n.js?v=20260813-8" defer></script>
</head>
<body data-api-base="<?= htmlspecialchars($apiBase, ENT_QUOTES, 'UTF-8') ?>">
<div class="app-shell">
    <aside class="sidebar">
        <a class="brand" href="index.php" aria-label="Helenatrix Startseite"><span class="brand-mark" aria-hidden="true">T</span><span><strong>Helenatrix</strong><small>Administration</small></span></a>
        <nav class="navigation" aria-label="Hauptnavigation">
            <a class="nav-item" href="index.php"><span class="nav-icon">⌂</span> Dashboard</a>
            <a class="nav-item active" href="transfers.php"><span class="nav-icon">⇄</span> Transfers <span class="nav-badge" id="activeNavBadge">0</span></a>
            <a class="nav-item" href="storage.php"><span class="nav-icon">▤</span> Dateien</a>
            <?php if ($user['system_role'] === 'system_admin'): ?>
            <a class="nav-item" href="admin.php"><span class="nav-icon">⚙</span> Benutzer</a>
            <a class="nav-item" href="config.php"><span class="nav-icon">≡</span> Konfiguration</a>
            <a class="nav-item" href="backups.php"><span class="nav-icon">↻</span> Backups</a>
            <a class="nav-item" href="https://github.com/erdnuss3003/helenatrix">Quellcode · AGPLv3</a>
            <a class="nav-item" href="updates.php"><span class="nav-icon">↑</span> Updates</a>
            <a class="nav-item" href="support.php"><span class="nav-icon">⊕</span> Diagnose</a>
            <?php endif; ?>
        </nav>
        <div class="sidebar-footer">
            <div class="user-summary"><strong><?= htmlspecialchars($user['display_name'], ENT_QUOTES, 'UTF-8') ?></strong><span><?= htmlspecialchars($user['username'], ENT_QUOTES, 'UTF-8') ?></span></div>
            <div class="connection-state"><span class="status-dot" id="connectionDot"></span><span id="connectionText">Verbindung wird geprüft</span></div>
            <small>REST API · über Webserver</small>
        </div>
    </aside>
    <main class="main-content">
        <header class="topbar">
            <div><p class="eyebrow">Übertragungen</p><h1>Transfers</h1></div>
            <div class="topbar-actions">
                <span class="last-update" id="lastUpdate">Noch nicht aktualisiert</span>
                <button class="button secondary" id="refreshButton" type="button">Aktualisieren</button>
                <form method="post" action="logout.php"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><button class="button secondary" type="submit">Abmelden</button></form>
            </div>
        </header>
        <section class="alert hidden" id="errorAlert" role="alert"></section>
        <section class="panel live-panel">
            <div class="panel-heading"><div><p class="eyebrow">Übertragungen</p><h2>Live-Transfers</h2></div><span class="live-indicator"><i></i> Live</span></div>
            <div class="table-wrap"><table><thead><tr><th>Datei</th><th>Client</th><th>Status</th><th>Fortschritt</th><th>Geschwindigkeit</th><th>Gestartet</th></tr></thead><tbody id="activeTransferRows"><tr><td colspan="6" class="empty-state">Live-Transfers werden geladen …</td></tr></tbody></table></div>
        </section>
        <section class="panel history-panel">
            <div class="panel-heading"><div><p class="eyebrow">Transferhistorie</p><h2>Letzte Transfers</h2></div><span class="history-hint">Abgeschlossen und fehlgeschlagen</span></div>
            <div class="table-wrap"><table><thead><tr><th>Datei</th><th>Client</th><th>Status</th><th>Übertragen</th><th>Geschwindigkeit</th><th>Gestartet</th></tr></thead><tbody id="historyTransferRows"><tr><td colspan="6" class="empty-state">Transferhistorie wird geladen …</td></tr></tbody></table></div>
        </section>
    </main>
</div>
<script>window.HELENATRIX_CONFIG = { apiBase: <?= json_encode($apiBase, JSON_UNESCAPED_SLASHES) ?> };</script>
<script src="assets/connection-status.js?v=20260813-1" defer></script>
<script src="assets/transfers-page.js?v=20260813-2" defer></script>
</body>
</html>
