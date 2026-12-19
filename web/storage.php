<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
$user = requireLogin();
$canWriteFiles = hasPermission($user, 'files.write');
$apiBase = 'api-proxy.php?resource=';
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="dark">
    <title>Dateiverwaltung · Helenatrix</title>
    <link rel="icon" href="assets/favicon.svg" type="image/svg+xml">
    <link rel="stylesheet" href="assets/app.css?v=20260826-6">
    <script src="assets/i18n.js?v=20260813-1" defer></script>
</head>
<body data-api-base="<?= htmlspecialchars($apiBase, ENT_QUOTES, 'UTF-8') ?>">
<div class="app-shell">
    <aside class="sidebar">
        <a class="brand" href="index.php" aria-label="Helenatrix Startseite"><span class="brand-mark" aria-hidden="true">T</span><span><strong>Helenatrix</strong><small>Administration</small></span></a>
        <nav class="navigation" aria-label="Hauptnavigation">
            <a class="nav-item" href="index.php"><span class="nav-icon">⌂</span> Dashboard</a>
            <a class="nav-item" href="transfers.php"><span class="nav-icon">⇄</span> Transfers</a>
            <a class="nav-item active" href="storage.php"><span class="nav-icon">▤</span> Dateien</a>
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
            <div><p class="eyebrow">Helenatrix-Speicher</p><h1>Dateiverwaltung</h1></div>
            <div class="topbar-actions">
                <span class="last-update" id="lastUpdate">Noch nicht aktualisiert</span>
                <button class="button secondary" id="refreshButton" type="button">Aktualisieren</button>
                <form method="post" action="logout.php"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><button class="button secondary" type="submit">Abmelden</button></form>
            </div>
        </header>
        <section class="alert hidden" id="errorAlert" role="alert"></section>
        <section class="panel storage-selector-panel"><div class="panel-heading"><div><p class="eyebrow">Aktiver Bereich</p><h2>Storage auswählen</h2></div></div><div class="storage-toolbar"><label>Storage<select id="storageSelect"></select></label><span id="storageDescription">–</span></div></section>
        <?php if ($canWriteFiles): ?>
        <section class="panel upload-panel">
            <div class="panel-heading"><div><p class="eyebrow">Datei bereitstellen</p><h2>Upload</h2></div><span class="upload-limit">Maximal 1 GB je Datei</span></div>
            <div class="upload-content">
                <input class="visually-hidden" id="fileInput" type="file" multiple>
                <button class="drop-zone" id="dropZone" type="button"><span class="drop-icon" aria-hidden="true">⇧</span><strong>Dateien hier ablegen</strong><span>oder klicken, um Dateien auszuwählen</span></button>
                <div class="upload-list hidden" id="uploadList" aria-live="polite"></div>
            </div>
        </section>
        <?php endif; ?>
        <section class="panel">
            <div class="panel-heading"><div><p class="eyebrow">Bereitgestellte Dateien</p><h2>Dateien</h2></div><span class="root-path" id="rootPath">–</span></div>
            <div class="file-grid" id="fileGrid"><div class="empty-state">Dateien werden geladen …</div></div>
        </section>
        <?php if ($user['system_role'] === 'system_admin'): ?>
        <section class="panel"><div class="panel-heading"><div><p class="eyebrow">Speicherziele</p><h2>Storages verwalten</h2></div><button class="button secondary" id="addStorage" type="button">Storage hinzufügen</button></div><div class="table-wrap"><table class="storage-table storage-target-table"><colgroup><col><col><col><col></colgroup><thead><tr><th>ID / Name</th><th>Serverpfad</th><th>Optionen</th><th>Aktion</th></tr></thead><tbody id="storageRows"></tbody></table></div></section>
        <section class="panel"><div class="panel-heading"><div><p class="eyebrow">Netzwerkzugriff</p><h2>Protokollübergreifende ACLs</h2><p class="panel-description">Regeln werden von oben nach unten geprüft. Der erste Treffer entscheidet und weist bei TFTP den Storage zu. Pro Regel können mehrere Berechtigungen gewählt werden. Ohne Treffer wird immer blockiert.</p></div><button class="button secondary" id="addStorageRule" type="button">Regel hinzufügen</button></div><div class="storage-toolbar"><span class="deny-default">Sicherheitsstandard: Kein Treffer = blockieren</span><button class="button primary" id="saveStorages" type="button">Storages und Regeln speichern</button></div><div class="table-wrap"><table class="storage-table storage-acl-table"><thead><tr><th>Reihenfolge / Regel</th><th>Quelle / Speicherziel</th><th>Protokoll / Berechtigungen</th><th>Entscheidung</th><th>Aktion</th></tr></thead><tbody id="storageRuleRows"></tbody></table></div></section>
        <?php endif; ?>
    </main>
</div>
<script>window.HELENATRIX_CONFIG = { apiBase: <?= json_encode($apiBase, JSON_UNESCAPED_SLASHES) ?>, csrfToken: <?= json_encode(csrfToken()) ?>, canWriteFiles: <?= $canWriteFiles ? 'true' : 'false' ?>, isAdmin: <?= $user['system_role'] === 'system_admin' ? 'true' : 'false' ?> };</script>
<script src="assets/connection-status.js?v=20260813-1" defer></script>
<script src="assets/files-page.js?v=20260826-6" defer></script>
</body>
</html>
