<?php
declare(strict_types=1);

require_once __DIR__ . '/includes/auth.php';
$user = requireSystemAdmin();
$apiBase = 'api-proxy.php?resource=';
if ($_SERVER['REQUEST_METHOD'] === 'POST' && ($_POST['action'] ?? '') === 'set_language') {
    if (!verifyCsrfToken($_POST['csrf_token'] ?? null)) {
        http_response_code(403);
        exit('Invalid CSRF token');
    }
    $language = (string) ($_POST['language'] ?? '');
    if (!in_array($language, HELENATRIX_SUPPORTED_LANGUAGES, true)) {
        http_response_code(400);
        exit('Unsupported language');
    }
    setCurrentLanguage($language);
    audit('ui.change-language', $language);
    header('Location: config.php');
    exit;
}
$language = currentLanguage();
?>
<!doctype html>
<html lang="<?= htmlspecialchars($language, ENT_QUOTES, 'UTF-8') ?>">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="dark">
    <title>Konfiguration · Helenatrix</title>
    <link rel="icon" href="assets/favicon.svg" type="image/svg+xml">
    <link rel="stylesheet" href="assets/app.css?v=20260822-2">
    <script src="assets/i18n.js?v=20260822-1" defer></script>
</head>
<body data-api-base="<?= htmlspecialchars($apiBase, ENT_QUOTES, 'UTF-8') ?>">
<div class="app-shell">
    <aside class="sidebar">
        <a class="brand" href="index.php" aria-label="Helenatrix Startseite"><span class="brand-mark" aria-hidden="true">T</span><span><strong>Helenatrix</strong><small>Administration</small></span></a>
        <nav class="navigation" aria-label="Hauptnavigation">
            <a class="nav-item" href="index.php"><span class="nav-icon">⌂</span> Dashboard</a>
            <a class="nav-item" href="transfers.php"><span class="nav-icon">⇄</span> Transfers</a>
            <a class="nav-item" href="storage.php"><span class="nav-icon">▤</span> Dateien</a>
            <a class="nav-item" href="admin.php"><span class="nav-icon">⚙</span> Benutzer</a>
            <a class="nav-item active" href="config.php"><span class="nav-icon">≡</span> Konfiguration</a>
            <a class="nav-item" href="backups.php"><span class="nav-icon">↻</span> Backups</a>
            <a class="nav-item" href="https://github.com/erdnuss3003/helenatrix">Quellcode · AGPLv3</a>
            <a class="nav-item" href="updates.php"><span class="nav-icon">↑</span> Updates</a>
            <a class="nav-item" href="support.php"><span class="nav-icon">⊕</span> Diagnose</a>
        </nav>
        <div class="sidebar-footer">
            <div class="user-summary"><strong><?= htmlspecialchars($user['display_name'], ENT_QUOTES, 'UTF-8') ?></strong><span><?= htmlspecialchars($user['username'], ENT_QUOTES, 'UTF-8') ?></span></div>
            <div class="connection-state"><span class="status-dot" id="connectionDot"></span><span id="connectionText">Verbindung wird geprüft</span></div>
            <small>REST API · über Webserver</small>
        </div>
    </aside>
    <main class="main-content config-content">
        <header class="topbar">
            <div><p class="eyebrow">TFTP-Dienst</p><h1>Konfiguration</h1></div>
            <div class="topbar-actions"><a class="button secondary" href="index.php">Zum Dashboard</a><form method="post" action="logout.php"><input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>"><button class="button secondary" type="submit">Abmelden</button></form></div>
        </header>
        <div class="alert hidden" id="configAlert" role="alert"></div>
        <dialog class="config-dialog" id="storageMigrationDialog" aria-labelledby="storageMigrationTitle">
            <div class="config-dialog-content">
                <p class="eyebrow">Speicherpfad ändern</p>
                <h2 id="storageMigrationTitle">Vorhandene Dateien übernehmen?</h2>
                <p>Die Dateien können in den neuen Speicherpfad verschoben und anschließend aus dem bisherigen Pfad entfernt werden.</p>
                <div class="config-dialog-paths"><span id="oldStoragePath">–</span><strong>→</strong><span id="newStoragePath">–</span></div>
                <div class="config-dialog-actions">
                    <button class="button primary" type="button" data-storage-choice="move">Dateien verschieben</button>
                    <button class="button secondary" type="button" data-storage-choice="keep">Pfad ohne Dateien ändern</button>
                    <button class="button secondary" type="button" data-storage-choice="cancel">Abbrechen</button>
                </div>
            </div>
        </dialog>
        <nav class="config-section-nav" id="configSectionNav" role="tablist" aria-label="Konfigurationsbereiche">
            <button class="config-section-tab active" role="tab" type="button" data-config-target="general" aria-selected="true"><span class="config-tab-icon">⌘</span><span><strong>Allgemein</strong><small>Sprache und Dienst</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="tftp" aria-selected="false"><span class="config-tab-icon">⇄</span><span><strong>TFTP</strong><small>Netzwerk und Leistung</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="ftp" aria-selected="false"><span class="config-tab-icon">⇆</span><span><strong>FTP / FTPS</strong><small>Dienst und Konten</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="sftp-service" aria-selected="false"><span class="config-tab-icon">⌁</span><span><strong>SFTP</strong><small>SSH-Dateidienst</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="integration" aria-selected="false"><span class="config-tab-icon">◎</span><span><strong>Web &amp; Logs</strong><small>HTTPS und Syslog</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="sso" aria-selected="false"><span class="config-tab-icon">◇</span><span><strong>Single Sign-on</strong><small>OIDC und Rollen</small></span></button>
            <button class="config-section-tab" role="tab" type="button" data-config-target="backup" aria-selected="false"><span class="config-tab-icon">↻</span><span><strong>Backups</strong><small>Sicherung und SFTP</small></span></button>
        </nav>
        <div class="config-section-heading" id="configSectionHeading"><p class="eyebrow">Konfigurationsbereich</p><h2>Allgemein</h2><p>Grundlegende Einstellungen für Oberfläche und Dienststatus.</p></div>
        <section class="panel language-panel" data-config-view="general">
            <div class="panel-heading"><div><p class="eyebrow">Sprache und Darstellung</p><h2>Oberflächensprache</h2></div></div>
            <form method="post" class="config-form language-config-form">
                <input type="hidden" name="csrf_token" value="<?= htmlspecialchars(csrfToken(), ENT_QUOTES, 'UTF-8') ?>">
                <input type="hidden" name="action" value="set_language">
                <label>Sprache<span class="field-help">Die gewählte Sprache gilt für die gesamte Weboberfläche und bleibt auf diesem Browser gespeichert.</span><select name="language" required><option value="de" <?= $language === 'de' ? 'selected' : '' ?>>Deutsch</option><option value="en" <?= $language === 'en' ? 'selected' : '' ?>>Englisch</option></select></label>
                <div class="config-actions"><button class="button primary" type="submit">Sprache speichern</button></div>
            </form>
        </section>
        <section class="panel" data-config-view="general">
            <div class="panel-heading"><div><h2>Automatische Updateprüfung</h2></div></div>
            <div class="config-form">
                <label>Update-Server automatisch abfragen<select form="configForm" name="updateCheckEnabled" id="updateCheckEnabled"><option value="true">Aktiviert</option><option value="false">Deaktiviert</option></select></label>
                <label>Tägliche Uhrzeit<span class="field-help">Europe/Berlin · Sommer- und Winterzeit</span><input form="configForm" name="updateCheckTime" id="updateCheckTime" type="time" value="00:00" required></label>
                <label>Zusätzlich beim Dienststart prüfen<select form="configForm" name="updateCheckOnStartup" id="updateCheckOnStartup"><option value="true">Ja</option><option value="false">Nein</option></select></label>
                <p class="field-help">Bei deaktivierter Automatik erfolgt auch beim Dienststart keine Anfrage. Manuelle Prüfungen bleiben möglich. Änderungen gelten sofort nach dem Speichern.</p>
                <div class="config-actions"><button class="button primary" id="saveUpdateSchedule" form="configForm" type="submit">Updateprüfung speichern</button></div>
            </div>
        </section>
        <section class="panel web-protocol-panel" data-config-view="integration" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Webzugriff</p><h2>HTTP und HTTPS</h2></div><span class="history-hint">Docker/Linux · Reverse-Proxy-fähig</span></div>
            <div class="config-form web-protocol-form">
                <label>Webprotokoll<span class="field-help">Leitet alle Aufrufe auf das gewählte Protokoll um</span><select form="configForm" name="webProtocol" id="webProtocol" required><option value="http">HTTP</option><option value="https">HTTPS</option></select></label>
                <div class="protocol-notice"><strong>HTTPS verwendet im Container Port 8443.</strong><p>Die Docker-Appliance erzeugt beim ersten Start ein dauerhaft gespeichertes, selbstsigniertes Zertifikat. Für den Produktivbetrieb kann es ersetzt oder TLS über einen Reverse Proxy wie Nginx, Caddy oder Traefik bereitgestellt werden.</p><p>Hinter einem vertrauenswürdigen Reverse Proxy muss <code>HELENATRIX_TRUST_PROXY=true</code> gesetzt werden, damit <code>X-Forwarded-Proto</code> ausgewertet wird.</p></div>
                <div class="config-actions"><button class="button primary" id="saveWebProtocol" form="configForm" type="submit">Webprotokoll speichern</button></div>
            </div>
        </section>
        <section class="panel sso-panel" data-config-view="sso" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Identitätsverwaltung</p><h2>OpenID Connect</h2></div><span class="pill" id="ssoStatus">Wird geladen</span></div>
            <div class="config-form" id="ssoForm">
                <label>Single Sign-on<span class="field-help">Lokale Anmeldung bleibt als Notfallzugang verfügbar</span><select id="ssoEnabled"><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Name der Schaltfläche<span class="field-help">Text auf der Anmeldeseite</span><input id="ssoLabel" maxlength="80" value="Mit SSO anmelden"></label>
                <label class="config-field-wide">Issuer-URL<span class="field-help">Exakte Issuer-Adresse des OIDC-Anbieters</span><input id="ssoIssuer" type="url" maxlength="1024" placeholder="https://identity.example.net/application/o/helenatrix/"></label>
                <label>Client-ID<input id="ssoClientId" maxlength="255" placeholder="helenatrix"></label>
                <label>Client-Secret<span class="field-help" id="ssoSecretHint">Leer lassen, um das gespeicherte Secret beizubehalten</span><input id="ssoClientSecret" type="password" maxlength="4096" autocomplete="new-password"></label>
                <label class="checkbox-row"><input id="ssoClearSecret" type="checkbox"><span>Gespeichertes Client-Secret entfernen</span></label>
                <label class="config-field-wide">Scopes<span class="field-help">Mindestens openid; weitere Scopes richten sich nach dem Anbieter</span><input id="ssoScopes" maxlength="512" value="openid profile email"></label>
                <label>Benutzername-Claim<span class="field-help">Standard: preferred_username</span><input id="ssoUsernameClaim" maxlength="128" value="preferred_username"></label>
                <label>Anzeigename-Claim<span class="field-help">Standard: name</span><input id="ssoDisplayNameClaim" maxlength="128" value="name"></label>
                <label>E-Mail-Claim<span class="field-help">Standard: email</span><input id="ssoEmailClaim" maxlength="128" value="email"></label>
                <label>Gruppen-Claim<span class="field-help">Array oder durch Leerzeichen/Kommas getrennte Werte</span><input id="ssoGroupsClaim" maxlength="128" value="groups"></label>
                <label>Administratorgruppe<span class="field-help">Exakter Wert aus dem konfigurierten Gruppen-Claim; leer = keine automatische Adminrolle</span><input id="ssoAdminGroup" maxlength="255" placeholder="helenatrix-administrators"></label>
                <label>Unsicheres HTTP im Labor<span class="field-help">Für produktive Systeme immer deaktiviert lassen</span><select id="ssoAllowHttp"><option value="false">Nicht erlauben</option><option value="true">Im Labor erlauben</option></select></label>
                <div class="config-field-wide protocol-notice"><strong>Callback-URL für den OIDC-Anbieter</strong><p><code id="ssoCallbackUrl"></code></p><p>Diese URL muss beim Anbieter exakt als gültige Redirect-URI eingetragen werden. Unterstützt werden standardkonforme OIDC-Anbieter mit Discovery, Authorization Code Flow, PKCE S256 und RS256-signierten ID-Tokens.</p></div>
                <div class="config-actions"><button class="button secondary" id="testSso" type="button">Verbindung testen</button><button class="button primary" id="saveSso" type="button">SSO speichern</button></div>
            </div>
            <div class="alert hidden" id="ssoAlert" role="alert"></div>
            <p class="sensitive-note">Das Client-Secret wird in einem separaten persistenten Docker-Volume mit eingeschränkten Dateirechten gespeichert und niemals wieder an den Browser übertragen.</p>
        </section>
        <section class="panel backup-panel" data-config-view="backup" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Sicherung und Wiederherstellung</p><h2>Konfigurationsbackup</h2></div><span class="history-hint">YAML · Formatversion 2/3</span></div>
            <div class="backup-controls">
                <div><strong>Konfiguration exportieren</strong><p>Enthält Dienstkonfiguration, aktuelle Oberflächensprache und Benutzerkonten einschließlich Passwort-Hashes. Optional kann die Installations-ID für eine vollständige Systemmigration aufgenommen werden.</p><label class="checkbox-row"><input type="checkbox" id="includeInstallationIdentity"><span>Installations-ID einschließen</span></label><p class="sensitive-note">Achtung: Mit dieser Option kann die Installationsidentität auf einer neuen Installation wiederhergestellt werden. Backup verschlüsselt und vertraulich aufbewahren.</p><button class="button secondary" id="exportConfigBackup" type="button">YAML exportieren</button></div>
                <div><strong>Konfiguration und Benutzer importieren</strong><p>Die YAML-Datei wird vollständig validiert. Benutzerkonten werden auf den Stand des Backups gebracht; nicht enthaltene Konten werden entfernt. Dateien aus dem Speicherpfad werden nicht verschoben.</p><label class="backup-file-label">YAML-Datei<input type="file" id="configBackupFile" accept=".yaml,.yml,application/yaml,text/yaml"></label><button class="button primary" id="importConfigBackup" type="button">YAML importieren</button></div>
            </div>
            <div class="config-form backup-automation-form">
                <input form="configForm" type="hidden" name="backupRetentionDays" id="backupRetentionDays" value="30">
                <div class="config-group-title"><span>Automatisierung</span><small>Zeitplan, Aufbewahrung und regelmäßige Prüfung</small></div>
                <label>Automatische Komplettsicherung<span class="field-help">Docker-Appliance täglich vollständig sichern</span><select form="configForm" name="backupEnabled" id="backupEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Backup-Speicherort<span class="field-help">Unterordner im persistenten Backup-Volume, . = Hauptordner</span><input form="configForm" type="text" name="backupDirectory" id="backupDirectory" required maxlength="240" placeholder="."></label>
                <label>Backup-Uhrzeit<span class="field-help">Lokale Uhrzeit des Docker-Hosts</span><input form="configForm" type="time" name="backupTime" id="backupTime" required></label>
                <label>Tägliche Generationen<span class="field-help">Jeweils jüngstes Backup der letzten Tage</span><input form="configForm" type="number" name="backupRetentionDaily" id="backupRetentionDaily" required min="1" max="3650"></label>
                <label>Wöchentliche Generationen<span class="field-help">Jeweils jüngstes Backup der letzten ISO-Wochen</span><input form="configForm" type="number" name="backupRetentionWeekly" id="backupRetentionWeekly" required min="1" max="520"></label>
                <label>Monatliche Generationen<span class="field-help">Jeweils jüngstes Backup der letzten Monate</span><input form="configForm" type="number" name="backupRetentionMonthly" id="backupRetentionMonthly" required min="1" max="120"></label>
                <div class="config-group-title"><span>Schutz und Prüfung</span><small>Verschlüsselung und automatischer Wiederherstellungstest</small></div>
                <label>Backup-Verschlüsselung<span class="field-help">Unverschlüsselte Backups enthalten sensible Daten im Klartext</span><select form="configForm" name="backupEncryptionEnabled" id="backupEncryptionEnabled" required><option value="true">Aktiviert</option><option value="false">Deaktiviert</option></select></label>
                <label>Automatischer Backup-Test<span class="field-help">Neuestes Backup isoliert mit temporärer Datenbank prüfen</span><select form="configForm" name="backupRehearsalEnabled" id="backupRehearsalEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Test-Wochentag<span class="field-help">1 = Montag, 7 = Sonntag</span><select form="configForm" name="backupRehearsalWeekday" id="backupRehearsalWeekday" required><option value="1">Montag</option><option value="2">Dienstag</option><option value="3">Mittwoch</option><option value="4">Donnerstag</option><option value="5">Freitag</option><option value="6">Samstag</option><option value="7">Sonntag</option></select></label>
                <label>Test-Uhrzeit<span class="field-help">Lokale Uhrzeit des Docker-Hosts</span><input form="configForm" type="time" name="backupRehearsalTime" id="backupRehearsalTime" required></label>
                <div class="config-actions"><button class="button primary" id="saveBackupAutomation" form="configForm" type="submit">Automatisierung speichern</button></div>
            </div>
            <div class="panel-subsection"><div class="panel-heading compact-heading"><div><p class="eyebrow">Externes Backup-Ziel</p><h3>SFTP</h3></div><span class="pill" id="sftpKeyStatus">Kein Schlüssel</span></div><div class="config-form backup-automation-form">
                <label>SFTP-Übertragung<span class="field-help">Erfolgreiche lokale Backups automatisch übertragen</span><select form="configForm" name="sftpEnabled" id="sftpEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Server<span class="field-help">Hostname oder IP-Adresse</span><input form="configForm" name="sftpHost" id="sftpHost" maxlength="255" placeholder="backup.example.net"></label>
                <label>Port<input form="configForm" type="number" name="sftpPort" id="sftpPort" min="1" max="65535" value="22"></label>
                <label>Benutzername<input form="configForm" name="sftpUsername" id="sftpUsername" maxlength="128"></label>
                <label>Zielverzeichnis<input form="configForm" name="sftpRemotePath" id="sftpRemotePath" maxlength="1024" placeholder="/backups/helenatrix"></label>
                <label>Host-Key-Fingerprint<span class="field-help">Bewusst bestätigter SHA256-Fingerprint des SFTP-Servers</span><input form="configForm" name="sftpHostKeySHA256" id="sftpHostKeySHA256" maxlength="128" placeholder="SHA256:..." readonly></label>
                <label>Zeitlimit in Sekunden<input form="configForm" type="number" name="sftpTimeoutSeconds" id="sftpTimeoutSeconds" min="1" max="300" value="15"></label>
                <label>Privater SSH-Schlüssel<span class="field-help">OpenSSH- oder PEM-Schlüssel ohne Passphrase, maximal 64 KiB</span><input type="file" id="sftpPrivateKey" accept=".pem,.key,text/plain,application/octet-stream"></label>
                <div class="config-actions"><button class="button secondary" id="discoverSftpHostKey" type="button">Hostschlüssel abrufen und bestätigen</button><button class="button secondary" id="uploadSftpKey" type="button">Schlüssel speichern</button><button class="button primary" id="testSftp" type="button">Verbindung testen</button></div>
            </div><p class="sensitive-note">Der abgerufene Hostschlüssel ist zunächst nicht vertrauenswürdig. Vergleichen Sie den Fingerprint über einen unabhängigen Kanal mit dem SFTP-Administrator und bestätigen Sie ihn erst danach. Jede spätere Änderung wird blockiert, bis der neue Schlüssel erneut bewusst bestätigt wurde. Der private Schlüssel wird nicht exportiert und nicht über die API ausgegeben.</p></div>
            <div class="panel-subsection"><div class="panel-heading compact-heading"><div><p class="eyebrow">Externes Backup-Ziel</p><h3>Eingebundener Netzwerkspeicher</h3></div><span class="pill" id="mountedBackupStatus">Nicht geprüft</span></div><div class="config-form backup-automation-form">
                <label>Automatische Kopie<span class="field-help">Erfolgreiche lokale Backups zusätzlich auf das eingebundene Ziel kopieren</span><select form="configForm" name="mountedBackupEnabled" id="mountedBackupEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label class="config-field-wide">Eingebundener Zielpfad<span class="field-help">Absoluter Mountpunkt innerhalb der Docker-Appliance</span><input form="configForm" name="mountedBackupPath" id="mountedBackupPath" required maxlength="1024" placeholder="/app/external-backups"></label>
                <label class="config-field-wide">Unterverzeichnis<span class="field-help">Optionaler Ordner innerhalb des eingebundenen Ziels · . = Hauptverzeichnis</span><input form="configForm" name="mountedBackupSubdirectory" id="mountedBackupSubdirectory" required maxlength="240" placeholder="."></label>
                <div class="config-actions"><button class="button primary" id="testMountedBackup" type="button">Speichern und Schreibzugriff testen</button></div>
            </div><p class="protocol-notice"><strong>SMB und NFS werden auf dem Host eingebunden.</strong> Helenatrix speichert keine SMB-/NFS-Zugangsdaten und führt selbst keinen Mount aus. Der konfigurierte Pfad muss für den Helenatrix-Dienst erreichbar und beschreibbar sein.</p></div>
            <p class="sensitive-note backup-host-note">Die Zeitplanung wird von der Docker-Appliance mit installiertem Helenatrix Host-Scheduler ausgeführt. Die Backup-Passphrase bleibt außerhalb der Weboberfläche geschützt.</p>
        </section>
        <section class="panel config-panel" data-config-view="tftp" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Netzwerk und Belastung</p><h2>TFTP-Einstellungen</h2></div><span class="history-hint">Änderungen werden direkt übernommen</span></div>
            <form class="config-form" id="configForm">
                <input type="hidden" name="storagePath" id="storagePath">
                <input type="hidden" name="uploadPath" id="uploadPath">
                <div class="config-group-title"><span>Dateizugriff</span><small>Storage-Zuordnung erfolgt über die geordneten ACL-Regeln unter „Dateien“</small></div>
                <div class="protocol-notice config-field-wide"><strong>Kein fester TFTP-Ordner:</strong> Die erste passende ACL-Regel erlaubt oder blockiert die Anfrage und bestimmt den verwendeten Storage. Ohne passenden Treffer wird die Anfrage immer blockiert.</div>
                <label>TFTP-Uploads<span class="field-help">WRQ-Anfragen global erlauben oder ablehnen</span><select name="uploadsEnabled" id="uploadsEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <div class="config-group-title"><span>Listener</span><small>Netzwerkschnittstelle und UDP-Port</small></div>
                <label>Bind-Adresse<span class="field-help">127.0.0.1 nur lokal · 0.0.0.0 alle IPv4-Schnittstellen</span><input name="listenAddress" id="listenAddress" required maxlength="64" placeholder="127.0.0.1"></label>
                <label>UDP-Port<span class="field-help">Standard-TFTP-Port: 69</span><input type="number" name="port" id="port" required min="1" max="65535"></label>
                <div class="config-group-title"><span>Transfers</span><small>Parallelität, Zeitlimits und Wiederholungen</small></div>
                <label>Maximale Verbindungen<span class="field-help">Gleichzeitige TFTP-Transfers, 1 bis 1000</span><input type="number" name="maxTransfers" id="maxTransfers" required min="1" max="1000"></label>
                <label>Maximale Transferdauer in Sekunden<span class="field-help">Gesamtdauer je Transfer · 0 = unbegrenzt · maximal 86400</span><input type="number" name="maxTransferSeconds" id="maxTransferSeconds" required min="0" max="86400"></label>
                <label>ACK-Timeout in Sekunden<span class="field-help">Wartezeit je Datenblock, 1 bis 255</span><input type="number" name="timeoutSeconds" id="timeoutSeconds" required min="1" max="255"></label>
                <label>Wiederholungen<span class="field-help">Erneute Sendeversuche bei Timeout, 1 bis 20</span><input type="number" name="retries" id="retries" required min="1" max="20"></label>
                <div class="config-group-title"><span>Bandbreite</span><small>Globale und verbindungsbezogene Downloadlimits</small></div>
                <label>Gesamte Downloadrate in MiB/s<span class="field-help">Gemeinsames Limit aller Transfers · 0 = unbegrenzt</span><input type="number" name="globalRateLimitMib" id="globalRateLimitMib" required min="0" max="10240"></label>
                <label>Downloadrate je Verbindung in MiB/s<span class="field-help">Limit pro einzelnem Client · 0 = unbegrenzt</span><input type="number" name="connectionRateLimitMib" id="connectionRateLimitMib" required min="0" max="10240"></label>
                <div class="config-actions"><button class="button primary" id="saveConfig" type="submit">Konfiguration speichern</button></div>
            </form>
        </section>
        <section class="panel ftp-config-panel" data-config-view="ftp" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Optionaler Dateidienst</p><h2>FTP- und FTPS-Einstellungen</h2></div><span class="status-label stopped" id="ftpServiceState">Status wird geprüft</span></div>
            <form class="config-form" id="ftpConfigForm">
                <div class="config-group-title"><span>Dienst</span><small>FTP ist standardmäßig deaktiviert · FTPS wird empfohlen</small></div>
                <label>Dienstkonfiguration<span class="field-help">Listener nach dem Speichern aktivieren oder deaktivieren</span><select name="enabled" id="ftpEnabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>TLS-Modus<span class="field-help">„Erforderlich“ erzwingt AUTH TLS und geschützte Datenkanäle</span><select name="tlsMode" id="ftpTLSMode" required><option value="required">TLS erforderlich</option><option value="optional">TLS optional</option><option value="disabled">Unverschlüsseltes FTP</option></select></label>
                <div class="config-group-title"><span>Netzwerk</span><small>TCP-Steuerkanal und passiver Datenportbereich</small></div>
                <label>Bind-Adresse<span class="field-help">0.0.0.0 stellt den Dienst auf allen IPv4-Schnittstellen bereit</span><input name="listenAddress" id="ftpListenAddress" required maxlength="64" placeholder="0.0.0.0"></label>
                <label>FTP-Port<span class="field-help">Standard für FTP und explizites FTPS: TCP 21</span><input type="number" name="port" id="ftpPort" required min="1" max="65535"></label>
                <label>Erster passiver Port<span class="field-help">Beginn des in Firewall und Docker freizugebenden Bereichs</span><input type="number" name="passivePortStart" id="ftpPassivePortStart" required min="1" max="65535"></label>
                <label>Letzter passiver Port<span class="field-help">Ende des passiven Portbereichs</span><input type="number" name="passivePortEnd" id="ftpPassivePortEnd" required min="1" max="65535"></label>
                <label class="config-field-wide">Öffentliche PASV-Adresse<span class="field-help">Optional: öffentliche IPv4-Adresse hinter NAT; innerhalb des LAN leer lassen</span><input name="publicHost" id="ftpPublicHost" maxlength="64" placeholder="203.0.113.10"></label>
                <div class="config-group-title"><span>TLS-Zertifikat</span><small>Absolute Pfade auf dem Host beziehungsweise im Container</small></div>
                <label class="config-field-wide">Zertifikatsdatei<span class="field-help">PEM-Zertifikat oder vollständige Zertifikatskette</span><input name="certificatePath" id="ftpCertificatePath" maxlength="1024" placeholder="/app/config/tls/ftp.crt"></label>
                <label class="config-field-wide">Privater Schlüssel<span class="field-help">PEM-Schlüssel; nur für das Dienstkonto lesbar speichern</span><input name="privateKeyPath" id="ftpPrivateKeyPath" maxlength="1024" placeholder="/app/config/tls/ftp.key"></label>
                <div class="config-group-title"><span>Grenzwerte</span><small>Verbindungen und Zeitlimits</small></div>
                <label>Maximale Verbindungen<span class="field-help">Gleichzeitige FTP-Steuerverbindungen, 1 bis 1000</span><input type="number" name="maxConnections" id="ftpMaxConnections" required min="1" max="1000"></label>
                <label>Maximale Dateigröße in MiB<span class="field-help">Obergrenze je FTP-Upload; Standard 1024 MiB</span><input type="number" name="maxFileSizeMib" id="ftpMaxFileSizeMib" required min="1" max="1048576"></label>
                <label>Leerlaufzeit in Sekunden<span class="field-help">Inaktive Sitzungen nach 10 bis 86400 Sekunden trennen</span><input type="number" name="idleSeconds" id="ftpIdleSeconds" required min="10" max="86400"></label>
                <label>Verbindungszeit in Sekunden<span class="field-help">Zeitlimit beim Aufbau passiver Datenverbindungen</span><input type="number" name="connectionSeconds" id="ftpConnectionSeconds" required min="5" max="300"></label>
                <div class="config-group-title"><span>Anmeldeschutz</span><small>IP-basierte Begrenzung fehlgeschlagener Anmeldungen</small></div>
                <label>Fehlversuche<span class="field-help">Zulässige Fehler innerhalb des Zeitfensters</span><input type="number" name="loginMaxAttempts" id="ftpLoginMaxAttempts" required min="1" max="100"></label>
                <label>Zeitfenster in Sekunden<span class="field-help">Standard: 300 Sekunden</span><input type="number" name="loginWindowSeconds" id="ftpLoginWindowSeconds" required min="10" max="86400"></label>
                <label>Sperrdauer in Sekunden<span class="field-help">Standard: 900 Sekunden; gilt je Client-IP</span><input type="number" name="loginBlockSeconds" id="ftpLoginBlockSeconds" required min="10" max="604800"></label>
                <div class="config-actions"><button class="button primary" id="saveFTPConfig" type="submit">FTP-Konfiguration speichern</button></div>
            </form>
            <div class="panel-subsection ftp-certificate-section">
                <div class="panel-heading compact-heading"><div><p class="eyebrow">Transportverschlüsselung</p><h3>FTPS-Zertifikat</h3></div><span class="pill" id="ftpCertificateState">Nicht eingerichtet</span></div>
                <div class="ftp-certificate-summary" id="ftpCertificateSummary"><p>Noch kein Zertifikat eingerichtet.</p></div>
                <div class="config-form ftp-certificate-actions">
                    <div class="config-group-title"><span>Selbstsigniertes Zertifikat</span><small>Für Lab und internen Betrieb; Clients müssen ihm gezielt vertrauen</small></div>
                    <label class="config-field-wide">DNS-Namen und IP-Adressen<span class="field-help">Kommagetrennt, beispielsweise ftp.example.local, 192.0.2.8</span><input id="ftpCertificateNames" maxlength="1024" placeholder="localhost, 127.0.0.1"></label>
                    <label>Gültigkeit in Tagen<span class="field-help">1 bis 825 Tage</span><input type="number" id="ftpCertificateDays" min="1" max="825" value="365"></label>
                    <div class="config-actions"><button class="button secondary" id="generateFTPCertificate" type="button">Zertifikat erzeugen</button></div>
                    <div class="config-group-title"><span>Vorhandenes Zertifikat</span><small>PEM-Zertifikat und passender privater PEM-Schlüssel</small></div>
                    <label>Zertifikat<span class="field-help">.crt oder .pem, maximal 1 MiB</span><input type="file" id="ftpCertificateFile" accept=".crt,.cer,.pem,application/x-pem-file"></label>
                    <label>Privater Schlüssel<span class="field-help">.key oder .pem, maximal 1 MiB</span><input type="file" id="ftpPrivateKeyFile" accept=".key,.pem,application/x-pem-file"></label>
                    <div class="config-actions"><button class="button secondary" id="importFTPCertificate" type="button">Zertifikat importieren</button></div>
                </div>
                <p class="sensitive-note">Der private Schlüssel wird ausschließlich im geschützten Konfigurationsverzeichnis gespeichert, nicht angezeigt und nie in einer REST-Antwort zurückgegeben. Ein selbstsigniertes Zertifikat ersetzt keine kontrollierte Vertrauensverteilung.</p>
            </div>
            <div class="service-control ftp-service-control">
                <div><strong>FTP/FTPS-Listener</strong><p>Beim Neustart werden bestehende FTP-Sitzungen beendet. TFTP, Weboberfläche und REST-API bleiben erreichbar.</p></div>
                <div class="service-buttons"><button class="button primary" id="startFTPService" type="button">Starten</button><button class="button secondary" id="stopFTPService" type="button">Stoppen</button><button class="button secondary" id="restartFTPService" type="button">Neu starten</button></div>
            </div>
        </section>
        <section class="panel ftp-users-panel" data-config-view="ftp" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Getrennte Zugangsdaten</p><h2>FTP-Benutzer</h2></div><span class="history-hint" id="ftpUserCount">0 Konten</span></div>
            <form class="config-form ftp-user-form" id="ftpUserForm">
                <label>Benutzername<input name="username" id="ftpUsername" required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._-]{0,63}" autocomplete="off"></label>
                <label>Passwort<span class="field-help">Mindestens 12 Zeichen; beim Bearbeiten leer lassen, um es beizubehalten</span><input type="password" name="password" id="ftpPassword" minlength="12" maxlength="128" autocomplete="new-password"></label>
                <label class="config-field-wide">Datei-Storage<span class="field-help">Zentral unter „Dateien“ verwalteter Speicherbereich für FTP, FTPS und SFTP</span><select name="storageId" id="ftpStorage" required><option value="">Storages werden geladen …</option></select><input type="hidden" name="root" id="ftpRoot"></label>
                <label>Download<span class="field-help">Dateien auflisten und herunterladen</span><select name="canRead" id="ftpCanRead"><option value="true">Erlaubt</option><option value="false">Gesperrt</option></select></label>
                <label>Upload<span class="field-help">Dateien anlegen, ändern und löschen</span><select name="canWrite" id="ftpCanWrite"><option value="false">Gesperrt</option><option value="true">Erlaubt</option></select></label>
                <label>Status<select name="enabled" id="ftpUserEnabled"><option value="true">Aktiv</option><option value="false">Deaktiviert</option></select></label>
                <div class="config-actions"><button class="button primary" id="saveFTPUser" type="submit">FTP-Benutzer speichern</button><button class="button secondary hidden" id="cancelFTPUserEdit" type="button">Abbrechen</button></div>
            </form>
            <div class="table-wrap"><table><thead><tr><th>Benutzer</th><th>Datei-Storage</th><th>Rechte</th><th>Status</th><th>Aktion</th></tr></thead><tbody id="ftpUserRows"><tr><td colspan="5" class="empty-state">FTP-Benutzer werden geladen.</td></tr></tbody></table></div>
        </section>
        <section class="panel" data-config-view="sftp-service" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Verschlüsselter Dateidienst</p><h2>SFTP-Einstellungen</h2></div><span class="status-label stopped" id="sftpServiceState">Status wird geprüft</span></div>
            <form class="config-form" id="sftpServiceForm">
                <div class="config-group-title"><span>Dienst</span><small>SFTP läuft über SSH und ist standardmäßig deaktiviert</small></div>
                <label>Dienstkonfiguration<span class="field-help">Listener nach dem Speichern aktivieren oder deaktivieren</span><select name="enabled" required><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Bind-Adresse<span class="field-help">0.0.0.0 stellt SFTP auf allen IPv4-Schnittstellen bereit</span><input name="listenAddress" required maxlength="64" placeholder="0.0.0.0"></label>
                <label>TCP-Port<span class="field-help">Standard SFTP/SSH: 22 · bei Docker neben Host-SSH beispielsweise 2222 verwenden</span><input type="number" name="port" required min="1" max="65535"></label>
                <label>Maximale Verbindungen<span class="field-help">Gleichzeitige SFTP-Verbindungen, 1 bis 1000</span><input type="number" name="maxConnections" required min="1" max="1000"></label>
                <label>Sitzungszeitlimit in Sekunden<span class="field-help">Verbindungen nach spätestens 10 bis 86400 Sekunden trennen</span><input type="number" name="idleSeconds" required min="10" max="86400"></label>
                <label class="config-field-wide">Hostschlüssel<span class="field-help">Wird geschützt im persistenten Konfigurationsvolume gespeichert und nicht über die Oberfläche ersetzt</span><input name="hostKeyPath" readonly></label>
                <div class="config-actions"><button class="button primary" type="submit">SFTP-Konfiguration speichern</button></div>
            </form>
            <div class="panel-subsection"><div class="panel-heading compact-heading"><div><p class="eyebrow">Serveridentität</p><h3>SSH-Hostschlüssel</h3></div><span class="pill" id="sftpFingerprint">Wird geladen</span></div><p class="sensitive-note">Clients sollten den SHA-256-Fingerprint beim ersten Verbindungsaufbau kontrollieren. Ein geänderter Fingerprint kann auf eine Neuinstallation oder einen unerwarteten Server hinweisen.</p></div>
            <div class="service-control"><div><strong>SFTP-Listener</strong><p>Die bestehenden FTP/FTPS-Transferkonten gelten auch für SFTP. Auf Docker-Hosts mit SSH sollte ein freier Port wie 2222 gewählt werden.</p></div><div class="service-buttons"><button class="button primary" id="startSFTPService" type="button">Starten</button><button class="button secondary" id="stopSFTPService" type="button">Stoppen</button><button class="button secondary" id="restartSFTPService" type="button">Neu starten</button></div></div>
        </section>
        <section class="panel access-panel" data-config-view="access" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Netzwerksicherheit</p><h2>Kompatible TFTP-Regeln</h2></div><span class="history-hint">Neue Regeln unter Dateien verwalten</span></div>
            <div class="access-editor">
                <div class="access-toolbar">
                    <label>Standardaktion<span class="field-help">Aus Sicherheitsgründen nicht änderbar</span><select form="configForm" name="accessDefault" id="accessDefault" required><option value="deny">Ohne Treffer immer sperren</option></select></label>
                    <button class="button primary" id="addAccessRule" type="button">Regel hinzufügen</button>
                </div>
                <div class="access-rule-header" aria-hidden="true"><span></span><span>Name</span><span>IP-Adresse oder CIDR</span><span>Richtung</span><span>Zugriff</span><span>Aktionen</span></div>
                <div class="access-rule-list" id="accessRuleList"></div>
                <p class="access-empty" id="accessRuleEmpty">Keine individuellen Regeln vorhanden. Die Standardaktion gilt für alle Clients.</p>
                <p class="access-help">Regeln werden je Übertragungsrichtung von oben nach unten geprüft. Zeilen lassen sich am Griff ziehen oder mit den Pfeiltasten verschieben.</p>
                <div class="access-save-actions"><button class="button primary" id="saveAccessRules" form="configForm" type="submit">Zugriffsregeln speichern</button></div>
            </div>
            <template id="accessRuleTemplate">
                <div class="access-rule-row">
                    <button class="access-drag-handle" type="button" draggable="true" aria-label="Regel verschieben" title="Ziehen, um die Regel zu verschieben">↕</button>
                    <label><span class="access-mobile-label">Name</span><input class="access-rule-name" form="configForm" aria-label="Name" maxlength="120" placeholder="z. B. Standort Hamburg"></label>
                    <label><span class="access-mobile-label">IP-Adresse oder CIDR</span><input class="access-rule-network" form="configForm" aria-label="IP-Adresse oder CIDR" required maxlength="64" spellcheck="false" placeholder="192.0.2.0/24"></label>
                    <label><span class="access-mobile-label">Richtung</span><select class="access-rule-direction" form="configForm" aria-label="Richtung" required><option value="both">Upload und Download</option><option value="download">Nur Download</option><option value="upload">Nur Upload</option></select></label>
                    <label><span class="access-mobile-label">Zugriff</span><select class="access-rule-action" form="configForm" aria-label="Zugriff" required><option value="allow">Allow</option><option value="deny">Deny</option></select></label>
                    <div class="access-rule-actions">
                        <button class="access-order-button access-move-up" type="button" aria-label="Regel nach oben verschieben" title="Nach oben">↑</button>
                        <button class="access-order-button access-move-down" type="button" aria-label="Regel nach unten verschieben" title="Nach unten">↓</button>
                        <button class="access-delete-button" type="button" aria-label="Regel löschen" title="Regel löschen">×</button>
                    </div>
                </div>
            </template>
        </section>
        <section class="panel syslog-panel" data-config-view="integration" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Zentrale Protokollierung</p><h2>Syslog-Weiterleitung</h2></div><span class="history-hint">RFC 5424 · UDP oder TCP</span></div>
            <div class="config-form syslog-form">
                <label>Weiterleitung<span class="field-help">Alle TFTP-, REST- und Web-Audit-Ereignisse weiterleiten</span><select form="configForm" name="syslogEnabled" id="syslogEnabled"><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>Syslog-Server<span class="field-help">IP-Adresse oder DNS-Name des zentralen Logservers</span><input form="configForm" name="syslogAddress" id="syslogAddress" maxlength="253" placeholder="192.0.2.10"></label>
                <label>Syslog-Port<span class="field-help">Standardport: 514</span><input form="configForm" type="number" name="syslogPort" id="syslogPort" required min="1" max="65535"></label>
                <label>Transport<span class="field-help">UDP ist verbindungslos · TCP bestätigt die Verbindung</span><select form="configForm" name="syslogProtocol" id="syslogProtocol" required><option value="udp">UDP</option><option value="tcp">TCP</option></select></label>
                <label>Facility<span class="field-help">Empfohlen: Local0</span><select form="configForm" name="syslogFacility" id="syslogFacility" required><?php for ($facility = 16; $facility <= 23; $facility++): ?><option value="<?= $facility ?>">Local<?= $facility - 16 ?></option><?php endfor; ?></select></label>
                <div class="config-actions"><button class="button secondary" id="testSyslog" type="button">Speichern und Syslog testen</button></div>
            </div>
        </section>
        <section class="panel" data-config-view="integration" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Betriebsüberwachung</p><h2>Zeit, Speicher und Zertifikate</h2></div><span class="pill" id="operationsState">Noch nicht geprüft</span></div>
            <div class="config-form backup-automation-form">
                <label>Zeitabweichung prüfen<span class="field-help">Vergleicht die Systemzeit per SNTP</span><select form="configForm" name="timeCheckEnabled" id="timeCheckEnabled"><option value="false">Deaktiviert</option><option value="true">Aktiviert</option></select></label>
                <label>NTP-/SNTP-Server<span class="field-help">Interner Zeitserver oder DNS-Name</span><input form="configForm" name="timeServer" id="timeServer" maxlength="253" placeholder="ntp.example.local"></label>
                <label>NTP-Port<span class="field-help">Standard: UDP 123</span><input form="configForm" type="number" name="timePort" id="timePort" min="1" max="65535" value="123"></label>
                <label>Maximale Abweichung<span class="field-help">Sekunden bis zur Alarmierung</span><input form="configForm" type="number" name="maxClockDriftSeconds" id="maxClockDriftSeconds" min="1" max="86400" value="60"></label>
                <label>Speicherwarnung<span class="field-help">Warnung unterhalb des freien Anteils in Prozent</span><input form="configForm" type="number" name="diskWarningPercent" id="diskWarningPercent" min="1" max="99" value="10"></label>
                <label>Zertifikatswarnung<span class="field-help">Tage vor Ablauf des FTPS-Zertifikats</span><input form="configForm" type="number" name="certificateWarningDays" id="certificateWarningDays" min="1" max="3650" value="30"></label>
                <div class="config-actions"><button class="button secondary" id="checkOperations" type="button">Betriebsstatus prüfen</button></div>
            </div>
        </section>
        <section class="panel service-control-panel" data-config-view="tftp" hidden>
            <div class="panel-heading"><div><p class="eyebrow">Dienststeuerung</p><h2>TFTP-Dienst steuern</h2></div><span class="status-label" id="serviceState">Status wird geprüft</span></div>
            <div class="service-control">
                <div><strong>UDP-Listener</strong><p>Beim Stoppen wird nur der TFTP-Listener geschlossen. Weboberfläche und REST-API bleiben erreichbar, damit der Dienst jederzeit wieder gestartet werden kann.</p></div>
                <div class="service-buttons">
                    <button class="button primary" id="startService" type="button">TFTP-Dienst starten</button>
                    <button class="button secondary" id="stopService" type="button">TFTP-Dienst stoppen</button>
                    <button class="button secondary" id="restartService" type="button">Neu starten</button>
                </div>
            </div>
        </section>
        <section class="panel info-panel" data-config-view="general">
            <div class="panel-heading"><div><p class="eyebrow">Sicherheit</p><h2>Hinweise</h2></div></div>
            <div class="config-notes">
                <p><strong>Port 69:</strong> Unter Linux und in Containern werden für privilegierte Ports passende Rechte beziehungsweise Capabilities benötigt.</p>
                <p><strong>Bind-Adresse:</strong> Mit 0.0.0.0 wird TFTP im Netzwerk erreichbar. Firewall und Netzwerkfreigaben müssen dazu passen.</p>
                <p><strong>TFTP-Uploads:</strong> Uploads sind standardmäßig deaktiviert, werden getrennt gespeichert und überschreiben keine vorhandenen Dateien. Pro Datei gilt ein Limit von 1 GiB.</p>
                <p><strong>Downloadlimits:</strong> Beide Werte gelten gleichzeitig. Das Gesamtlimit wird zwischen allen aktiven Verbindungen geteilt; 0 deaktiviert das jeweilige Limit.</p>
            </div>
        </section>
    </main>
</div>
<script>window.HELENATRIX_CONFIG = { apiBase: <?= json_encode($apiBase, JSON_UNESCAPED_SLASHES) ?>, csrfToken: <?= json_encode(csrfToken()) ?>, httpPort: <?= (int) (getenv('HELENATRIX_HTTP_PORT') ?: 80) ?>, httpsPort: <?= (int) (getenv('HELENATRIX_HTTPS_PORT') ?: 443) ?> };</script>
<script src="assets/connection-status.js?v=20260813-1" defer></script>
<script src="assets/config-page.js?v=20260915-1" defer></script>
<script src="assets/ftp-config-page.js?v=20260822-2" defer></script>
<script src="assets/sftp-service-page.js?v=20260825-1" defer></script>
<script src="assets/sso-config-page.js?v=20260823-2" defer></script>
</body>
</html>
