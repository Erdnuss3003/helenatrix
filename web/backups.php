<?php
declare(strict_types=1);
require_once __DIR__ . '/includes/auth.php';
$user = requireSystemAdmin();
$language = currentLanguage();
?>
<!doctype html><html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="dark">
<title>Backups · Helenatrix</title><link rel="icon" href="assets/favicon.svg" type="image/svg+xml"><link rel="stylesheet" href="assets/app.css?v=0903-nav1"><script src="assets/i18n.js?v=en-default-1" defer></script>
</head><body><div class="app-shell"><aside class="sidebar">
<a class="brand" href="./"><span class="brand-mark">T</span><span><strong>Helenatrix</strong><small>Administration</small></span></a>
<nav class="navigation" aria-label="Hauptnavigation"><a class="nav-item" href="./"><span class="nav-icon">⌂</span> Dashboard</a><a class="nav-item" href="transfers.php"><span class="nav-icon">⇄</span> Transfers</a><a class="nav-item" href="storage.php"><span class="nav-icon">▤</span> Dateien</a><a class="nav-item" href="admin.php"><span class="nav-icon">⚙</span> Benutzer</a><a class="nav-item" href="config.php"><span class="nav-icon">≡</span> Konfiguration</a><a class="nav-item active" href="backups.php"><span class="nav-icon">↻</span> Backups</a></nav>
<div class="sidebar-source"><a class="nav-item" href="https://github.com/erdnuss3003/helenatrix">Quellcode · AGPLv3</a></div>
<div class="sidebar-footer"><div class="user-summary"><strong><?= htmlspecialchars($user['display_name'], ENT_QUOTES, 'UTF-8') ?></strong><span><?= htmlspecialchars($user['username'], ENT_QUOTES, 'UTF-8') ?></span></div><div class="connection-state"><span class="status-dot" id="connectionDot"></span><span id="connectionText">Verbindung wird geprüft</span></div><small>REST API · über Webserver</small></div></aside>
<main class="main-content"><header class="topbar"><div><p class="eyebrow">Datensicherheit</p><h1>Backup-Verwaltung</h1></div><div class="topbar-actions"><button class="button primary" id="createBackup" type="button">Backup jetzt erstellen</button><button class="button secondary" id="refreshBackups" type="button">Aktualisieren</button><form method="post" action="logout.php"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><button class="button secondary" type="submit">Abmelden</button></form></div></header>
<section class="alert hidden" id="backupAlert" role="alert"></section>
<section class="panel"><div class="panel-heading"><div><p class="eyebrow">Hintergrundauftrag</p><h2>Aktueller Vorgang</h2></div><span class="pill" id="operationPill">Bereit</span></div><div class="backup-operation"><strong id="operationTitle">Kein Vorgang aktiv</strong><span id="operationTime">–</span><pre id="operationMessage"></pre></div></section>
<section class="panel"><div class="panel-heading"><div><p class="eyebrow">Komplettbackups</p><h2>Vorhandene Backups</h2></div><span class="history-hint" id="backupCount">0 Einträge</span></div><div class="table-wrap"><table><thead><tr><th>Datei</th><th>Schutz</th><th>Erstellt</th><th>Größe</th><th>Aktionen</th></tr></thead><tbody id="backupRows"><tr><td colspan="5" class="empty-state">Backups werden geladen …</td></tr></tbody></table></div></section>
</main></div><script>window.HELENATRIX_BACKUPS={csrfToken:<?= json_encode(csrfToken()) ?>};</script><script src="assets/connection-status.js?v=20260813-1" defer></script><script src="assets/backup-page.js?v=20260819-3" defer></script></body></html>
