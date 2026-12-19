(() => {
    'use strict';
    const byId = (id) => document.getElementById(id);
    const formatDate = (value) => value ? new Intl.DateTimeFormat(document.documentElement.lang || 'de', {dateStyle: 'medium', timeStyle: 'medium'}).format(new Date(value)) : '–';
    const setText = (id, value) => { byId(id).textContent = value ?? '–'; };
    const alert = byId('updateAlert');
	const csrfToken = document.querySelector('.main-content')?.dataset.csrfToken || '';

    function showError(message) { alert.textContent = message; alert.classList.remove('hidden'); }
    function clearError() { alert.textContent = ''; alert.classList.add('hidden'); }
    function yesNo(value) { return value ? 'Ja' : 'Nein'; }

    function render(data) {
        setText('currentVersion', data.currentVersion);
        setText('updateChannel', data.channel === 'preview' ? 'Preview' : 'Stable');
        setText('checkedAt', formatDate(data.checkedAt));
        const manifest = data.manifest || null;
		const upgradePath = Array.isArray(data.upgradePath) ? data.upgradePath : [];
        setText('availableVersion', manifest?.version || '–');
		setText('upgradePath', upgradePath.length ? [data.currentVersion, ...upgradePath].join(' → ') : 'Kein Update erforderlich');
		setText('releasedAt', formatDate(manifest?.published_at));
		setText('requiresRestart', manifest ? `${upgradePath.length || 1}` : '–');
		setText('rollbackSupported', manifest ? 'Ja' : '–');
        const notes = byId('releaseNotes');
		notes.classList.add('hidden');
		byId('stageUpdate').classList.toggle('hidden', !data.updateAvailable || !data.verified);
        if (!data.configured) {
            setText('updateTitle', 'Updatequelle nicht konfiguriert');
            setText('updatePill', 'Einrichtung nötig');
            setText('updateMessage', 'Hinterlege HELENATRIX_UPDATE_MANIFEST_URL in der Docker-Konfiguration und starte den Stack neu.');
        } else if (data.updateAvailable) {
            setText('updateTitle', 'Neue Version verfügbar');
            setText('updatePill', 'Update verfügbar');
			setText('updateMessage', upgradePath.length > 1 ? `${manifest.version} wird über ${upgradePath.length} signierte und kompatible Update-Schritte installiert.` : `${manifest.version} ist neuer als die installierte Version ${data.currentVersion}. Das signierte Manifest wurde erfolgreich geprüft.`);
        } else {
            setText('updateTitle', 'Helenatrix ist aktuell');
            setText('updatePill', 'Aktuell');
            setText('updateMessage', 'Für den ausgewählten Update-Kanal ist keine neuere Version verfügbar.');
        }
    }

	async function stage() {
		const button = byId('stageUpdate');
		button.disabled = true;
		clearError();
		setText('stageResult', 'Update wird heruntergeladen und kryptografisch geprüft …');
		try {
			const response = await fetch('update-api.php', {method: 'POST', headers: {'Accept': 'application/json', 'X-CSRF-Token': csrfToken}});
			const data = await response.json().catch(() => ({}));
			if (!response.ok) throw new Error(data.detail || data.error || `HTTP ${response.status}`);
			const steps = Array.isArray(data.steps) ? data.steps.length : 1;
			setText('stageResult', `${steps} Update-Schritt${steps === 1 ? '' : 'e'} wurde${steps === 1 ? '' : 'n'} vollständig heruntergeladen und kryptografisch geprüft.`);
			byId('installUpdate').classList.remove('hidden');
		} catch (error) {
			showError(`Update konnte nicht bereitgestellt werden: ${error.message}`);
			setText('stageResult', 'Bereitstellung fehlgeschlagen. Das laufende System wurde nicht verändert.');
		} finally {
			button.disabled = false;
		}
	}

	async function install() {
		if (!window.confirm('Das Update wird jetzt installiert. Zuvor wird ein verschlüsseltes Komplettbackup erstellt. Bei einem Fehler versucht Helenatrix automatisch ein Rollback. Fortfahren?')) return;
		const button = byId('installUpdate');
		button.disabled = true;
		clearError();
		setText('installState', 'Beauftragt');
		setText('stageResult', 'Der Installationsauftrag wird geprüft …');
		try {
			const response = await fetch('update-api.php?action=install', {method: 'POST', headers: {'Accept': 'application/json', 'X-CSRF-Token': csrfToken}});
			const data = await response.json().catch(() => ({}));
			if (!response.ok) throw new Error(data.detail || data.error || `HTTP ${response.status}`);
			const steps = Array.isArray(data.steps) ? data.steps.length : 1;
			setText('stageResult', `Installation von ${data.version} in ${steps} geprüftem Update-Schritt${steps === 1 ? '' : 'en'} wurde sicher beauftragt.`);
			pollInstallStatus();
		} catch (error) {
			showError(`Installation konnte nicht beauftragt werden: ${error.message}`);
			setText('installState', 'Fehler');
			button.disabled = false;
		}
	}

	async function pollInstallStatus() {
		try {
			const response = await fetch('update-api.php?action=install-status', {headers: {'Accept': 'application/json'}, cache: 'no-store'});
			const data = await response.json().catch(() => ({}));
			if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
			const labels = {idle: 'Bereit', installing: 'Installation läuft', succeeded: 'Erfolgreich', failed: 'Fehlgeschlagen', unknown: 'Unbekannt'};
			setText('installState', labels[data.state] || data.state);
			if (data.message) setText('stageResult', data.totalSteps ? `${data.message} (${data.currentStep || 0}/${data.totalSteps})` : data.message);
			if (data.state === 'installing' || data.state === 'idle') window.setTimeout(pollInstallStatus, 3000);
			else byId('installUpdate').disabled = data.state === 'succeeded';
		} catch (_) {
			setText('installState', 'Dienst wird neu gestartet');
			window.setTimeout(pollInstallStatus, 5000);
		}
	}

    async function check() {
        const button = byId('checkUpdates');
        button.disabled = true; setText('updatePill', 'Prüfung läuft'); clearError();
        try {
            const response = await fetch('update-api.php', {headers: {'Accept': 'application/json'}, cache: 'no-store'});
            const data = await response.json().catch(() => ({}));
            if (!response.ok) throw new Error(data.detail || data.error || `HTTP ${response.status}`);
            render(data);
        } catch (error) {
            setText('updateTitle', 'Updateprüfung fehlgeschlagen'); setText('updatePill', 'Fehler');
            showError(`Updates konnten nicht geprüft werden: ${error.message}`);
        } finally { button.disabled = false; }
    }

    byId('checkUpdates').addEventListener('click', check);
	byId('stageUpdate').addEventListener('click', stage);
	byId('installUpdate').addEventListener('click', install);
	pollInstallStatus();
    check();
})();
