(() => {
    'use strict';

    const configForm = document.getElementById('ftpConfigForm');
    const userForm = document.getElementById('ftpUserForm');
    if (!configForm || !userForm) return;
    const alert = document.getElementById('configAlert');
    const state = document.getElementById('ftpServiceState');
    const rows = document.getElementById('ftpUserRows');
    const count = document.getElementById('ftpUserCount');
    const username = document.getElementById('ftpUsername');
    const password = document.getElementById('ftpPassword');
    const cancelEdit = document.getElementById('cancelFTPUserEdit');
    const startButton = document.getElementById('startFTPService');
    const stopButton = document.getElementById('stopFTPService');
    const restartButton = document.getElementById('restartFTPService');
    const serviceButtons = [startButton, stopButton, restartButton];
    const certificateState = document.getElementById('ftpCertificateState');
    const certificateSummary = document.getElementById('ftpCertificateSummary');
    const generateCertificateButton = document.getElementById('generateFTPCertificate');
    const importCertificateButton = document.getElementById('importFTPCertificate');
    const csrfToken = window.HELENATRIX_CONFIG?.csrfToken || '';
    let users = [];
    let editing = false;
    let storages = [];

    async function loadStorages() {
        const response=await fetch('api-proxy.php?resource=/storages',{headers:{Accept:'application/json'},cache:'no-store'}); const result=await response.json(); if(!response.ok)throw new Error(result.error||'Storages konnten nicht geladen werden'); storages=(result.storages||[]).filter(s=>s.enabled); const select=document.getElementById('ftpStorage'); select.innerHTML=storages.map(s=>`<option value="${s.id}" data-path="${s.path.replace(/&/g,'&amp;').replace(/"/g,'&quot;')}">${s.name}</option>`).join('');
    }

    function message(value, success = false) {
        alert.textContent = value;
        alert.className = `alert${success ? ' success' : ''}`;
    }

    async function request(method, action, body = null, query = '') {
        const options = {method, headers: {Accept: 'application/json'}, cache: 'no-store'};
        if (method !== 'GET') options.headers['X-CSRF-Token'] = csrfToken;
        if (body !== null) {
            options.headers['Content-Type'] = 'application/json';
            options.body = JSON.stringify(body);
        }
        const response = await fetch(`ftp-api.php?action=${encodeURIComponent(action)}${query}`, options);
        const result = response.status === 204 ? {} : await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(result.error || `Fehler ${response.status}`);
        return result;
    }

    function populateConfig(config) {
        for (const [name, value] of Object.entries(config)) {
            const input = configForm.elements.namedItem(name);
            if (input && name !== 'idleTimeout') input.value = typeof value === 'boolean' ? String(value) : value;
        }
        updateTLSRequirements();
    }

    function configPayload() {
        const data = new FormData(configForm);
        return {
            enabled: data.get('enabled') === 'true',
            listenAddress: String(data.get('listenAddress')).trim(),
            port: Number(data.get('port')),
            passivePortStart: Number(data.get('passivePortStart')),
            passivePortEnd: Number(data.get('passivePortEnd')),
            publicHost: String(data.get('publicHost')).trim(),
            tlsMode: String(data.get('tlsMode')),
            certificatePath: String(data.get('certificatePath')).trim(),
            privateKeyPath: String(data.get('privateKeyPath')).trim(),
            maxConnections: Number(data.get('maxConnections')),
            maxFileSizeMib: Number(data.get('maxFileSizeMib')),
            idleSeconds: Number(data.get('idleSeconds')),
            connectionSeconds: Number(data.get('connectionSeconds')),
            loginMaxAttempts: Number(data.get('loginMaxAttempts')),
            loginWindowSeconds: Number(data.get('loginWindowSeconds')),
            loginBlockSeconds: Number(data.get('loginBlockSeconds'))
        };
    }

    function renderStatus(status) {
        const running = Boolean(status.running);
        state.textContent = running ? `Online · ${status.address} · ${status.tlsMode}` : `Gestoppt · ${status.address || ''}`;
        state.className = `status-label ${running ? 'running' : 'stopped'}`;
        startButton.disabled = running;
        stopButton.disabled = !running;
        restartButton.disabled = !running;
    }

    function renderCertificate(info) {
        certificateSummary.replaceChildren();
        if (!info?.configured) {
            certificateState.textContent = 'Nicht eingerichtet'; certificateState.className = 'pill';
            const line = document.createElement('p'); line.textContent = 'Noch kein FTPS-Zertifikat eingerichtet.'; certificateSummary.append(line); return;
        }
        const expires = new Date(info.notAfter);
        const expired = expires.getTime() <= Date.now();
        const expiring = !expired && expires.getTime() - Date.now() < 30 * 86400000;
        certificateState.textContent = expired ? 'Abgelaufen' : expiring ? 'Läuft bald ab' : 'Gültig';
        certificateState.className = `pill ${expired ? 'offline' : expiring ? '' : 'online'}`;
        const values = [
            ['Inhaber', info.subject || '–'], ['Aussteller', info.issuer || '–'],
            ['Gültig bis', expires.toLocaleString()], ['Typ', info.selfSigned ? 'Selbstsigniert' : 'CA-signiert'],
            ['Namen', [...(info.dnsNames || []), ...(info.ipAddresses || [])].join(', ') || '–'],
            ['SHA-256', info.sha256Fingerprint || '–']
        ];
        values.forEach(([label, value]) => { const line = document.createElement('p'); const strong = document.createElement('strong'); strong.textContent = `${label}: `; line.append(strong, document.createTextNode(value)); certificateSummary.append(line); });
    }

    function button(label, className, handler) {
        const element = document.createElement('button');
        element.type = 'button';
        element.className = className;
        element.textContent = label;
        element.addEventListener('click', handler);
        return element;
    }

    function renderUsers(list) {
        users = Array.isArray(list) ? list : [];
        rows.replaceChildren();
        count.textContent = `${users.length} ${users.length === 1 ? 'Konto' : 'Konten'}`;
        if (users.length === 0) {
            const row = document.createElement('tr');
            const cell = document.createElement('td');
            cell.colSpan = 5; cell.className = 'empty-state'; cell.textContent = 'Noch keine FTP-Benutzer vorhanden.';
            row.append(cell); rows.append(row); return;
        }
        users.forEach((user) => {
            const row = document.createElement('tr');
            const userCell = document.createElement('td'); userCell.textContent = user.username;
            const rootCell = document.createElement('td'); rootCell.textContent = storages.find(s=>s.id===user.storageId)?.name || user.root;
            const rightsCell = document.createElement('td'); rightsCell.textContent = [user.canRead ? 'Download' : '', user.canWrite ? 'Upload' : ''].filter(Boolean).join(' + ');
            const statusCell = document.createElement('td');
            const badge = document.createElement('span'); badge.className = `pill ${user.enabled ? 'online' : 'offline'}`; badge.textContent = user.enabled ? 'Aktiv' : 'Deaktiviert'; statusCell.append(badge);
            const actionCell = document.createElement('td'); actionCell.className = 'user-actions';
            actionCell.append(button('Bearbeiten', 'button secondary', () => editUser(user)), button('Löschen', 'button secondary', () => deleteUser(user.username)));
            row.append(userCell, rootCell, rightsCell, statusCell, actionCell); rows.append(row);
        });
    }

    function editUser(user) {
        editing = true;
        username.value = user.username; username.readOnly = true;
        password.value = ''; password.required = false;
        document.getElementById('ftpRoot').value = user.root;
        document.getElementById('ftpStorage').value = user.storageId || storages.find(s=>s.path===user.root)?.id || '';
        document.getElementById('ftpCanRead').value = String(user.canRead);
        document.getElementById('ftpCanWrite').value = String(user.canWrite);
        document.getElementById('ftpUserEnabled').value = String(user.enabled);
        cancelEdit.classList.remove('hidden');
        userForm.scrollIntoView({behavior: 'smooth', block: 'center'});
    }

    function resetUserForm() {
        editing = false; userForm.reset(); username.readOnly = false; password.required = true; cancelEdit.classList.add('hidden');
    }

    async function deleteUser(name) {
        if (!window.confirm(`FTP-Benutzer „${name}“ wirklich löschen? Bestehende Sitzungen werden nicht automatisch beendet.`)) return;
        try {
            await request('DELETE', 'users', null, `&username=${encodeURIComponent(name)}`);
            if (editing && username.value === name) resetUserForm();
            await loadUsers(); message('FTP-Benutzer wurde gelöscht.', true);
        } catch (error) { message(`FTP-Benutzer konnte nicht gelöscht werden: ${error.message}`); }
    }

    function updateTLSRequirements() {
        const required = document.getElementById('ftpEnabled').value === 'true' && document.getElementById('ftpTLSMode').value !== 'disabled';
        document.getElementById('ftpCertificatePath').required = required;
        document.getElementById('ftpPrivateKeyPath').required = required;
    }

    async function loadUsers() { renderUsers((await request('GET', 'users')).users); }
    async function loadCertificate() {
        try { renderCertificate(await request('GET', 'certificate')); }
        catch (error) { certificateState.textContent = 'Fehler'; certificateState.className = 'pill offline'; certificateSummary.textContent = error.message; }
    }
    async function loadAll() {
        try {
            await loadStorages();
            const [config, status, listing] = await Promise.all([request('GET', 'config'), request('GET', 'status'), request('GET', 'users')]);
            populateConfig(config); renderStatus(status); renderUsers(listing.users);
            await loadCertificate();
        } catch (error) {
            serviceButtons.forEach((item) => { item.disabled = true; });
            state.textContent = 'Status nicht verfügbar'; state.className = 'status-label stopped';
            message(`FTP/FTPS-Konfiguration konnte nicht geladen werden: ${error.message}`);
        }
    }

    async function control(action) {
        serviceButtons.forEach((item) => { item.disabled = true; });
        try {
            const result = await request('POST', action);
            renderStatus(result); populateConfig(await request('GET', 'config'));
            message(`FTP/FTPS-Dienst wurde ${action === 'start' ? 'gestartet' : action === 'stop' ? 'gestoppt' : 'neu gestartet'}.`, true);
        } catch (error) { message(`FTP/FTPS-Aktion fehlgeschlagen: ${error.message}`); await loadAll(); }
    }

    configForm.addEventListener('submit', async (event) => {
        event.preventDefault(); updateTLSRequirements();
        if (!configForm.reportValidity()) return;
        const save = document.getElementById('saveFTPConfig'); save.disabled = true;
        try {
            const config = await request('PUT', 'config', configPayload());
            populateConfig(config); renderStatus(await request('GET', 'status'));
            message('FTP/FTPS-Konfiguration wurde gespeichert und angewendet.', true);
        } catch (error) { message(`FTP/FTPS-Konfiguration konnte nicht gespeichert werden: ${error.message}`); }
        finally { save.disabled = false; }
    });

    userForm.addEventListener('submit', async (event) => {
        event.preventDefault(); if (!userForm.reportValidity()) return;
        const data = new FormData(userForm);
        const selected=document.getElementById('ftpStorage').selectedOptions[0];
        const payload = {username: String(data.get('username')).trim(), password: String(data.get('password')), storageId: String(data.get('storageId')), root: selected?.dataset.path || '', canRead: data.get('canRead') === 'true', canWrite: data.get('canWrite') === 'true', enabled: data.get('enabled') === 'true'};
        if (!payload.canRead && !payload.canWrite) { message('Mindestens Download oder Upload muss erlaubt sein.'); return; }
        const save = document.getElementById('saveFTPUser'); save.disabled = true;
        try { renderUsers((await request('POST', 'users', payload)).users); resetUserForm(); message('FTP-Benutzer wurde sicher gespeichert.', true); }
        catch (error) { message(`FTP-Benutzer konnte nicht gespeichert werden: ${error.message}`); }
        finally { save.disabled = false; }
    });

    document.getElementById('ftpEnabled').addEventListener('change', updateTLSRequirements);
    document.getElementById('ftpTLSMode').addEventListener('change', updateTLSRequirements);
    cancelEdit.addEventListener('click', resetUserForm);
    startButton.addEventListener('click', () => control('start'));
    stopButton.addEventListener('click', () => { if (window.confirm('FTP/FTPS-Dienst jetzt stoppen?')) control('stop'); });
    restartButton.addEventListener('click', () => { if (window.confirm('FTP/FTPS-Dienst jetzt neu starten? Bestehende Sitzungen werden getrennt.')) control('restart'); });
    generateCertificateButton.addEventListener('click', async () => {
        const names = document.getElementById('ftpCertificateNames').value.split(',').map((value) => value.trim()).filter(Boolean);
        const validDays = Number(document.getElementById('ftpCertificateDays').value);
        if (names.length === 0) { message('Mindestens ein DNS-Name oder eine IP-Adresse ist erforderlich.'); return; }
        if (!window.confirm('Ein neues selbstsigniertes FTPS-Zertifikat erzeugen und ein vorhandenes Zertifikat ersetzen?')) return;
        generateCertificateButton.disabled = true;
        try { renderCertificate(await request('POST', 'certificate-generate', {names, validDays})); populateConfig(await request('GET', 'config')); message('Selbstsigniertes FTPS-Zertifikat wurde erzeugt und sicher gespeichert.', true); }
        catch (error) { message(`FTPS-Zertifikat konnte nicht erzeugt werden: ${error.message}`); }
        finally { generateCertificateButton.disabled = false; }
    });
    importCertificateButton.addEventListener('click', async () => {
        const certificate = document.getElementById('ftpCertificateFile').files?.[0];
        const privateKey = document.getElementById('ftpPrivateKeyFile').files?.[0];
        if (!certificate || !privateKey) { message('Bitte Zertifikat und privaten Schlüssel auswählen.'); return; }
        if (certificate.size > 1048576 || privateKey.size > 1048576) { message('Zertifikat und Schlüssel dürfen jeweils maximal 1 MiB groß sein.'); return; }
        if (!window.confirm('Das vorhandene FTPS-Zertifikat und den privaten Schlüssel ersetzen?')) return;
        importCertificateButton.disabled = true;
        try {
            renderCertificate(await request('POST', 'certificate-import', {certificate: await certificate.text(), privateKey: await privateKey.text()}));
            document.getElementById('ftpCertificateFile').value = ''; document.getElementById('ftpPrivateKeyFile').value = '';
            populateConfig(await request('GET', 'config')); message('FTPS-Zertifikat wurde geprüft und sicher importiert.', true);
        } catch (error) { message(`FTPS-Zertifikat konnte nicht importiert werden: ${error.message}`); }
        finally { importCertificateButton.disabled = false; }
    });
    resetUserForm();
    loadAll();
})();
