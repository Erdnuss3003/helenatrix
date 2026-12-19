(() => {
    'use strict';

    const language = document.documentElement.lang === 'en' ? 'en' : 'de';
    const exact = {
        'Helenatrix Startseite': 'Helenatrix home', 'Hauptnavigation': 'Main navigation',
        'Dateien': 'Files', 'Benutzer': 'Users', 'Konfiguration': 'Configuration',
        'Verbindung wird geprüft': 'Checking connection', 'API verbunden': 'API connected', 'API nicht erreichbar': 'API unavailable',
        'Noch nicht aktualisiert': 'Not updated yet', 'Aktualisieren': 'Refresh', 'Abmelden': 'Sign out', 'Zum Dashboard': 'Back to dashboard',
        'Systemübersicht': 'System overview', 'TFTP-Dienst': 'TFTP service', 'Prüfe …': 'Checking …', 'Adresse wird geladen': 'Loading address',
        'Aktive Transfers': 'Active transfers', 'Live aktualisiert': 'Live updates', 'Abgeschlossen': 'Completed', 'Aktuelle Historie': 'Current history',
        'Bereitgestellte Dateien': 'Available files', 'Betriebsbereit': 'Ready', 'Gestoppt': 'Stopped', 'Nicht gebunden': 'Not bound',
        'Übertragungen': 'Transfers', 'Live-Transfers': 'Live transfers', 'Datei': 'File', 'Status': 'Status', 'Fortschritt': 'Progress',
        'Geschwindigkeit': 'Speed', 'Gestartet': 'Started', 'Live-Transfers werden geladen …': 'Loading live transfers …',
        'Transferhistorie': 'Transfer history', 'Letzte Transfers': 'Recent transfers', 'Abgeschlossen und fehlgeschlagen': 'Completed and failed',
        'Übertragen': 'Transferred', 'Transferhistorie wird geladen …': 'Loading transfer history …', 'Derzeit keine aktiven Transfers.': 'There are currently no active transfers.',
        'Noch keine abgeschlossenen Transfers vorhanden.': 'No completed transfers yet.', 'Aktiv': 'Active', 'Fertig': 'Completed', 'Fehler': 'Error',
        'TFTP-Speicher': 'TFTP storage', 'Dateiverwaltung': 'File management', 'Datei bereitstellen': 'Provide file', 'Upload': 'Upload',
        'Maximal 1 GB je Datei': 'Maximum 1 GB per file', 'Dateien hier ablegen': 'Drop files here', 'oder klicken, um Dateien auszuwählen': 'or click to select files',
        'Dateien werden geladen …': 'Loading files …', 'Keine Dateien im TFTP-Speicher.': 'No files in TFTP storage.',
        'Herunterladen': 'Download', 'Umbenennen': 'Rename', 'Löschen': 'Delete', 'Neuer Dateiname:': 'New filename:',
        'Wartet …': 'Waiting …', 'Wird gespeichert …': 'Saving …', 'Netzwerkfehler': 'Network error',
		'Helenatrix-Speicher': 'Helenatrix storage', 'Aktiver Bereich': 'Active area', 'Storage auswählen': 'Select storage',
		'Speicherziele': 'Storage targets', 'Storages verwalten': 'Manage storages', 'Storage hinzufügen': 'Add storage',
		'Serverpfad': 'Server path', 'Optionen': 'Options', 'Aktion': 'Action', 'Schreibgeschützt': 'Read-only', 'Überschreiben': 'Overwrite',
		'Netzwerkzugriff': 'Network access', 'Protokollübergreifende ACLs': 'Cross-protocol ACLs', 'Regel hinzufügen': 'Add rule',
		'Standardaktion': 'Default action', 'Storages und Regeln speichern': 'Save storages and rules', 'Priorität / Name': 'Priority / name',
		'IP / Storage': 'IP / storage', 'Protokoll / Vorgang': 'Protocol / operation', 'Zugriff': 'Access',
		'Download-Storage': 'Download storage', 'Upload-Storage': 'Upload storage', 'Datei-Storage': 'File storage',
		'Zentral unter „Dateien“ verwalteter Speicherbereich für FTP, FTPS und SFTP': 'Storage area centrally managed under “Files” for FTP, FTPS and SFTP',
        'TFTP-Dienst': 'TFTP service', 'Sprache und Darstellung': 'Language and display', 'Oberflächensprache': 'Interface language',
        'Sprache': 'Language', 'Deutsch': 'German', 'Englisch': 'English', 'Sprache speichern': 'Save language',
        'Die gewählte Sprache gilt für die gesamte Weboberfläche und bleibt auf diesem Browser gespeichert.': 'The selected language applies to the entire web interface and is saved in this browser.',
        'Netzwerk und Belastung': 'Network and load', 'TFTP-Einstellungen': 'TFTP settings', 'Änderungen werden direkt übernommen': 'Changes are applied immediately',
        'Speicherpfad': 'Storage path', 'Lokaler Ordner für alle über TFTP bereitgestellten Dateien': 'Local folder for all files provided through TFTP',
        'TFTP-Uploadpfad': 'TFTP upload path', 'Separater lokaler Ordner für Dateien, die Clients per TFTP hochladen': 'Separate local folder for files uploaded by clients via TFTP',
        'TFTP-Uploads': 'TFTP uploads', 'WRQ-Anfragen global erlauben oder ablehnen': 'Globally allow or reject WRQ requests',
        'Speicherpfad ändern': 'Change storage path', 'Vorhandene Dateien übernehmen?': 'Move existing files?',
        'Die Dateien können in den neuen Speicherpfad verschoben und anschließend aus dem bisherigen Pfad entfernt werden.': 'The files can be moved to the new storage path and then removed from the previous path.',
        'Dateien verschieben': 'Move files', 'Pfad ohne Dateien ändern': 'Change path without files', 'Abbrechen': 'Cancel',
        'Vorhandene Dateien in den neuen Speicherpfad verschieben und aus dem bisherigen entfernen?': 'Move existing files to the new storage path and remove them from the previous one?',
        'Bind-Adresse': 'Bind address', '127.0.0.1 nur lokal · 0.0.0.0 alle IPv4-Schnittstellen': '127.0.0.1 local only · 0.0.0.0 all IPv4 interfaces',
        'UDP-Port': 'UDP port', 'Standard-TFTP-Port: 69': 'Default TFTP port: 69', 'Maximale Verbindungen': 'Maximum connections',
        'Gleichzeitige TFTP-Transfers, 1 bis 1000': 'Concurrent TFTP transfers, 1 to 1000', 'ACK-Timeout in Sekunden': 'ACK timeout in seconds',
        'Maximale Transferdauer in Sekunden': 'Maximum transfer duration in seconds', 'Gesamtdauer je Transfer · 0 = unbegrenzt · maximal 86400': 'Total duration per transfer · 0 = unlimited · maximum 86400',
        'Wartezeit je Datenblock, 1 bis 255': 'Wait time per data block, 1 to 255', 'Wiederholungen': 'Retries',
        'Erneute Sendeversuche bei Timeout, 1 bis 20': 'Retry attempts after timeout, 1 to 20', 'Gesamte Downloadrate in MiB/s': 'Total download rate in MiB/s',
        'Gemeinsames Limit aller Transfers · 0 = unbegrenzt': 'Shared limit for all transfers · 0 = unlimited', 'Downloadrate je Verbindung in MiB/s': 'Download rate per connection in MiB/s',
        'Limit pro einzelnem Client · 0 = unbegrenzt': 'Limit per individual client · 0 = unlimited', 'Konfiguration speichern': 'Save configuration',
        'Dienststeuerung': 'Service control', 'TFTP-Dienst steuern': 'Control TFTP service', 'Status wird geprüft': 'Checking status', 'UDP-Listener': 'UDP listener',
        'Beim Stoppen wird nur der TFTP-Listener geschlossen. Weboberfläche und REST-API bleiben erreichbar, damit der Dienst jederzeit wieder gestartet werden kann.': 'Stopping only closes the TFTP listener. The web interface and REST API remain available so the service can be started again at any time.',
        'TFTP-Dienst starten': 'Start TFTP service', 'TFTP-Dienst stoppen': 'Stop TFTP service', 'Neu starten': 'Restart',
        'Sicherheit': 'Security', 'Hinweise': 'Notes', 'Port 69:': 'Port 69:', 'Bind-Adresse:': 'Bind address:', 'TFTP-Uploads:': 'TFTP uploads:', 'Downloadlimits:': 'Download limits:',
        'Unter Linux und in Containern werden für privilegierte Ports passende Rechte beziehungsweise Capabilities benötigt.': 'On Linux and in containers, privileged ports require appropriate permissions or capabilities.',
        'Mit 0.0.0.0 wird TFTP im Netzwerk erreichbar. Firewall und Netzwerkfreigaben müssen dazu passen.': 'Using 0.0.0.0 makes TFTP reachable on the network. Firewall and network rules must allow it.',
        'Uploads sind standardmäßig deaktiviert, werden getrennt gespeichert und überschreiben keine vorhandenen Dateien. Pro Datei gilt ein Limit von 1 GiB.': 'Uploads are disabled by default, stored separately, and never overwrite existing files. Each file is limited to 1 GiB.',
        'Beide Werte gelten gleichzeitig. Das Gesamtlimit wird zwischen allen aktiven Verbindungen geteilt; 0 deaktiviert das jeweilige Limit.': 'Both values apply simultaneously. The total limit is shared between all active connections; 0 disables the respective limit.',
        'Systemverwaltung': 'System administration', 'Benutzerverwaltung': 'User management', 'Neues Konto': 'New account', 'Benutzer anlegen': 'Create user',
        'Anzeigename': 'Display name', 'Benutzername': 'Username', 'Initiales Passwort': 'Initial password', 'Typ': 'Type', 'Administrator': 'Administrator',
        'Konten': 'Accounts', 'Einträge': 'entries', 'Letzte Anmeldung': 'Last login', 'Passwort ändern': 'Change password', 'Aktion': 'Action',
        'Speichern': 'Save', 'Deaktiviert': 'Disabled', 'Neues Passwort': 'New password', 'Ändern': 'Change', 'Deaktivieren': 'Disable', 'Aktivieren': 'Enable', 'Löschen': 'Delete',
        'Nachvollziehbarkeit': 'Traceability', 'Audit-Protokoll': 'Audit log', 'Letzte 100 Ereignisse': 'Last 100 events', 'Zeit': 'Time', 'Ziel': 'Target', 'IP-Adresse': 'IP address',
        'Geschützter Bereich': 'Protected area', 'Anmelden': 'Sign in', 'Passwort': 'Password', 'Ersteinrichtung': 'Initial setup', 'Willkommen': 'Welcome',
        'Administrator anlegen': 'Create administrator', 'Dieser Benutzer erhält Zugriff auf die System- und Benutzerverwaltung.': 'This user receives access to system and user administration.',
        'Passwort bestätigen': 'Confirm password', 'Einrichtung abschließen': 'Complete setup'
        , 'Status nicht verfügbar': 'Status unavailable', 'Konfiguration wurde gespeichert und auf den TFTP-Dienst angewendet.': 'Configuration was saved and applied to the TFTP service.',
        'TFTP-Dienst wurde erfolgreich gestartet.': 'TFTP service started successfully.', 'TFTP-Dienst wurde gestoppt.': 'TFTP service stopped.',
        'TFTP-Dienst wurde erfolgreich neu gestartet.': 'TFTP service restarted successfully.',
        'TFTP-Dienst jetzt stoppen? Weboberfläche und REST-API bleiben erreichbar.': 'Stop the TFTP service now? The web interface and REST API remain available.',
        'TFTP-Dienst jetzt neu starten?': 'Restart the TFTP service now?',
        'Die Sitzung ist abgelaufen. Bitte erneut versuchen.': 'The session has expired. Please try again.',
        'Zu viele Versuche. Bitte kurz warten.': 'Too many attempts. Please wait a moment.', 'Benutzername oder Passwort ist falsch.': 'Username or password is incorrect.',
        'Ungültige oder abgelaufene Sitzung.': 'Invalid or expired session.', 'Benutzer wurde angelegt.': 'User was created.',
        'Benutzertyp wurde geändert.': 'User type was changed.', 'Kontostatus wurde geändert.': 'Account status was changed.', 'Passwort wurde geändert.': 'Password was changed.',
        'Benutzer wurde dauerhaft gelöscht.': 'User was permanently deleted.', 'Das eigene Konto kann nicht gelöscht werden.': 'You cannot delete your own account.',
        'Der letzte aktive Administrator kann nicht gelöscht werden.': 'The last active administrator cannot be deleted.',
        'Benutzer „{username}“ dauerhaft löschen? Diese Aktion kann nicht rückgängig gemacht werden.': 'Permanently delete user “{username}”? This action cannot be undone.'
        , 'Zentrale Protokollierung': 'Central logging', 'Syslog-Weiterleitung': 'Syslog forwarding', 'Weiterleitung': 'Forwarding',
        'Alle TFTP-, REST- und Web-Audit-Ereignisse weiterleiten': 'Forward all TFTP, REST and web audit events',
        'Syslog-Server': 'Syslog server', 'IP-Adresse oder DNS-Name des zentralen Logservers': 'IP address or DNS name of the central log server',
        'Syslog-Port': 'Syslog port', 'Standardport: 514': 'Default port: 514', 'Transport': 'Transport',
        'UDP ist verbindungslos · TCP bestätigt die Verbindung': 'UDP is connectionless · TCP confirms the connection',
        'Empfohlen: Local0': 'Recommended: Local0', 'Aktiviert': 'Enabled', 'Speichern und Syslog testen': 'Save and test Syslog',
        'Syslog-Weiterleitung muss für den Test aktiviert sein.': 'Syslog forwarding must be enabled for the test.',
        'Syslog-Testnachricht wurde erfolgreich gesendet.': 'Syslog test message was sent successfully.'
        , 'Live-Monitoring': 'Live monitoring', 'Ressourcenauslastung': 'Resource usage', 'TFTP-Go-Dienst · letzte 5 Minuten': 'TFTP Go service · last 5 minutes',
        'CPU-Auslastung': 'CPU usage', 'Go-Dienst': 'Go service', 'Arbeitsspeicher': 'Memory', 'Aktuell belegt': 'Currently in use',
        'TFTP-Netzwerk': 'TFTP network', 'Ausgehend': 'Outbound',
    };
    Object.assign(exact, {
        'FTP / FTPS': 'FTP / FTPS', 'Dienst und Konten': 'Service and accounts',
        'Optionaler Dateidienst': 'Optional file service', 'FTP- und FTPS-Einstellungen': 'FTP and FTPS settings',
        'Dienstkonfiguration': 'Service configuration', 'TLS-Modus': 'TLS mode', 'TLS erforderlich': 'TLS required', 'TLS optional': 'TLS optional', 'Unverschlüsseltes FTP': 'Unencrypted FTP',
        'FTP-Port': 'FTP port', 'Erster passiver Port': 'First passive port', 'Letzter passiver Port': 'Last passive port', 'Öffentliche PASV-Adresse': 'Public PASV address',
        'TLS-Zertifikat': 'TLS certificate', 'Zertifikatsdatei': 'Certificate file', 'Privater Schlüssel': 'Private key',
        'Maximale Dateigröße in MiB': 'Maximum file size in MiB', 'Grenzwerte': 'Limits', 'Anmeldeschutz': 'Login protection',
        'Fehlversuche': 'Failed attempts', 'Zeitfenster in Sekunden': 'Window in seconds', 'Sperrdauer in Sekunden': 'Block duration in seconds',
        'FTP-Konfiguration speichern': 'Save FTP configuration', 'FTP/FTPS-Listener': 'FTP/FTPS listener', 'Starten': 'Start', 'Stoppen': 'Stop',
        'Transportverschlüsselung': 'Transport encryption', 'FTPS-Zertifikat': 'FTPS certificate', 'Nicht eingerichtet': 'Not configured',
        'Selbstsigniertes Zertifikat': 'Self-signed certificate', 'DNS-Namen und IP-Adressen': 'DNS names and IP addresses', 'Gültigkeit in Tagen': 'Validity in days',
        'Zertifikat erzeugen': 'Generate certificate', 'Vorhandenes Zertifikat': 'Existing certificate', 'Zertifikat': 'Certificate', 'Zertifikat importieren': 'Import certificate',
        'Getrennte Zugangsdaten': 'Separate credentials', 'FTP-Benutzer': 'FTP users', 'Wurzelverzeichnis': 'Root directory', 'FTP-Benutzer speichern': 'Save FTP user',
        'Upload': 'Upload', 'Erlaubt': 'Allowed', 'Gesperrt': 'Blocked', 'Bearbeiten': 'Edit', 'Konten': 'Accounts',
        'Noch kein FTPS-Zertifikat eingerichtet.': 'No FTPS certificate has been configured yet.', 'Selbstsigniert': 'Self-signed', 'CA-signiert': 'CA-signed',
        'Läuft bald ab': 'Expires soon', 'Gültig': 'Valid', 'Abgelaufen': 'Expired', 'Inhaber': 'Subject', 'Aussteller': 'Issuer', 'Gültig bis': 'Valid until', 'Namen': 'Names',
        'Netzwerksicherheit': 'Network security',
        'TFTP-Client-Zugriff': 'TFTP client access',
        'Erster Treffer entscheidet': 'First match wins',
        'Standardaktion': 'Default action',
        'Gilt, wenn keine der Regeln auf die Client-IP passt': 'Applies when none of the rules match the client IP',
        'Standardmäßig erlauben': 'Allow by default',
        'Standardmäßig sperren': 'Deny by default',
        'Geordnete IP-Regeln': 'Ordered IP rules',
        'Eine Regel je Zeile: allow oder deny, danach einzelne IP oder CIDR und optional eine Beschreibung': 'One rule per line: allow or deny, followed by a single IP or CIDR and an optional description',
        'Beispiele': 'Examples',
        'Ungültige Zugriffsregel in Zeile': 'Invalid access rule on line',
        'Erwartet wird: allow|deny IP-oder-CIDR [Beschreibung]': 'Expected: allow|deny IP-or-CIDR [description]'
    });
    Object.assign(exact, {
        'Gilt, wenn keine Regel auf die Client-IP passt': 'Applies when no rule matches the client IP',
        'Regel hinzufügen': 'Add rule',
        'Name': 'Name',
        'IP-Adresse oder CIDR': 'IP address or CIDR',
        'Richtung': 'Direction',
        'Upload und Download': 'Upload and download',
        'Nur Download': 'Download only',
        'Nur Upload': 'Upload only',
        'Download': 'Download',
        'Zugriff': 'Access',
        'Aktionen': 'Actions',
        'Keine individuellen Regeln vorhanden. Die Standardaktion gilt für alle Clients.': 'No individual rules exist. The default action applies to all clients.',
        'Regeln werden je Übertragungsrichtung von oben nach unten geprüft. Zeilen lassen sich am Griff ziehen oder mit den Pfeiltasten verschieben.': 'Rules are checked from top to bottom for each transfer direction. Rows can be dragged by the handle or moved with the arrow buttons.',
        'Regel verschieben': 'Move rule',
        'Ziehen, um die Regel zu verschieben': 'Drag to move the rule',
        'Regel nach oben verschieben': 'Move rule up',
        'Regel nach unten verschieben': 'Move rule down',
        'Nach oben': 'Move up',
        'Nach unten': 'Move down',
        'Regel löschen': 'Delete rule',
        'Es können maximal 256 Zugriffsregeln angelegt werden.': 'A maximum of 256 access rules can be created.'
        , 'Zugriffsregeln speichern': 'Save access rules',
        'Webzugriff': 'Web access', 'HTTP und HTTPS': 'HTTP and HTTPS', 'Docker/Linux · Reverse-Proxy-fähig': 'Docker/Linux · reverse-proxy ready',
        'Webprotokoll': 'Web protocol', 'Leitet alle Aufrufe auf das gewählte Protokoll um': 'Redirects all requests to the selected protocol',
        'HTTPS benötigt ein gültiges Zertifikat.': 'HTTPS requires a valid certificate.',
        'Hinter einem vertrauenswürdigen Reverse Proxy muss': 'Behind a trusted reverse proxy,', 'gesetzt werden, damit': 'must be set so that',
        'ausgewertet wird.': 'is evaluated.', 'Webprotokoll speichern': 'Save web protocol',
        'Sicherung und Wiederherstellung': 'Backup and restore', 'Konfigurationsbackup': 'Configuration backup', 'YAML · Formatversion 2': 'YAML · format version 2',
        'Konfiguration exportieren': 'Export configuration', 'Enthält Dienstkonfiguration, aktuelle Oberflächensprache und Benutzerkonten einschließlich Passwort-Hashes. Die Datei muss vertraulich und sicher aufbewahrt werden. Klartextpasswörter und bereitgestellte Dateien sind nicht enthalten.': 'Contains the service configuration, current interface language, and user accounts, including password hashes. The file must be kept confidential and secure. Plain-text passwords and provided files are not included.',
        'YAML exportieren': 'Export YAML', 'Konfiguration und Benutzer importieren': 'Import configuration and users',
        'Die YAML-Datei wird vollständig validiert. Benutzerkonten werden auf den Stand des Backups gebracht; nicht enthaltene Konten werden entfernt. Dateien aus dem Speicherpfad werden nicht verschoben.': 'The YAML file is fully validated. User accounts are restored to the backup state; accounts not included are removed. Files in the storage path are not moved.',
        'YAML-Datei': 'YAML file', 'YAML importieren': 'Import YAML', 'Bitte zuerst eine YAML-Backupdatei auswählen.': 'Please select a YAML backup file first.',
        'Die Backupdatei darf maximal 256 KiB groß sein.': 'The backup file may not exceed 256 KiB.',
        'Konfigurationsbackup jetzt importieren? Einstellungen und Benutzerkonten werden auf den Stand des Backups gebracht. Nicht enthaltene Konten werden entfernt.': 'Import the configuration backup now? Settings and user accounts will be restored to the backup state. Accounts not included are removed.',
        'Konfigurationsbackup wurde erfolgreich importiert und angewendet.': 'The configuration backup was imported and applied successfully.',
        'Konfigurationsbackup wurde erfolgreich exportiert.': 'The configuration backup was exported successfully.',
        'YAML · Formatversion 2/3': 'YAML · format version 2/3', 'Installations-ID einschließen': 'Include installation ID',
        'Enthält Dienstkonfiguration, aktuelle Oberflächensprache und Benutzerkonten einschließlich Passwort-Hashes. Optional kann die Installations-ID für eine vollständige Systemmigration aufgenommen werden.': 'Contains the service configuration, current interface language, and user accounts including password hashes. The installation ID can optionally be included for a complete system migration.',
        'Achtung: Mit dieser Option kann die Installationsidentität auf einer neuen Installation wiederhergestellt werden. Backup verschlüsselt und vertraulich aufbewahren.': 'Warning: This option allows the installation identity to be restored on a new installation. Store the backup encrypted and confidentially.',
        'Installations-ID wirklich exportieren? Dieses Backup kann die Installationsidentität auf ein anderes System übertragen.': 'Really export the installation ID? This backup can transfer the installation identity to another system.',
        'Konfigurationsbackup jetzt importieren? Einstellungen, Benutzerkonten und eine eventuell enthaltene Installationsidentität werden wiederhergestellt. Nicht enthaltene Konten werden entfernt.': 'Import the configuration backup now? Settings, user accounts, and any included installation identity will be restored. Accounts not included will be removed.',
        'Automatische Komplettsicherung': 'Automatic full backup', 'Docker-Appliance täglich vollständig sichern': 'Create a full Docker appliance backup every day',
        'Backup-Uhrzeit': 'Backup time', 'Lokale Uhrzeit des Docker-Hosts': 'Local time of the Docker host',
        'Aufbewahrung in Tagen': 'Retention in days', 'Automatisches Löschen älterer Archive, 1 bis 3650': 'Automatically delete older archives, 1 to 3650',
        'Tägliche Generationen': 'Daily generations', 'Jeweils jüngstes Backup der letzten Tage': 'Latest backup from each retained day',
        'Wöchentliche Generationen': 'Weekly generations', 'Jeweils jüngstes Backup der letzten ISO-Wochen': 'Latest backup from each retained ISO week',
        'Monatliche Generationen': 'Monthly generations', 'Jeweils jüngstes Backup der letzten Monate': 'Latest backup from each retained month',
        'Wiederherstellungstest': 'Restore rehearsal', 'Neuestes Backup isoliert mit temporärer Datenbank prüfen': 'Test the latest backup in isolation with a temporary database',
        'Test-Wochentag': 'Rehearsal weekday', '1 = Montag, 7 = Sonntag': '1 = Monday, 7 = Sunday',
        'Montag': 'Monday', 'Dienstag': 'Tuesday', 'Mittwoch': 'Wednesday', 'Donnerstag': 'Thursday', 'Freitag': 'Friday', 'Samstag': 'Saturday', 'Sonntag': 'Sunday',
        'Test-Uhrzeit': 'Rehearsal time', 'Automatisierung speichern': 'Save automation',
        'Die Zeitplanung wird von der Docker-Appliance mit installiertem Helenatrix Host-Scheduler ausgeführt. Die Backup-Passphrase bleibt außerhalb der Weboberfläche geschützt.': 'Scheduling is performed by the installed Helenatrix host scheduler on the Docker appliance. The backup passphrase remains protected outside the web interface.',
        'Externes Backup-Ziel': 'External backup target', 'SFTP-Übertragung': 'SFTP transfer',
        'Erfolgreiche lokale Backups automatisch übertragen': 'Automatically transfer successful local backups',
        'Server': 'Server', 'Hostname oder IP-Adresse': 'Host name or IP address', 'Benutzername': 'Username',
        'Zielverzeichnis': 'Target directory', 'Host-Key-Fingerprint': 'Host key fingerprint',
        'SHA256-Fingerprint des SFTP-Servers': 'SHA256 fingerprint of the SFTP server',
        'Zeitlimit in Sekunden': 'Timeout in seconds', 'Privater SSH-Schlüssel': 'Private SSH key',
        'OpenSSH- oder PEM-Schlüssel ohne Passphrase, maximal 64 KiB': 'OpenSSH or PEM key without a passphrase, maximum 64 KiB',
        'Schlüssel speichern': 'Save key', 'Verbindung testen': 'Test connection', 'Kein Schlüssel': 'No key',
        'Schlüssel vorhanden': 'Key available',
        'Der Server-Fingerprint ist verpflichtend und verhindert Verbindungen zu einem manipulierten Zielserver. Der private Schlüssel wird nicht exportiert und nicht über die API ausgegeben.': 'The server fingerprint is mandatory and prevents connections to a manipulated target server. The private key is not exported or returned through the API.',
        'SFTP-Schlüssel wurde sicher gespeichert.': 'The SFTP key was stored securely.',
        'SFTP-Verbindung und Zielverzeichnis wurden erfolgreich geprüft.': 'The SFTP connection and target directory were verified successfully.',
        'Bitte einen privaten SSH-Schlüssel mit maximal 64 KiB auswählen.': 'Please select a private SSH key no larger than 64 KiB.'
    });
    Object.assign(exact, {
        'HTTPS verwendet im Container Port 8443.': 'HTTPS uses port 8443 in the container.',
        'Die Docker-Appliance erzeugt beim ersten Start ein dauerhaft gespeichertes, selbstsigniertes Zertifikat. Für den Produktivbetrieb kann es ersetzt oder TLS über einen Reverse Proxy wie Nginx, Caddy oder Traefik bereitgestellt werden.': 'On first startup, the Docker appliance creates a persistently stored self-signed certificate. For production, it can be replaced or TLS can be provided through a reverse proxy such as Nginx, Caddy, or Traefik.'
    });
    Object.assign(exact, {
        'Datensicherheit': 'Data protection', 'Backup-Status': 'Backup status',
        'Automatische Komplettsicherung und Wiederherstellungstest': 'Automatic full backup and restore rehearsal',
        'Letztes Backup': 'Latest backup', 'Letzter Wiederherstellungstest': 'Latest restore rehearsal',
        'Noch nicht ausgeführt': 'Not run yet', 'Unbekannt': 'Unknown', 'Kein Lauf protokolliert': 'No run recorded',
        'Erfolgreich': 'Successful', 'Fehlgeschlagen': 'Failed', 'In Ordnung': 'Healthy', 'Prüfung erforderlich': 'Attention required'
    });
    Object.assign(exact, {
        'Backups': 'Backups', 'Backup-Verwaltung': 'Backup management', 'Backup jetzt erstellen': 'Create backup now',
        'Hintergrundauftrag': 'Background job', 'Aktueller Vorgang': 'Current operation', 'Bereit': 'Ready',
        'Kein Vorgang aktiv': 'No active operation', 'Verschlüsselte Komplettbackups': 'Encrypted full backups',
        'Vorhandene Backups': 'Available backups', 'Erstellt': 'Created', 'Größe': 'Size', 'Aktionen': 'Actions',
        'Backups werden geladen …': 'Loading backups …', 'Herunterladen': 'Download', 'Prüfen': 'Verify',
        'Wiederherstellen': 'Restore', 'Keine Komplettbackups vorhanden.': 'No full backups available.',
        'Wartet': 'Pending', 'Läuft': 'Running', 'Backup erstellen': 'Create backup', 'Backup prüfen': 'Verify backup',
        'Backup wiederherstellen': 'Restore backup'
    });
    Object.assign(exact, {
        'Automatische Prüfung': 'Automatic verification', 'Backup-Test': 'Backup test',
        'Zeitplan unter Konfiguration': 'Schedule under configuration', 'Automatischer Backup-Test': 'Automatic backup test',
        'Einstellung speichern': 'Save setting'
    });
    Object.assign(exact, {
        'Backup-Speicherort': 'Backup storage location',
        'Unterordner im persistenten Backup-Volume, . = Hauptordner': 'Subdirectory in the persistent backup volume; . = root directory'
    });
    Object.assign(exact, {
        'Backup-Verschlüsselung': 'Backup encryption', 'Neue Backups': 'New backups',
        'Verschlüsselt': 'Encrypted', 'Unverschlüsselt': 'Unencrypted', 'Schutz': 'Protection',
        'Gilt für neu erstellte Backups': 'Applies to newly created backups',
        'Unverschlüsselte Backups enthalten sensible Daten im Klartext': 'Unencrypted backups contain sensitive data in plain text'
    });
    Object.assign(exact, {
        'Konfigurationsbereiche': 'Configuration sections', 'Allgemein': 'General',
        'Sprache und Dienst': 'Language and service', 'TFTP': 'TFTP',
        'Netzwerk und Leistung': 'Network and performance', 'Zugriff': 'Access',
        'Client-Regeln': 'Client rules', 'Web & Logs': 'Web & logs',
        'HTTPS und Syslog': 'HTTPS and syslog', 'Sicherung und SFTP': 'Backup and SFTP',
        'Konfigurationsbereich': 'Configuration section',
        'Grundlegende Einstellungen für Oberfläche und Dienststatus.': 'Basic settings for the interface and service status.',
        'Speicher, Netzwerk, Übertragungen und Leistungsgrenzen.': 'Storage, network, transfers, and performance limits.',
        'Geordnete Regeln für erlaubte und gesperrte TFTP-Clients.': 'Ordered rules for allowed and blocked TFTP clients.',
        'Webprotokoll, HTTPS und zentrale Syslog-Weiterleitung.': 'Web protocol, HTTPS, and centralized syslog forwarding.',
        'Konfigurationssicherung, Zeitplanung und externes SFTP-Ziel.': 'Configuration backup, scheduling, and external SFTP target.',
        'Automatisierung': 'Automation', 'Zeitplan, Aufbewahrung und regelmäßige Prüfung': 'Schedule, retention, and regular verification',
        'Dateispeicher': 'File storage', 'Download- und Uploadbereiche des TFTP-Dienstes': 'Download and upload areas of the TFTP service',
        'Listener': 'Listener', 'Netzwerkschnittstelle und UDP-Port': 'Network interface and UDP port',
        'Transfers': 'Transfers', 'Parallelität, Zeitlimits und Wiederholungen': 'Concurrency, time limits, and retries',
        'Bandbreite': 'Bandwidth', 'Globale und verbindungsbezogene Downloadlimits': 'Global and per-connection download limits',
        'Schutz und Prüfung': 'Protection and verification', 'Verschlüsselung und automatischer Wiederherstellungstest': 'Encryption and automatic restore rehearsal',
        'Neue Backups werden unverschlüsselt gespeichert und enthalten sensible Daten im Klartext. Wirklich deaktivieren?': 'New backups will be stored unencrypted and contain sensitive data in plain text. Really disable encryption?',
        'Eingebundener Netzwerkspeicher': 'Mounted network storage', 'Nicht geprüft': 'Not tested',
        'Automatische Kopie': 'Automatic copy', 'Erfolgreiche lokale Backups zusätzlich auf das eingebundene Ziel kopieren': 'Also copy successful local backups to the mounted target',
        'Eingebundener Zielpfad': 'Mounted target path', 'Absoluter Mountpunkt innerhalb der Docker-Appliance': 'Absolute mount point inside the Docker appliance',
        'Unterverzeichnis': 'Subdirectory', 'Optionaler Ordner innerhalb des eingebundenen Ziels · . = Hauptverzeichnis': 'Optional folder inside the mounted target · . = root directory',
        'Speichern und Schreibzugriff testen': 'Save and test write access',
        'SMB und NFS werden auf dem Host eingebunden.': 'SMB and NFS are mounted on the host.',
        'Helenatrix speichert keine SMB-/NFS-Zugangsdaten und führt selbst keinen Mount aus. Der konfigurierte Pfad muss für den Helenatrix-Dienst erreichbar und beschreibbar sein.': 'Helenatrix does not store SMB/NFS credentials or perform mounts itself. The configured path must be accessible and writable by the Helenatrix service.'
    });
    Object.assign(exact, {
        'Verschlüsselter Dateidienst': 'Encrypted file service', 'SFTP-Einstellungen': 'SFTP settings',
        'SSH-Dateidienst': 'SSH file service', 'SFTP läuft über SSH und ist standardmäßig deaktiviert': 'SFTP runs over SSH and is disabled by default',
        'Sitzungszeitlimit in Sekunden': 'Session time limit in seconds', 'Serveridentität': 'Server identity',
        'SSH-Hostschlüssel': 'SSH host key', 'SFTP-Listener': 'SFTP listener',
        'SFTP-Konfiguration speichern': 'Save SFTP configuration',
        'Updates': 'Updates', 'Systempflege': 'System maintenance', 'Online-Updates': 'Online updates', 'Jetzt prüfen': 'Check now',
        'Versionsstatus': 'Version status', 'Updateprüfung wird vorbereitet': 'Preparing update check', 'Installierte Version': 'Installed version',
        'Verfügbare Version': 'Available version', 'Update-Kanal': 'Update channel', 'Zuletzt geprüft': 'Last checked',
        'Geprüfter Upgrade-Pfad': 'Verified upgrade path', 'Veröffentlicht': 'Released',
        'Neustart erforderlich': 'Restart required', 'Neustarts erforderlich': 'Restarts required', 'Rollback vorgesehen': 'Rollback planned',
        'Release Notes öffnen': 'Open release notes', 'Aktueller Ausbau': 'Current implementation', 'Sicherer erster Schritt': 'Safe first step',
        'Parallele Transfers': 'Concurrent transfers', 'Aktive Benutzer': 'Active users', 'Zugriffsregeln': 'Access rules',
        'TFTP-Upload': 'TFTP upload', 'Enthalten': 'Included', 'Nicht enthalten': 'Not included', 'Unbegrenzt': 'Unlimited'
    });
    const patterns = [
        [/^Aktualisiert (.+)$/, 'Updated $1'], [/^(.+) gespeichert$/, '$1 stored'], [/^(\d+) Einträge$/, '$1 entries'],
        [/^API-Fehler (\d+)$/, 'API error $1'], [/^Fehler (\d+)$/, 'Error $1'],
        [/^Die TFTP-API ist nicht erreichbar: (.+)$/, 'The TFTP API is unavailable: $1'],
        [/^Die Transferdaten sind nicht erreichbar: (.+)$/, 'Transfer data is unavailable: $1'],
        [/^Die Dateiverwaltung ist nicht erreichbar: (.+)$/, 'File management is unavailable: $1'],
        [/^Konfiguration konnte nicht geladen werden: (.+)$/, 'Configuration could not be loaded: $1'],
        [/^Dienststatus konnte nicht geladen werden: (.+)$/, 'Service status could not be loaded: $1'],
        [/^Aktion fehlgeschlagen: (.+)$/, 'Action failed: $1'], [/^Speichern fehlgeschlagen: (.+)$/, 'Save failed: $1'],
        [/^Löschen fehlgeschlagen: (.+)$/, 'Delete failed: $1'], [/^Umbenennen fehlgeschlagen: (.+)$/, 'Rename failed: $1'],
        [/^Syslog-Test fehlgeschlagen: (.+)$/, 'Syslog test failed: $1'],
        [/^Teststatus konnte nicht geladen werden: (.+)$/, 'Test status could not be loaded: $1'],
        [/^Start fehlgeschlagen: (.+)$/, 'Start failed: $1'], [/^Abbruch fehlgeschlagen: (.+)$/, 'Cancellation failed: $1'],
        [/^(\d+) fehlgeschlagen$/, '$1 failed'], [/^(\d+) % abgeschlossen$/, '$1% completed'], [/^Dauer (.+) s$/, 'Duration $1 s'],
        [/^(.+) seit Dienststart$/, '$1 since service start'],
        [/^Datei „(.+)“ wirklich löschen\?$/, 'Really delete file “$1”?'],
        [/^(.+) herunterladen$/, 'Download $1'], [/^(.+) umbenennen$/, 'Rename $1'], [/^(.+) löschen$/, 'Delete $1']
    ];

    function translate(value) {
        if (language !== 'en') return value;
        if (Object.prototype.hasOwnProperty.call(exact, value)) return exact[value];
        for (const [pattern, replacement] of patterns) if (pattern.test(value)) return value.replace(pattern, replacement);
        return value;
    }

    function translateTextNode(node) {
        const original = node.nodeValue || '';
        const trimmed = original.trim();
        if (!trimmed) return;
        const translated = translate(trimmed);
        if (translated !== trimmed) node.nodeValue = original.replace(trimmed, translated);
    }

    function translateElement(root) {
        if (language !== 'en' || !root) return;
        if (root.nodeType === Node.TEXT_NODE) { translateTextNode(root); return; }
        if (root.nodeType !== Node.ELEMENT_NODE && root.nodeType !== Node.DOCUMENT_FRAGMENT_NODE) return;
        if (root.nodeType === Node.ELEMENT_NODE) {
            ['title', 'aria-label', 'placeholder'].forEach((attribute) => {
                if (root.hasAttribute(attribute)) root.setAttribute(attribute, translate(root.getAttribute(attribute)));
            });
        }
        const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
        let node;
        while ((node = walker.nextNode())) translateTextNode(node);
    }

    window.HELENATRIX_I18N = { language, locale: language === 'en' ? 'en-GB' : 'de-DE', translate };
    window.tftpTranslate = translate;
    document.addEventListener('DOMContentLoaded', () => {
        document.title = translate(document.title.replace(' · Helenatrix', '')) + (document.title.includes(' · Helenatrix') ? ' · Helenatrix' : '');
        translateElement(document.body);
        new MutationObserver((mutations) => mutations.forEach((mutation) => {
            if (mutation.type === 'characterData') translateTextNode(mutation.target);
            mutation.addedNodes.forEach(translateElement);
        })).observe(document.body, { childList: true, subtree: true, characterData: true });
    });
})();
