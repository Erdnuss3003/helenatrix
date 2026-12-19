(() => {
    'use strict';

    const form = document.getElementById('configForm');
    const alert = document.getElementById('configAlert');
    const saveButton = document.getElementById('saveConfig');
    const saveAccessRulesButton = document.getElementById('saveAccessRules');
    const saveWebProtocolButton = document.getElementById('saveWebProtocol');
    const saveBackupAutomationButton = document.getElementById('saveBackupAutomation');
    const startButton = document.getElementById('startService');
    const stopButton = document.getElementById('stopService');
    const restartButton = document.getElementById('restartService');
    const testSyslogButton = document.getElementById('testSyslog');
    const checkOperationsButton = document.getElementById('checkOperations');
    const syslogEnabled = document.getElementById('syslogEnabled');
    const syslogAddress = document.getElementById('syslogAddress');
    const uploadSftpKeyButton = document.getElementById('uploadSftpKey');
    const discoverSftpHostKeyButton = document.getElementById('discoverSftpHostKey');
    const testSftpButton = document.getElementById('testSftp');
    const testMountedBackupButton = document.getElementById('testMountedBackup');
    const storagePath = document.getElementById('storagePath');
    const accessDefault = document.getElementById('accessDefault');
    const accessRuleList = document.getElementById('accessRuleList');
    const accessRuleEmpty = document.getElementById('accessRuleEmpty');
    const accessRuleTemplate = document.getElementById('accessRuleTemplate');
    const addAccessRuleButton = document.getElementById('addAccessRule');
    const exportBackupButton = document.getElementById('exportConfigBackup');
    const backupFileInput = document.getElementById('configBackupFile');
    const importBackupButton = document.getElementById('importConfigBackup');
    const storageDialog = document.getElementById('storageMigrationDialog');
    const oldStoragePath = document.getElementById('oldStoragePath');
    const newStoragePath = document.getElementById('newStoragePath');
    const serviceState = document.getElementById('serviceState');
    const sectionNavigation = document.getElementById('configSectionNav');
    const sectionHeading = document.getElementById('configSectionHeading');
    const sectionTabs = Array.from(document.querySelectorAll('[data-config-target]'));
    const sectionViews = Array.from(document.querySelectorAll('[data-config-view]'));
    const serviceButtons = [startButton, stopButton, restartButton];
    const saveButtons = [saveButton, saveAccessRulesButton, saveWebProtocolButton, saveBackupAutomationButton, document.getElementById('saveUpdateSchedule')];
    const tr = window.tftpTranslate || ((value) => value);
    const csrfToken = window.HELENATRIX_CONFIG?.csrfToken || '';
    let savedStoragePath = '';
    let savedBackupEncryptionEnabled = true;
    let draggedAccessRule = null;

    const sectionDetails = {
        general: ['Allgemein', 'Grundlegende Einstellungen für Oberfläche und Dienststatus.'],
        tftp: ['TFTP', 'Speicher, Netzwerk, Übertragungen und Leistungsgrenzen.'],
        ftp: ['FTP / FTPS', 'Optionaler FTP-Dienst, TLS, passive Ports und getrennte FTP-Konten.'],
        'sftp-service': ['SFTP', 'Verschlüsselter SSH-Dateidienst mit isolierten Transferkonten.'],
        access: ['Zugriff', 'Geordnete Regeln für erlaubte und gesperrte TFTP-Clients.'],
        integration: ['Web & Logs', 'Webprotokoll, HTTPS und zentrale Syslog-Weiterleitung.'],
        sso: ['Single Sign-on', 'OIDC-Anbieter, sichere Anmeldung und automatische Rollenzuordnung.'],
        backup: ['Backups', 'Konfigurationssicherung, Zeitplanung und externes SFTP-Ziel.']
    };

    function activateSection(name, updateLocation = true) {
        if (!sectionDetails[name]) name = 'general';
        sectionTabs.forEach((tab) => {
            const active = tab.dataset.configTarget === name;
            tab.classList.toggle('active', active);
            tab.setAttribute('aria-selected', String(active));
            tab.tabIndex = active ? 0 : -1;
        });
        sectionViews.forEach((view) => { view.hidden = view.dataset.configView !== name; });
        const [title, description] = sectionDetails[name];
        sectionHeading.querySelector('h2').textContent = tr(title);
        sectionHeading.querySelector('p:last-child').textContent = tr(description);
        if (updateLocation) history.replaceState(null, '', `#config-${name}`);
    }

    function revealInvalidConfigurationField() {
        const invalid = document.querySelector('#configForm :invalid, [form="configForm"]:invalid');
        if (!invalid) return true;
        const view = invalid.closest('[data-config-view]');
        if (view) activateSection(view.dataset.configView);
        invalid.reportValidity();
        return false;
    }

    function showMessage(message, success = false) {
        alert.textContent = message;
        alert.className = `alert${success ? ' success' : ''}`;
    }

    function redirectToConfiguredProtocol(configuration) {
        const desired = configuration.webProtocol;
        const current = window.location.protocol.replace(':', '');
        if (!['http', 'https'].includes(desired) || desired === current) return false;
        const configuredPort = desired === 'https' ? Number(window.HELENATRIX_CONFIG?.httpsPort || 443) : Number(window.HELENATRIX_CONFIG?.httpPort || 80);
        const port = (desired === 'https' && configuredPort === 443) || (desired === 'http' && configuredPort === 80) ? '' : String(configuredPort);
        const authority = `${window.location.hostname}${port ? `:${port}` : ''}`;
        window.location.replace(`${desired}://${authority}${window.location.pathname}${window.location.search}`);
        return true;
    }

    function values(moveFiles = false) {
        return {
            storagePath: storagePath.value.trim(),
            uploadPath: document.getElementById('uploadPath').value.trim(),
            moveFiles,
            uploadsEnabled: document.getElementById('uploadsEnabled').value === 'true',
            webProtocol: document.getElementById('webProtocol').value,
            updateCheckEnabled: document.getElementById('updateCheckEnabled').value === 'true',
            updateCheckTime: document.getElementById('updateCheckTime').value,
            updateCheckOnStartup: document.getElementById('updateCheckOnStartup').value === 'true',
            listenAddress: document.getElementById('listenAddress').value.trim(),
            port: Number(document.getElementById('port').value),
            maxTransfers: Number(document.getElementById('maxTransfers').value),
            maxTransferSeconds: Number(document.getElementById('maxTransferSeconds').value),
            timeoutSeconds: Number(document.getElementById('timeoutSeconds').value),
            retries: Number(document.getElementById('retries').value),
            globalRateLimitMib: Number(document.getElementById('globalRateLimitMib').value),
            connectionRateLimitMib: Number(document.getElementById('connectionRateLimitMib').value),
            accessDefault: 'deny',
            accessRules: parseAccessRules(),
            syslogEnabled: syslogEnabled.value === 'true',
            syslogAddress: syslogAddress.value.trim(),
            syslogPort: Number(document.getElementById('syslogPort').value),
            syslogProtocol: document.getElementById('syslogProtocol').value,
            syslogFacility: Number(document.getElementById('syslogFacility').value),
            backupEnabled: document.getElementById('backupEnabled').value === 'true',
            backupDirectory: document.getElementById('backupDirectory').value.trim(),
            backupEncryptionEnabled: document.getElementById('backupEncryptionEnabled').value === 'true',
            backupTime: document.getElementById('backupTime').value,
            backupRetentionDays: Number(document.getElementById('backupRetentionDays').value),
            backupRetentionDaily: Number(document.getElementById('backupRetentionDaily').value),
            backupRetentionWeekly: Number(document.getElementById('backupRetentionWeekly').value),
            backupRetentionMonthly: Number(document.getElementById('backupRetentionMonthly').value),
            backupRehearsalEnabled: document.getElementById('backupRehearsalEnabled').value === 'true',
            backupRehearsalWeekday: Number(document.getElementById('backupRehearsalWeekday').value),
            backupRehearsalTime: document.getElementById('backupRehearsalTime').value,
            sftpEnabled: document.getElementById('sftpEnabled').value === 'true',
            sftpHost: document.getElementById('sftpHost').value.trim(),
            sftpPort: Number(document.getElementById('sftpPort').value),
            sftpUsername: document.getElementById('sftpUsername').value.trim(),
            sftpRemotePath: document.getElementById('sftpRemotePath').value.trim(),
            sftpHostKeySHA256: document.getElementById('sftpHostKeySHA256').value.trim(),
            sftpTimeoutSeconds: Number(document.getElementById('sftpTimeoutSeconds').value),
            mountedBackupEnabled: document.getElementById('mountedBackupEnabled').value === 'true',
            mountedBackupPath: document.getElementById('mountedBackupPath').value.trim(),
            mountedBackupSubdirectory: document.getElementById('mountedBackupSubdirectory').value.trim(),
            timeCheckEnabled: document.getElementById('timeCheckEnabled').value === 'true',
            timeServer: document.getElementById('timeServer').value.trim(),
            timePort: Number(document.getElementById('timePort').value),
            maxClockDriftSeconds: Number(document.getElementById('maxClockDriftSeconds').value),
            diskWarningPercent: Number(document.getElementById('diskWarningPercent').value),
            certificateWarningDays: Number(document.getElementById('certificateWarningDays').value)
        };
    }

    function populate(configuration) {
        Object.entries(configuration).forEach(([name, value]) => {
            const input = document.getElementById(name);
            if (input && !Array.isArray(value)) input.value = typeof value === 'boolean' ? String(value) : value;
        });
        accessDefault.value = 'deny';
        accessRuleList.replaceChildren();
        (configuration.accessRules || []).forEach(addAccessRule);
        updateAccessRuleState();
        savedStoragePath = configuration.storagePath || storagePath.value.trim();
        savedBackupEncryptionEnabled = configuration.backupEncryptionEnabled !== false;
        const keyStatus = document.getElementById('sftpKeyStatus');
        keyStatus.textContent = configuration.sftpKeyConfigured ? 'Schlüssel vorhanden' : 'Kein Schlüssel';
        keyStatus.className = `pill ${configuration.sftpKeyConfigured ? 'online' : ''}`;
        updateSyslogValidation();
    }

    function parseAccessRules() {
        return Array.from(accessRuleList.querySelectorAll('.access-rule-row')).map((row) => ({
            action: row.querySelector('.access-rule-action').value,
            network: row.querySelector('.access-rule-network').value.trim(),
            description: row.querySelector('.access-rule-name').value.trim(),
            direction: row.querySelector('.access-rule-direction').value
        }));
    }

    function addAccessRule(rule = {}) {
        if (accessRuleList.children.length >= 256) {
            showMessage(tr('Es können maximal 256 Zugriffsregeln angelegt werden.'));
            return;
        }
        const row = accessRuleTemplate.content.firstElementChild.cloneNode(true);
        row.querySelector('.access-rule-name').value = rule.description || '';
        row.querySelector('.access-rule-network').value = rule.network || '';
        row.querySelector('.access-rule-action').value = rule.action === 'deny' ? 'deny' : 'allow';
        row.querySelector('.access-rule-direction').value = ['download', 'upload'].includes(rule.direction) ? rule.direction : 'both';
        accessRuleList.append(row);
        updateAccessRuleState();
        if (!rule.network) row.querySelector('.access-rule-name').focus();
    }

    function updateAccessRuleState() {
        const rows = Array.from(accessRuleList.querySelectorAll('.access-rule-row'));
        accessRuleEmpty.classList.toggle('hidden', rows.length !== 0);
        addAccessRuleButton.disabled = rows.length >= 256;
        rows.forEach((row, index) => {
            row.querySelector('.access-move-up').disabled = index === 0;
            row.querySelector('.access-move-down').disabled = index === rows.length - 1;
        });
    }

    function moveAccessRule(row, direction) {
        const sibling = direction < 0 ? row.previousElementSibling : row.nextElementSibling;
        if (!sibling) return;
        if (direction < 0) accessRuleList.insertBefore(row, sibling);
        else accessRuleList.insertBefore(sibling, row);
        updateAccessRuleState();
    }

    function comparablePath(value) {
        return value.trim().replaceAll('/', '\\').replace(/[\\]+$/, '').toLocaleLowerCase();
    }

    function askStorageMigration() {
        const previous = savedStoragePath;
        const next = storagePath.value.trim();
        if (comparablePath(previous) === comparablePath(next)) return Promise.resolve('keep');
        oldStoragePath.textContent = previous || '–';
        newStoragePath.textContent = next || '–';
        if (!storageDialog || typeof storageDialog.showModal !== 'function') {
            return Promise.resolve(window.confirm(tr('Vorhandene Dateien in den neuen Speicherpfad verschieben und aus dem bisherigen entfernen?')) ? 'move' : 'keep');
        }
        return new Promise((resolve) => {
            let settled = false;
            const finish = (choice) => {
                if (settled) return;
                settled = true;
                storageDialog.removeEventListener('click', choose);
                storageDialog.removeEventListener('cancel', cancel);
                resolve(choice);
            };
            const choose = (event) => {
                const button = event.target.closest('[data-storage-choice]');
                if (!button) return;
                storageDialog.close();
                finish(button.dataset.storageChoice);
            };
            const cancel = () => finish('cancel');
            storageDialog.addEventListener('click', choose);
            storageDialog.addEventListener('cancel', cancel);
            storageDialog.showModal();
        });
    }

    async function valuesForSave() {
        const choice = await askStorageMigration();
        if (choice === 'cancel') return null;
        const payload = values(choice === 'move');
        if (savedBackupEncryptionEnabled && !payload.backupEncryptionEnabled && !window.confirm(tr('Neue Backups werden unverschlüsselt gespeichert und enthalten sensible Daten im Klartext. Wirklich deaktivieren?'))) return null;
        return payload;
    }

    function updateSyslogValidation() {
        syslogAddress.required = syslogEnabled.value === 'true';
    }

    function renderServiceStatus(payload) {
        const status = payload?.tftp || payload || {};
        const running = Boolean(status.running);
        serviceState.textContent = running ? `Online${status.address ? ` · ${status.address}` : ''}` : 'Gestoppt';
        serviceState.className = `status-label${running ? ' running' : ' stopped'}`;
        startButton.disabled = running;
        stopButton.disabled = !running;
        restartButton.disabled = !running;
    }

    async function request(method, body = null, url = 'config-api.php') {
        const options = { method, headers: { Accept: 'application/json' }, cache: 'no-store' };
        if (method !== 'GET') options.headers['X-CSRF-Token'] = csrfToken;
        if (body !== null) {
            options.headers['Content-Type'] = 'application/json';
            options.body = JSON.stringify(body);
        }
        const response = await fetch(url, options);
        const result = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(result.error || `Fehler ${response.status}`);
        return result;
    }

    async function loadConfiguration() {
        try {
            populate(await request('GET'));
            alert.classList.add('hidden');
        } catch (error) {
            showMessage(`Konfiguration konnte nicht geladen werden: ${error.message}`);
        }
    }

    async function loadServiceStatus() {
        try {
            renderServiceStatus(await request('GET', null, 'config-api.php?action=status'));
        } catch (error) {
            serviceState.textContent = 'Status nicht verfügbar';
            serviceState.className = 'status-label stopped';
            serviceButtons.forEach((button) => { button.disabled = true; });
            showMessage(`Dienststatus konnte nicht geladen werden: ${error.message}`);
        }
    }

    async function controlService(action, successMessage) {
        serviceButtons.forEach((button) => { button.disabled = true; });
        try {
            const result = await request('POST', null, `config-api.php?action=${action}`);
            renderServiceStatus(result);
            showMessage(successMessage, true);
        } catch (error) {
            showMessage(`Aktion fehlgeschlagen: ${error.message}`);
            await loadServiceStatus();
        }
    }

    form.addEventListener('submit', async (event) => {
        event.preventDefault();
        if (!revealInvalidConfigurationField()) return;
        saveButtons.forEach((button) => { button.disabled = true; });
        try {
            const payload = await valuesForSave();
            if (payload === null) return;
            const configuration = await request('PUT', payload);
            populate(configuration);
            showMessage('Konfiguration wurde gespeichert und auf den TFTP-Dienst angewendet.', true);
            if (redirectToConfiguredProtocol(configuration)) return;
            await loadServiceStatus();
        } catch (error) {
            showMessage(`Speichern fehlgeschlagen: ${error.message}`);
        } finally {
            saveButtons.forEach((button) => { button.disabled = false; });
        }
    });

    addAccessRuleButton.addEventListener('click', () => addAccessRule());
    accessRuleList.addEventListener('click', (event) => {
        const row = event.target.closest('.access-rule-row');
        if (!row) return;
        if (event.target.closest('.access-delete-button')) {
            row.remove();
            updateAccessRuleState();
        } else if (event.target.closest('.access-move-up')) {
            moveAccessRule(row, -1);
        } else if (event.target.closest('.access-move-down')) {
            moveAccessRule(row, 1);
        }
    });
    accessRuleList.addEventListener('dragstart', (event) => {
        const handle = event.target.closest('.access-drag-handle');
        if (!handle) {
            event.preventDefault();
            return;
        }
        draggedAccessRule = handle.closest('.access-rule-row');
        draggedAccessRule.classList.add('dragging');
        event.dataTransfer.effectAllowed = 'move';
        event.dataTransfer.setData('text/plain', 'access-rule');
    });
    accessRuleList.addEventListener('dragover', (event) => {
        if (!draggedAccessRule) return;
        event.preventDefault();
        event.dataTransfer.dropEffect = 'move';
        const target = event.target.closest('.access-rule-row');
        if (!target || target === draggedAccessRule) return;
        const bounds = target.getBoundingClientRect();
        const insertAfter = event.clientY > bounds.top + bounds.height / 2;
        accessRuleList.insertBefore(draggedAccessRule, insertAfter ? target.nextElementSibling : target);
        updateAccessRuleState();
    });
    accessRuleList.addEventListener('drop', (event) => event.preventDefault());
    accessRuleList.addEventListener('dragend', () => {
        if (draggedAccessRule) draggedAccessRule.classList.remove('dragging');
        draggedAccessRule = null;
        updateAccessRuleState();
    });
    exportBackupButton.addEventListener('click', async () => {
        exportBackupButton.disabled = true;
        try {
            const includeIdentity = document.getElementById('includeInstallationIdentity')?.checked === true;
            if (includeIdentity && !window.confirm(tr('Installations-ID wirklich exportieren? Dieses Backup kann die Installationsidentität auf ein anderes System übertragen.'))) return;
            const response = await fetch(`config-api.php?action=backup-export&includeIdentity=${includeIdentity ? '1' : '0'}`, {
                method: 'POST',
                headers: { Accept: 'application/yaml', 'X-CSRF-Token': csrfToken },
                cache: 'no-store'
            });
            if (!response.ok) {
                const failure = await response.json().catch(() => ({}));
                throw new Error(failure.error || `Fehler ${response.status}`);
            }
            const disposition = response.headers.get('Content-Disposition') || '';
            const match = disposition.match(/filename="?([^";]+)"?/i);
            const filename = match?.[1] || 'helenatrix-backup.yaml';
            const url = URL.createObjectURL(await response.blob());
            const download = document.createElement('a');
            download.href = url;
            download.download = filename;
            document.body.appendChild(download);
            download.click();
            download.remove();
            URL.revokeObjectURL(url);
            showMessage('Konfigurationsbackup wurde erfolgreich exportiert.', true);
        } catch (error) {
            showMessage(`Backup-Export fehlgeschlagen: ${error.message}`);
        } finally {
            exportBackupButton.disabled = false;
        }
    });
    importBackupButton.addEventListener('click', async () => {
        const file = backupFileInput.files?.[0];
        if (!file) {
            showMessage(tr('Bitte zuerst eine YAML-Backupdatei auswählen.'));
            return;
        }
        if (file.size > 262144) {
            showMessage(tr('Die Backupdatei darf maximal 256 KiB groß sein.'));
            return;
        }
        if (!window.confirm(tr('Konfigurationsbackup jetzt importieren? Einstellungen, Benutzerkonten und eine eventuell enthaltene Installationsidentität werden wiederhergestellt. Nicht enthaltene Konten werden entfernt.'))) return;
        importBackupButton.disabled = true;
        saveButtons.forEach((button) => { button.disabled = true; });
        try {
            const response = await fetch('config-api.php?action=backup-import', {
                method: 'POST',
                headers: { Accept: 'application/json', 'Content-Type': 'application/yaml', 'X-CSRF-Token': csrfToken },
                cache: 'no-store',
                body: await file.text()
            });
            const importedLanguage = response.headers.get('X-TFTP-Interface-Language');
            const configuration = await response.json().catch(() => ({}));
            if (!response.ok) throw new Error(configuration.error || `Fehler ${response.status}`);
            populate(configuration);
            backupFileInput.value = '';
            showMessage('Konfigurationsbackup wurde erfolgreich importiert und angewendet.', true);
            if (redirectToConfiguredProtocol(configuration)) return;
            if (importedLanguage && importedLanguage !== document.documentElement.lang) {
                window.location.reload();
                return;
            }
            await loadServiceStatus();
        } catch (error) {
            showMessage(`Backup-Import fehlgeschlagen: ${error.message}`);
        } finally {
            importBackupButton.disabled = false;
            saveButtons.forEach((button) => { button.disabled = false; });
        }
    });

    startButton.addEventListener('click', () => controlService('start', 'TFTP-Dienst wurde erfolgreich gestartet.'));
    stopButton.addEventListener('click', () => {
        if (window.confirm(tr('TFTP-Dienst jetzt stoppen? Weboberfläche und REST-API bleiben erreichbar.'))) {
            controlService('stop', 'TFTP-Dienst wurde gestoppt.');
        }
    });
    restartButton.addEventListener('click', () => {
        if (window.confirm(tr('TFTP-Dienst jetzt neu starten?'))) {
            controlService('restart', 'TFTP-Dienst wurde erfolgreich neu gestartet.');
        }
    });
    syslogEnabled.addEventListener('change', updateSyslogValidation);
    testSyslogButton.addEventListener('click', async () => {
        updateSyslogValidation();
        if (!form.reportValidity()) return;
        if (syslogEnabled.value !== 'true') {
            showMessage('Syslog-Weiterleitung muss für den Test aktiviert sein.');
            return;
        }
        testSyslogButton.disabled = true;
        saveButtons.forEach((button) => { button.disabled = true; });
        try {
            const payload = await valuesForSave();
            if (payload === null) return;
            const configuration = await request('PUT', payload);
            populate(configuration);
            if (redirectToConfiguredProtocol(configuration)) return;
            await request('POST', null, 'config-api.php?action=syslog-test');
            showMessage('Syslog-Testnachricht wurde erfolgreich gesendet.', true);
        } catch (error) {
            showMessage(`Syslog-Test fehlgeschlagen: ${error.message}`);
        } finally {
            testSyslogButton.disabled = false;
            saveButtons.forEach((button) => { button.disabled = false; });
        }
    });

    checkOperationsButton.addEventListener('click', async () => {
        try {
            const response = await request('GET', null, 'api-proxy.php?resource=operations/status');
            const state = document.getElementById('operationsState');
            state.textContent = response.healthy ? 'In Ordnung' : `${response.issues.length} Warnung(en)`;
            state.className = `pill${response.healthy ? ' success' : ''}`;
            showMessage(response.healthy ? 'Betriebsstatus ist in Ordnung.' : `Betriebswarnungen: ${response.issues.join(', ')}`, response.healthy);
        } catch (error) { showMessage(error.message); }
    });

    uploadSftpKeyButton.addEventListener('click', async () => {
        const file = document.getElementById('sftpPrivateKey').files?.[0];
        if (!file || file.size > 65536) { showMessage('Bitte einen privaten SSH-Schlüssel mit maximal 64 KiB auswählen.'); return; }
        uploadSftpKeyButton.disabled = true;
        try {
            const response = await fetch('config-api.php?action=sftp-key', {method:'POST',headers:{Accept:'application/json','Content-Type':'application/octet-stream','X-CSRF-Token':csrfToken},body:await file.arrayBuffer(),cache:'no-store'});
            const result = await response.json().catch(()=>({}));
            if(!response.ok) throw new Error(result.error||`Fehler ${response.status}`);
            document.getElementById('sftpPrivateKey').value='';
            showMessage('SFTP-Schlüssel wurde sicher gespeichert.', true);
            await loadConfiguration();
        } catch(error) { showMessage(`SFTP-Schlüssel konnte nicht gespeichert werden: ${error.message}`); }
        finally { uploadSftpKeyButton.disabled=false; }
    });
    discoverSftpHostKeyButton.addEventListener('click', async () => {
        const host = document.getElementById('sftpHost').value.trim();
        const port = Number(document.getElementById('sftpPort').value);
        const timeoutSeconds = Number(document.getElementById('sftpTimeoutSeconds').value);
        if (!host || !Number.isInteger(port) || port < 1 || port > 65535) {
            showMessage('Bitte zuerst einen gültigen SFTP-Server und Port eintragen.');
            return;
        }
        discoverSftpHostKeyButton.disabled = true;
        try {
            const result = await request('POST', {host, port, timeoutSeconds}, 'config-api.php?action=sftp-host-key-discover');
            const current = document.getElementById('sftpHostKeySHA256').value.trim();
            const changed = current !== '' && current !== result.fingerprint;
            const warning = changed
                ? `ACHTUNG: Der präsentierte Hostschlüssel weicht vom bisher bestätigten Schlüssel ab.\n\nBisher: ${current}\nNeu (${result.algorithm}): ${result.fingerprint}\n\nNur bestätigen, wenn der SFTP-Administrator diesen Schlüsselwechsel über einen unabhängigen Kanal bestätigt hat.`
                : `Der Server präsentiert folgenden, noch NICHT vertrauenswürdigen Hostschlüssel:\n\n${result.algorithm}\n${result.fingerprint}\n\nHaben Sie diesen Fingerprint über einen unabhängigen Kanal mit dem SFTP-Administrator verglichen?`;
            if (!window.confirm(warning)) {
                showMessage(changed ? 'Geänderter Hostschlüssel wurde nicht übernommen; SFTP-Verbindungen bleiben blockiert.' : 'Hostschlüssel wurde nicht bestätigt und nicht gespeichert.');
                return;
            }
            document.getElementById('sftpHostKeySHA256').value = result.fingerprint;
            showMessage('Hostschlüssel wurde bewusst bestätigt. Speichern Sie nun die Backup-Konfiguration.', true);
        } catch (error) {
            showMessage(`Hostschlüssel konnte nicht abgerufen werden: ${error.message}`);
        } finally {
            discoverSftpHostKeyButton.disabled = false;
        }
    });
    testSftpButton.addEventListener('click', async () => {
        if (!revealInvalidConfigurationField()) return;
        testSftpButton.disabled=true;
        try {
            const payload = await valuesForSave();
            if (payload === null) return;
            const configuration=await request('PUT',payload);
            populate(configuration);
            await request('POST',null,'config-api.php?action=sftp-test');
            showMessage('SFTP-Verbindung und Zielverzeichnis wurden erfolgreich geprüft.',true);
        } catch(error) { showMessage(`SFTP-Test fehlgeschlagen: ${error.message}`); }
        finally { testSftpButton.disabled=false; }
    });
    testMountedBackupButton.addEventListener('click', async () => {
        if (!revealInvalidConfigurationField()) return;
        testMountedBackupButton.disabled = true;
        try {
            const payload = await valuesForSave();
            if (payload === null) return;
            const configuration = await request('PUT', payload);
            populate(configuration);
            const result = await request('POST', null, 'config-api.php?action=mounted-backup-test');
            const gib = Number(result.freeBytes || 0) / 1073741824;
            const status = document.getElementById('mountedBackupStatus');
            status.textContent = `${gib.toLocaleString(undefined,{maximumFractionDigits:1})} GiB frei`;
            status.className = 'pill online';
            showMessage(`Schreibtest erfolgreich: ${result.path}`, true);
        } catch(error) { showMessage(`Schreibtest fehlgeschlagen: ${error.message}`); }
        finally { testMountedBackupButton.disabled = false; }
    });

    sectionNavigation.addEventListener('click', (event) => {
        const tab = event.target.closest('[data-config-target]');
        if (tab) activateSection(tab.dataset.configTarget);
    });
    sectionNavigation.addEventListener('keydown', (event) => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
        event.preventDefault();
        const current = sectionTabs.indexOf(document.activeElement);
        let next = event.key === 'Home' ? 0 : event.key === 'End' ? sectionTabs.length - 1 : current + (event.key === 'ArrowRight' ? 1 : -1);
        next = (next + sectionTabs.length) % sectionTabs.length;
        activateSection(sectionTabs[next].dataset.configTarget);
        sectionTabs[next].focus();
    });
    window.addEventListener('hashchange', () => activateSection(location.hash.replace('#config-', ''), false));
    activateSection(location.hash.replace('#config-', ''), false);
    Promise.all([loadConfiguration(), loadServiceStatus()]);
})();
