(() => {
    'use strict';

    const apiBase = window.HELENATRIX_CONFIG?.apiBase || 'api-proxy.php?resource=';
    const csrfToken = window.HELENATRIX_CONFIG?.csrfToken || '';
    const canWriteFiles = Boolean(window.HELENATRIX_CONFIG?.canWriteFiles);
    const locale = window.HELENATRIX_I18N?.locale || 'de-DE';
    const tr = window.tftpTranslate || ((value) => value);
    const state = { refreshTimer: null, refreshInFlight: false, refreshQueued: false };
    const $ = (id) => document.getElementById(id);

    const elements = {
        connectionDot: $('connectionDot'),
        connectionText: $('connectionText'),
        servicePill: $('servicePill'),
        serviceStatus: $('serviceStatus'),
        serviceAddress: $('serviceAddress'),
        activeCount: $('activeCount'),
        completedCount: $('completedCount'),
        fileCount: $('fileCount'),
        storageSize: $('storageSize'),
        activeNavBadge: $('activeNavBadge'),
        activeTransferRows: $('activeTransferRows'),
        historyTransferRows: $('historyTransferRows'),
        fileGrid: $('fileGrid'),
        rootPath: $('rootPath'),
        lastUpdate: $('lastUpdate'),
        errorAlert: $('errorAlert'),
        refreshButton: $('refreshButton'),
        cpuUsage: $('cpuUsage'), cpuMeter: $('cpuMeter'), cpuChart: $('cpuChart'),
        memoryUsage: $('memoryUsage'), memoryDetail: $('memoryDetail'), memoryChart: $('memoryChart'),
        networkUsage: $('networkUsage'), networkTotal: $('networkTotal'), networkChart: $('networkChart'),
        backupPill: $('backupPill'), backupStatus: $('backupStatus'), backupTimestamp: $('backupTimestamp'),
        rehearsalPill: $('rehearsalPill'), rehearsalStatus: $('rehearsalStatus'), rehearsalTimestamp: $('rehearsalTimestamp'),
        fileInput: $('fileInput'),
        dropZone: $('dropZone'),
        uploadList: $('uploadList')
    };

    async function fetchJSON(path) {
        let lastError = null;
        for (let attempt = 0; attempt < 3; attempt += 1) {
            try {
                const response = await fetch(`${apiBase}${path}`, { headers: { Accept: 'application/json' }, cache: 'no-store' });
                if (!response.ok) throw new Error(`API-Fehler ${response.status}`);
                return await response.json();
            } catch (error) {
                lastError = error;
                if (attempt < 2) await new Promise((resolve) => window.setTimeout(resolve, 250 * (attempt + 1)));
            }
        }
        throw lastError;
    }

    async function refresh() {
        if (state.refreshInFlight) {
            state.refreshQueued = true;
            return;
        }
        state.refreshInFlight = true;
        elements.refreshButton.disabled = true;
        try {
            const [status, files, metrics, backupStatus] = await Promise.all([
                fetchJSON('/status'),
                fetchJSON('/files'),
                fetchJSON('/metrics'),
                fetchJSON('/backup-status')
            ]);
            renderStatus(status);
            renderFiles(files.files || []);
            renderMetrics(metrics);
            renderBackupStatus(backupStatus);
            setConnection(true);
            hideError();
            elements.lastUpdate.textContent = `Aktualisiert ${new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date())}`;
        } catch (error) {
            setConnection(false);
            showError(`Die TFTP-API ist nicht erreichbar: ${error.message}`);
        } finally {
            elements.refreshButton.disabled = false;
            state.refreshInFlight = false;
            if (state.refreshQueued) {
                state.refreshQueued = false;
                window.setTimeout(refresh, 100);
            }
        }
    }

    function renderBackupStatus(data) {
        renderBackupTask(data.backup || {}, elements.backupPill, elements.backupStatus, elements.backupTimestamp);
        renderBackupTask(data.rehearsal || {}, elements.rehearsalPill, elements.rehearsalStatus, elements.rehearsalTimestamp);
    }

    function renderBackupTask(task, pill, status, timestamp) {
        const known = task.status === 'success' || task.status === 'failed';
        const successful = task.status === 'success';
        status.textContent = known ? (successful ? 'Erfolgreich' : 'Fehlgeschlagen') : 'Unbekannt';
        pill.textContent = known ? (successful ? 'In Ordnung' : 'Prüfung erforderlich') : 'Noch nicht ausgeführt';
        pill.className = `pill ${known ? (successful ? 'online' : 'offline') : ''}`;
        timestamp.textContent = known ? formatDate(task.timestamp) : 'Kein Lauf protokolliert';
    }

    function renderMetrics(data) {
        const current = data.current || {};
        const history = Array.isArray(data.history) ? data.history : [];
        const cpu = clamp(Number(current.cpuPercent) || 0, 0, 100);
        elements.cpuUsage.textContent = `${cpu.toLocaleString(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} %`;
        elements.cpuMeter.style.width = `${cpu}%`;
        elements.memoryUsage.textContent = formatBytes(current.memoryBytes);
        elements.memoryDetail.textContent = 'Aktuell belegt';
        elements.networkUsage.textContent = `${formatBytes(current.networkBytesPerSecond)}/s`;
        elements.networkTotal.textContent = `${formatBytes(current.networkTotalBytes)} seit Dienststart`;
        renderSparkline(elements.cpuChart, history.map((sample) => Number(sample.cpuPercent) || 0), 100);
        renderSparkline(elements.memoryChart, history.map((sample) => Number(sample.memoryBytes) || 0));
        renderSparkline(elements.networkChart, history.map((sample) => Number(sample.networkBytesPerSecond) || 0));
    }

    function renderSparkline(element, values, fixedMaximum = 0) {
        if (!element || values.length < 2) {
            if (element) element.setAttribute('points', '');
            return;
        }
        const maximum = fixedMaximum || Math.max(...values, 1);
        const points = values.map((value, index) => {
            const x = index / (values.length - 1) * 100;
            const y = 31 - clamp(value / maximum, 0, 1) * 29;
            return `${x.toFixed(2)},${y.toFixed(2)}`;
        }).join(' ');
        element.setAttribute('points', points);
    }

    function renderStatus(data) {
        const updateNotice = document.getElementById('updateNotice');
        if (updateNotice) {
            const update = data.update;
            updateNotice.classList.toggle('hidden', !update?.updateAvailable);
            const text = document.getElementById('updateNoticeText');
            text.textContent = update?.updateAvailable
                ? `Helenatrix ${update.version} steht zur Installation bereit.${update.checkFailed ? ' Die letzte erneute Prüfung ist fehlgeschlagen.' : ''}`
                : '';
        }
        const running = Boolean(data.tftp?.running);
        elements.serviceStatus.textContent = running ? 'Online' : 'Offline';
        elements.serviceAddress.textContent = data.tftp?.address || 'Nicht gebunden';
        elements.servicePill.textContent = running ? 'Betriebsbereit' : 'Gestoppt';
        elements.servicePill.className = `pill ${running ? 'online' : 'offline'}`;
        elements.activeCount.textContent = data.transfers?.active ?? 0;
        elements.completedCount.textContent = data.transfers?.completed ?? 0;
        elements.activeNavBadge.textContent = data.transfers?.active ?? 0;
        if (elements.rootPath) elements.rootPath.textContent = data.tftp?.root || '–';
    }

    function renderTransfers(transfers) {
        const active = transfers.filter((transfer) => transfer.status === 'running');
        const history = transfers.filter((transfer) => transfer.status !== 'running');

        elements.activeTransferRows.innerHTML = active.length
            ? active.map((transfer) => transferRow(transfer, true)).join('')
            : '<tr><td colspan="6" class="empty-state">Derzeit keine aktiven Transfers.</td></tr>';

        elements.historyTransferRows.innerHTML = history.length
            ? history.slice(0, 50).map((transfer) => transferRow(transfer, false)).join('')
            : '<tr><td colspan="6" class="empty-state">Noch keine abgeschlossenen Transfers vorhanden.</td></tr>';
    }

    function transferRow(transfer, showProgress) {
            const progress = clamp(Number(transfer.progress) || 0, 0, 100);
            const knownSize = Number(transfer.size) >= 0;
            const sizeSuffix = knownSize ? ` / ${formatBytes(transfer.size)}` : '';
            const transferValue = showProgress
                ? `<div class="progress-track"><span style="width:${progress}%"></span></div><span class="progress-value">${progress.toFixed(0)} % · ${formatBytes(transfer.transferredBytes)}${sizeSuffix}</span>`
                : `<span class="transfer-bytes">${formatBytes(transfer.transferredBytes)}</span>`;
            return `<tr>
                <td class="file-name">${escapeHTML(transfer.file)}<small class="transfer-direction">${protocolText(transfer.protocol)} · ${directionText(transfer.direction)}</small></td>
                <td>${escapeHTML(transfer.client)}</td>
                <td><span class="status-label ${escapeHTML(transfer.status)}">${statusText(transfer.status)}</span></td>
                <td>${transferValue}</td>
                <td>${formatSpeed(transfer.speedBytesPerSecond)}</td>
                <td>${formatDate(transfer.startedAt)}</td>
            </tr>`;
    }

    function directionText(direction) { return ({ upload: 'Upload', download: 'Download', list: 'Verzeichnisliste' })[direction] || escapeHTML(direction); }
    function protocolText(protocol) { return escapeHTML(String(protocol || 'tftp').toUpperCase()); }

    function renderFiles(files) {
        const visibleFiles = files.filter((file) => file.path !== '.gitkeep');
        const totalSize = visibleFiles.reduce((sum, file) => sum + Number(file.size || 0), 0);
        elements.fileCount.textContent = visibleFiles.length;
        elements.storageSize.textContent = `${formatBytes(totalSize)} gespeichert`;
        if (!elements.fileGrid) return;
        if (!visibleFiles.length) {
            elements.fileGrid.innerHTML = '<div class="empty-state">Keine Dateien im TFTP-Speicher.</div>';
            return;
        }
        elements.fileGrid.innerHTML = visibleFiles.map((file) => `<article class="file-item" data-file-path="${escapeHTML(file.path)}">
            <span class="file-symbol">${escapeHTML(extension(file.path))}</span>
            <div class="file-info"><strong title="${escapeHTML(file.path)}">${escapeHTML(file.path)}</strong><span>${formatBytes(file.size)} · ${formatDate(file.modifiedAt)}</span></div>
            <div class="file-actions">
                <a class="file-action" href="files.php?action=download&amp;path=${encodeURIComponent(file.path)}" title="Herunterladen" aria-label="${escapeHTML(file.path)} herunterladen">↓</a>
                ${canWriteFiles ? `<button class="file-action rename" type="button" title="Umbenennen" aria-label="${escapeHTML(file.path)} umbenennen">✎</button><button class="file-action delete" type="button" title="Löschen" aria-label="${escapeHTML(file.path)} löschen">×</button>` : ''}
            </div>
        </article>`).join('');
    }

    async function fileAction(action, payload) {
        const response = await fetch(`files.php?action=${action}`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrfToken },
            body: JSON.stringify(payload)
        });
        if (response.status === 204) return null;
        const result = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(result.error || `Fehler ${response.status}`);
        return result;
    }

    async function handleFileAction(event) {
        const button = event.target.closest('button.file-action');
        if (!button) return;
        const item = button.closest('.file-item');
        const path = item?.dataset.filePath;
        if (!path) return;
        if (button.classList.contains('delete')) {
            if (!window.confirm(tr(`Datei „${path}“ wirklich löschen?`))) return;
            try {
                await fileAction('delete', { path });
                await refresh();
            } catch (error) {
                showError(`Löschen fehlgeschlagen: ${error.message}`);
            }
            return;
        }
        if (button.classList.contains('rename')) {
            const currentName = path.split('/').pop();
            const newName = window.prompt(tr('Neuer Dateiname:'), currentName);
            if (!newName || newName === currentName) return;
            try {
                await fileAction('rename', { path, newName });
                await refresh();
            } catch (error) {
                showError(`Umbenennen fehlgeschlagen: ${error.message}`);
            }
        }
    }

    function queueUploads(files) {
        const selected = Array.from(files || []);
        if (!selected.length) return;
        elements.uploadList.classList.remove('hidden');
        selected.forEach(uploadFile);
        elements.fileInput.value = '';
    }

    function uploadFile(file) {
        const id = `upload-${Date.now()}-${Math.random().toString(16).slice(2)}`;
        const item = document.createElement('div');
        item.className = 'upload-item';
        item.id = id;
        item.innerHTML = `<span class="upload-name" title="${escapeHTML(file.name)}">${escapeHTML(file.name)}</span><div class="upload-progress"><span></span></div><span class="upload-status">Wartet …</span>`;
        elements.uploadList.prepend(item);
        const progress = item.querySelector('.upload-progress span');
        const status = item.querySelector('.upload-status');
        const data = new FormData();
        data.append('file', file, file.name);
        const request = new XMLHttpRequest();
        request.open('POST', 'upload.php');
        request.responseType = 'json';
        request.setRequestHeader('X-CSRF-Token', csrfToken);
        request.upload.addEventListener('progress', (event) => {
            if (!event.lengthComputable) return;
            const percent = clamp(event.loaded / event.total * 100, 0, 100);
            progress.style.width = `${percent}%`;
            status.textContent = `${percent.toFixed(0)} %`;
        });
        request.upload.addEventListener('load', () => {
            progress.style.width = '100%';
            status.textContent = 'Wird gespeichert …';
        });
        request.addEventListener('load', () => {
            if (request.status >= 200 && request.status < 300) {
                item.classList.add('success');
                progress.style.width = '100%';
                status.textContent = 'Fertig';
                refresh();
                return;
            }
            item.classList.add('error');
            status.textContent = request.response?.error || `Fehler ${request.status}`;
        });
        request.addEventListener('error', () => {
            item.classList.add('error');
            status.textContent = 'Netzwerkfehler';
        });
        request.send(data);
    }

    function setConnection(online, message = '') {
        elements.connectionDot.className = `status-dot ${online ? 'online' : 'offline'}`;
        elements.connectionText.textContent = message || (online ? 'API verbunden' : 'API nicht erreichbar');
    }

    function showError(message) {
        elements.errorAlert.textContent = message;
        elements.errorAlert.classList.remove('hidden');
    }

    function hideError() { elements.errorAlert.classList.add('hidden'); }
    function clamp(value, min, max) { return Math.min(Math.max(value, min), max); }
    function extension(path) { const part = path.split('.').pop(); return part && part !== path ? part.slice(0, 4).toUpperCase() : 'FILE'; }
    function statusText(status) { return ({ running: 'Aktiv', completed: 'Fertig', failed: 'Fehler' })[status] || status; }
    function formatDate(value) { return value ? new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' }).format(new Date(value)) : '–'; }
    function formatSpeed(value) { return Number(value) > 0 ? `${formatBytes(value)}/s` : '–'; }
    function formatBytes(value) {
        let bytes = Number(value) || 0;
        const units = ['B', 'KB', 'MB', 'GB', 'TB'];
        let unit = 0;
        while (bytes >= 1024 && unit < units.length - 1) { bytes /= 1024; unit += 1; }
        return `${bytes.toLocaleString(locale, { maximumFractionDigits: unit ? 1 : 0 })} ${units[unit]}`;
    }
    function escapeHTML(value) {
        return String(value ?? '').replace(/[&<>'"]/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' })[character]);
    }

    elements.refreshButton.addEventListener('click', refresh);
    if (elements.dropZone && elements.fileInput && elements.uploadList) {
    elements.dropZone.addEventListener('click', () => elements.fileInput.click());
    elements.fileInput.addEventListener('change', () => queueUploads(elements.fileInput.files));
    ['dragenter', 'dragover'].forEach((type) => elements.dropZone.addEventListener(type, (event) => {
        event.preventDefault();
        elements.dropZone.classList.add('dragging');
    }));
    ['dragleave', 'drop'].forEach((type) => elements.dropZone.addEventListener(type, (event) => {
        event.preventDefault();
        elements.dropZone.classList.remove('dragging');
    }));
    elements.dropZone.addEventListener('drop', (event) => queueUploads(event.dataTransfer.files));
    }
    if (elements.fileGrid) elements.fileGrid.addEventListener('click', handleFileAction);
    document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
    refresh();
    state.refreshTimer = window.setInterval(refresh, 3000);
})();
