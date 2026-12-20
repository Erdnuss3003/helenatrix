(() => {
    'use strict';

    const apiBase = window.HELENATRIX_CONFIG?.apiBase || 'api-proxy.php?resource=';
    const locale = window.HELENATRIX_I18N?.locale || 'en-GB';
    const elements = {
        activeRows: document.getElementById('activeTransferRows'),
        historyRows: document.getElementById('historyTransferRows'),
        activeBadge: document.getElementById('activeNavBadge'),
        lastUpdate: document.getElementById('lastUpdate'),
        refreshButton: document.getElementById('refreshButton'),
        errorAlert: document.getElementById('errorAlert')
    };
    let refreshInFlight = false;
    let refreshQueued = false;

    async function refresh() {
        if (refreshInFlight) {
            refreshQueued = true;
            return;
        }
        refreshInFlight = true;
        elements.refreshButton.disabled = true;
        try {
            const response = await fetch(`${apiBase}/transfers`, { headers: { Accept: 'application/json' }, cache: 'no-store' });
            if (!response.ok) throw new Error(`API-Fehler ${response.status}`);
            const result = await response.json();
            renderTransfers(result.transfers || []);
            elements.errorAlert.classList.add('hidden');
            elements.lastUpdate.textContent = `Aktualisiert ${new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date())}`;
        } catch (error) {
            elements.errorAlert.textContent = `Die Transferdaten sind nicht erreichbar: ${error.message}`;
            elements.errorAlert.classList.remove('hidden');
        } finally {
            elements.refreshButton.disabled = false;
            refreshInFlight = false;
            if (refreshQueued) {
                refreshQueued = false;
                window.setTimeout(refresh, 100);
            }
        }
    }

    function renderTransfers(transfers) {
        const active = transfers.filter((transfer) => transfer.status === 'running');
        const history = transfers.filter((transfer) => transfer.status !== 'running');
        elements.activeBadge.textContent = active.length;
        elements.activeRows.innerHTML = active.length
            ? active.map((transfer) => transferRow(transfer, true)).join('')
            : '<tr><td colspan="6" class="empty-state">Derzeit keine aktiven Transfers.</td></tr>';
        elements.historyRows.innerHTML = history.length
            ? history.slice(0, 50).map((transfer) => transferRow(transfer, false)).join('')
            : '<tr><td colspan="6" class="empty-state">Noch keine abgeschlossenen Transfers vorhanden.</td></tr>';
    }

    function transferRow(transfer, showProgress) {
        const progress = Math.min(Math.max(Number(transfer.progress) || 0, 0), 100);
        const knownSize = Number(transfer.size) >= 0;
        const sizeSuffix = knownSize ? ` / ${formatBytes(transfer.size)}` : '';
        const transferValue = showProgress
            ? `<div class="progress-track"><span style="width:${progress}%"></span></div><span class="progress-value">${progress.toFixed(0)} % · ${formatBytes(transfer.transferredBytes)}${sizeSuffix}</span>`
            : `<span class="transfer-bytes">${formatBytes(transfer.transferredBytes)}</span>`;
        return `<tr><td class="file-name">${escapeHTML(transfer.file)}<small class="transfer-direction">${protocolText(transfer.protocol)} · ${directionText(transfer.direction)}</small></td><td>${escapeHTML(transfer.client)}</td><td><span class="status-label ${escapeHTML(transfer.status)}">${statusText(transfer.status)}</span></td><td>${transferValue}</td><td>${formatSpeed(transfer.speedBytesPerSecond)}</td><td>${formatDate(transfer.startedAt)}</td></tr>`;
    }

    function directionText(direction) { return ({ upload: 'Upload', download: 'Download', list: 'Verzeichnisliste' })[direction] || escapeHTML(direction); }
    function protocolText(protocol) { return escapeHTML(String(protocol || 'tftp').toUpperCase()); }
    function statusText(status) { return ({ running: 'Aktiv', completed: 'Fertig', failed: 'Fehler' })[status] || escapeHTML(status); }
    function formatDate(value) { return value ? new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' }).format(new Date(value)) : '–'; }
    function formatSpeed(value) { return Number(value) > 0 ? `${formatBytes(value)}/s` : '–'; }
    function formatBytes(value) {
        let bytes = Number(value) || 0;
        const units = ['B', 'KB', 'MB', 'GB', 'TB'];
        let unit = 0;
        while (bytes >= 1024 && unit < units.length - 1) { bytes /= 1024; unit += 1; }
        return `${bytes.toLocaleString(locale, { maximumFractionDigits: unit ? 1 : 0 })} ${units[unit]}`;
    }
    function escapeHTML(value) { return String(value ?? '').replace(/[&<>'"]/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' })[character]); }

    elements.refreshButton.addEventListener('click', refresh);
    document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
    refresh();
    window.setInterval(refresh, 1000);
})();
