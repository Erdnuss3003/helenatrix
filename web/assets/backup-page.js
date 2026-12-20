(() => {
    'use strict';
    const $ = (id) => document.getElementById(id);
    const csrfToken = window.HELENATRIX_BACKUPS?.csrfToken || '';
    const locale = window.HELENATRIX_I18N?.locale || 'en-GB';
    const rows = $('backupRows');
    const alert = $('backupAlert');
    let busy = false;

    const escapeHTML = (value) => String(value ?? '').replace(/[&<>'"]/g, (character) => ({'&':'&amp;','<':'&lt;','>':'&gt;',"'":'&#39;','"':'&quot;'})[character]);
    const formatBytes = (value) => { let size=Number(value)||0, unit=0; const units=['B','KB','MB','GB','TB']; while(size>=1024&&unit<4){size/=1024;unit++;} return `${size.toLocaleString(locale,{maximumFractionDigits:unit?1:0})} ${units[unit]}`; };
    const formatDate = (value) => value ? new Intl.DateTimeFormat(locale,{dateStyle:'short',timeStyle:'medium'}).format(new Date(value)) : '–';
    function showError(message) { alert.textContent=message; alert.classList.remove('hidden'); }
    function clearError() { alert.classList.add('hidden'); }

    async function request(action, options={}) {
        const response=await fetch(`backup-api.php?action=${action}`,{cache:'no-store',headers:{Accept:'application/json',...(options.body?{'Content-Type':'application/json','X-CSRF-Token':csrfToken}:{})},...options});
        const data=await response.json().catch(()=>({}));
        if(!response.ok) throw new Error(data.error||`Fehler ${response.status}`);
        return data;
    }

    function renderOperation(operation={}) {
        const active=operation.status==='pending'||operation.status==='running';
        $('operationPill').textContent=({pending:'Wartet',running:'Läuft',success:'Erfolgreich',failed:'Fehlgeschlagen'})[operation.status]||'Bereit';
        $('operationPill').className=`pill ${operation.status==='success'?'online':operation.status==='failed'?'offline':''}`;
        const labels={create:'Backup erstellen',verify:'Backup prüfen',restore:'Backup wiederherstellen'};
        $('operationTitle').textContent=operation.action ? `${labels[operation.action]||operation.action}${operation.name?` · ${operation.name}`:''}` : 'Kein Vorgang aktiv';
        $('operationTime').textContent=operation.updatedAt?formatDate(operation.updatedAt):'–';
        $('operationMessage').textContent=operation.message||'';
        $('createBackup').disabled=active;
        rows.querySelectorAll('button').forEach((button)=>{button.disabled=active;});
    }

    function render(data) {
        const backups=Array.isArray(data.backups)?data.backups:[];
        $('backupCount').textContent=`${backups.length} Einträge`;
        rows.innerHTML=backups.length?backups.map((backup)=>`<tr><td class="file-name">${escapeHTML(backup.name)}</td><td><span class="pill ${backup.encrypted?'':'warning'}">${backup.encrypted?'Verschlüsselt':'Unverschlüsselt'}</span></td><td>${formatDate(backup.modifiedAt)}</td><td>${formatBytes(backup.size)}</td><td><div class="backup-actions"><a class="button secondary compact-button" href="backup-api.php?action=download&amp;name=${encodeURIComponent(backup.name)}">Herunterladen</a><button class="button secondary compact-button" data-action="verify" data-name="${escapeHTML(backup.name)}">Prüfen</button><button class="button danger compact-button" data-action="restore" data-name="${escapeHTML(backup.name)}">Wiederherstellen</button></div></td></tr>`).join(''):'<tr><td colspan="5" class="empty-state">Keine Komplettbackups vorhanden.</td></tr>';
        renderOperation(data.operation);
    }

    async function load() { if(busy)return; busy=true; try{render(await request('list'));clearError();}catch(error){showError(`Backups konnten nicht geladen werden: ${error.message}`);}finally{busy=false;} }
    async function run(action,name='') {
        if(action==='restore') {
            const confirmation=window.prompt(`Das Backup ${name} ersetzt Datenbank, Konfiguration, Benutzer, Dateien und Installations-ID. Vorher wird automatisch ein Sicherheitsbackup erstellt. Zum Fortfahren WIEDERHERSTELLEN eingeben:`);
            if(confirmation!=='WIEDERHERSTELLEN') return;
        }
        try{await request('run',{method:'POST',body:JSON.stringify({action,name})});await load();}catch(error){showError(`Vorgang konnte nicht gestartet werden: ${error.message}`);}
    }
    rows.addEventListener('click',(event)=>{const button=event.target.closest('button[data-action]');if(button)run(button.dataset.action,button.dataset.name);});
    $('createBackup').addEventListener('click',()=>run('create'));
    $('refreshBackups').addEventListener('click',load);
    load(); window.setInterval(load,3000);
})();
