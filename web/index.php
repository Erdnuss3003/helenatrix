<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
$user = requireLogin();
$canWriteFiles = hasPermission($user, 'files.write');

$appName = 'Helenatrix';
$apiBase = 'api-proxy.php?resource=';
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="dark">
    <title><?= htmlspecialchars($appName, ENT_QUOTES, 'UTF-8') ?></title>
    <link rel="icon" href="assets/favicon.svg" type="image/svg+xml">
    <link rel="stylesheet" href="assets/app.css?v=20260813-6">
    <script src="assets/i18n.js?v=20260813-8" defer></script>
</head>
<body data-api-base="<?= htmlspecialchars($apiBase, ENT_QUOTES, 'UTF-8') ?>">
    <div class="app-shell">
        <aside class="sidebar">
            <a class="brand" href="./" aria-label="Helenatrix Startseite">
                <span class="brand-mark" aria-hidden="true">T</span>
                <span>
                    <strong>Helenatrix</strong>
                    <small>Administration</small>
                </span>
            </a>

            <nav class="navigation" aria-label="Hauptnavigation">
                <a class="nav-item active" href="#dashboard">
                    <span class="nav-icon">⌂</span> Dashboard
                </a>
                <a class="nav-item" href="transfers.php">
                    <span class="nav-icon">⇄</span> Transfers
                    <span class="nav-badge" id="activeNavBadge">0</span>
                </a>
                <a class="nav-item" href="storage.php">
                    <span class="nav-icon">▤</span> Dateien
                </a>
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
                <div class="connection-state">
                    <span class="status-dot" id="connectionDot"></span>
                    <span id="connectionText">Verbindung wird geprüft</span>
                </div>
                <small>REST API · über Webserver</small>
            </div>
        </aside>

        <main class="main-content">
            <header class="topbar">
                <div>
                    <p class="eyebrow">Systemübersicht</p>
                    <h1>Helenatrix Dashboard</h1>
                </div>
            <div class="topbar-actions">
                <span class="last-update" id="lastUpdate">Noch nicht aktualisiert</span>
                <button class="button secondary" id="refreshButton" type="button">Aktualisieren</button>
                <form method="post" action="logout.php">
                    <input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>">
                    <button class="button secondary" type="submit">Abmelden</button>
                </form>
                </div>
            </header>

            <section class="alert hidden" id="errorAlert" role="alert"></section>
            <section class="panel hidden" id="updateNotice" role="status" aria-live="polite">
                <div class="panel-heading"><div><h2>Update verfügbar</h2><p id="updateNoticeText"></p></div><?php if ($user['system_role'] === 'system_admin'): ?><a class="button primary" href="updates.php">Updates ansehen</a><?php else: ?><span>Bitte den Administrator kontaktieren.</span><?php endif; ?></div>
            </section>

            <section class="status-grid" id="dashboard">
                <article class="status-card service-card">
                    <div class="card-header">
                        <span class="card-icon green">●</span>
                        <span class="pill" id="servicePill">Prüfe …</span>
                    </div>
                    <p class="card-label">TFTP-Dienst</p>
                    <strong class="card-value" id="serviceStatus">–</strong>
                    <span class="card-detail" id="serviceAddress">Adresse wird geladen</span>
                </article>

                <article class="status-card">
                    <div class="card-header">
                        <span class="card-icon blue">⇄</span>
                    </div>
                    <p class="card-label">Aktive Transfers</p>
                    <strong class="card-value" id="activeCount">0</strong>
                    <span class="card-detail">Live aktualisiert</span>
                </article>

                <article class="status-card">
                    <div class="card-header">
                        <span class="card-icon violet">✓</span>
                    </div>
                    <p class="card-label">Abgeschlossen</p>
                    <strong class="card-value" id="completedCount">0</strong>
                    <span class="card-detail">Aktuelle Historie</span>
                </article>

                <article class="status-card">
                    <div class="card-header">
                        <span class="card-icon amber">▤</span>
                    </div>
                    <p class="card-label">Bereitgestellte Dateien</p>
                    <strong class="card-value" id="fileCount">0</strong>
                    <span class="card-detail" id="storageSize">0 B gespeichert</span>
                </article>
            </section>

            <section class="panel backup-status-panel">
                <div class="panel-heading"><div><p class="eyebrow">Datensicherheit</p><h2>Backup-Status</h2></div><span class="history-hint">Automatische Komplettsicherung und Wiederherstellungstest</span></div>
                <div class="status-grid backup-status-grid">
                    <article class="status-card compact-status-card">
                        <div class="card-header"><span class="card-icon blue">↓</span><span class="pill" id="backupPill">Noch nicht ausgeführt</span></div>
                        <p class="card-label">Letztes Backup</p>
                        <strong class="card-value backup-card-value" id="backupStatus">Unbekannt</strong>
                        <span class="card-detail" id="backupTimestamp">Kein Lauf protokolliert</span>
                    </article>
                    <article class="status-card compact-status-card">
                        <div class="card-header"><span class="card-icon violet">✓</span><span class="pill" id="rehearsalPill">Noch nicht ausgeführt</span></div>
                        <p class="card-label">Letzter Wiederherstellungstest</p>
                        <strong class="card-value backup-card-value" id="rehearsalStatus">Unbekannt</strong>
                        <span class="card-detail" id="rehearsalTimestamp">Kein Lauf protokolliert</span>
                    </article>
                </div>
            </section>

            <section class="panel monitoring-panel">
                <div class="panel-heading"><div><p class="eyebrow">Live-Monitoring</p><h2>Ressourcenauslastung</h2></div><span class="history-hint">TFTP-Go-Dienst · letzte 5 Minuten</span></div>
                <div class="monitor-grid">
                    <article class="monitor-card">
                        <div class="monitor-card-heading"><span>CPU-Auslastung</span><small>Go-Dienst</small></div>
                        <strong class="monitor-value" id="cpuUsage">0,0 %</strong>
                        <div class="metric-meter"><span id="cpuMeter"></span></div>
                        <svg class="sparkline" viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden="true"><polyline id="cpuChart" points=""></polyline></svg>
                    </article>
                    <article class="monitor-card">
                        <div class="monitor-card-heading"><span>Arbeitsspeicher</span><small>Go-Dienst</small></div>
                        <strong class="monitor-value" id="memoryUsage">0 MB</strong>
                        <span class="monitor-detail" id="memoryDetail">Aktuell belegt</span>
                        <svg class="sparkline violet" viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden="true"><polyline id="memoryChart" points=""></polyline></svg>
                    </article>
                    <article class="monitor-card">
                        <div class="monitor-card-heading"><span>TFTP-Netzwerk</span><small>Ausgehend</small></div>
                        <strong class="monitor-value" id="networkUsage">0 B/s</strong>
                        <span class="monitor-detail" id="networkTotal">0 B seit Dienststart</span>
                        <svg class="sparkline green" viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden="true"><polyline id="networkChart" points=""></polyline></svg>
                    </article>
                </div>
            </section>

        </main>
    </div>

    <script>window.HELENATRIX_CONFIG = { apiBase: <?= json_encode($apiBase, JSON_UNESCAPED_SLASHES) ?>, csrfToken: <?= json_encode(csrfToken()) ?>, canWriteFiles: <?= $canWriteFiles ? 'true' : 'false' ?> };</script>
    <script src="assets/app.js?v=20260915-1" defer></script>
</body>
</html>
