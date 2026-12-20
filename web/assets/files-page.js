(() => {
    'use strict';

    const apiBase = window.HELENATRIX_CONFIG?.apiBase || 'api-proxy.php?resource=';
    const csrfToken = window.HELENATRIX_CONFIG?.csrfToken || '';
    const canWriteFiles = Boolean(window.HELENATRIX_CONFIG?.canWriteFiles);
    const isAdmin = Boolean(window.HELENATRIX_CONFIG?.isAdmin);
    const locale = window.HELENATRIX_I18N?.locale || 'en-GB';
    const tr = window.tftpTranslate || ((value) => value);
    const $ = (id) => document.getElementById(id);
    const elements = {
        fileGrid: $('fileGrid'), rootPath: $('rootPath'), lastUpdate: $('lastUpdate'),
        refreshButton: $('refreshButton'), errorAlert: $('errorAlert'), fileInput: $('fileInput'),
        dropZone: $('dropZone'), uploadList: $('uploadList'), storageSelect: $('storageSelect'), storageDescription: $('storageDescription')
    };
    let registry = { defaultAction: 'deny', storages: [], rules: [] };
    const selectedStorage = () => elements.storageSelect?.value || '';

    async function fetchJSON(path) {
        const response = await fetch(`${apiBase}${path}`, { headers: { Accept: 'application/json' }, cache: 'no-store' });
        if (!response.ok) throw new Error(`API-Fehler ${response.status}`);
        return response.json();
    }

    async function refresh() {
        elements.refreshButton.disabled = true;
        try {
            if (!registry.storages.length) await loadRegistry();
            const [status, files] = await Promise.all([fetchJSON('/status'), fetchJSON(`/files${selectedStorage() ? `&storage=${encodeURIComponent(selectedStorage())}` : ''}`)]);
            const storage = registry.storages.find((item) => item.id === selectedStorage());
            elements.rootPath.textContent = storage?.path || status.tftp?.root || '–';
            elements.storageDescription.textContent = storage?.description || (storage?.readOnly ? 'Schreibgeschützt' : 'Lese- und Schreibzugriff');
            renderFiles(files.files || []);
            elements.errorAlert.classList.add('hidden');
            elements.lastUpdate.textContent = `Aktualisiert ${new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date())}`;
        } catch (error) {
            showError(`Die Dateiverwaltung ist nicht erreichbar: ${error.message}`);
        } finally {
            elements.refreshButton.disabled = false;
        }
    }

    async function loadRegistry() {
        const result = await fetchJSON('/storages');
        registry = {
            defaultAction: 'deny',
            storages: Array.isArray(result?.storages) ? result.storages : [],
            rules: Array.isArray(result?.rules) ? result.rules : []
        };
        renderStorageSelect();
        renderStorageAdmin();
    }
    function renderStorageSelect() {
        const previous = elements.storageSelect.value;
        elements.storageSelect.innerHTML = (registry.storages || []).filter((item) => item.enabled).map((item) => `<option value="${escapeHTML(item.id)}">${escapeHTML(item.name)}</option>`).join('');
        if (previous && registry.storages.some((item) => item.id === previous && item.enabled)) elements.storageSelect.value = previous;
    }

    function renderFiles(files) {
        const visibleFiles = files.filter((file) => file.path !== '.gitkeep');
        if (!visibleFiles.length) {
            elements.fileGrid.innerHTML = '<div class="empty-state">Keine Dateien im TFTP-Speicher.</div>';
            return;
        }
        elements.fileGrid.innerHTML = visibleFiles.map((file) => `<article class="file-item" data-file-path="${escapeHTML(file.path)}">
            <span class="file-symbol">${escapeHTML(extension(file.path))}</span>
            <div class="file-info"><strong title="${escapeHTML(file.path)}">${escapeHTML(file.path)}</strong><span>${formatBytes(file.size)} · ${formatDate(file.modifiedAt)}</span></div>
            <div class="file-actions">
                <a class="file-action" href="files.php?action=download&amp;path=${encodeURIComponent(file.path)}&amp;storage=${encodeURIComponent(selectedStorage())}" title="Herunterladen" aria-label="${escapeHTML(file.path)} herunterladen">↓</a>
                ${canWriteFiles ? `<button class="file-action rename" type="button" title="Umbenennen" aria-label="${escapeHTML(file.path)} umbenennen">✎</button><button class="file-action delete" type="button" title="Löschen" aria-label="${escapeHTML(file.path)} löschen">×</button>` : ''}
            </div>
        </article>`).join('');
    }

    async function fileAction(action, payload) {
        const response = await fetch(`files.php?action=${action}`, {
            method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrfToken }, body: JSON.stringify(payload)
        });
        const result = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(result.error || `Fehler ${response.status}`);
    }

    async function handleFileAction(event) {
        const button = event.target.closest('button.file-action');
        if (!button) return;
        const path = button.closest('.file-item')?.dataset.filePath;
        if (!path) return;
        if (button.classList.contains('delete')) {
            if (!window.confirm(tr(`Datei „${path}“ wirklich löschen?`))) return;
            try { await fileAction(`delete&storage=${encodeURIComponent(selectedStorage())}`, { path }); await refresh(); }
            catch (error) { showError(`Löschen fehlgeschlagen: ${error.message}`); }
        } else if (button.classList.contains('rename')) {
            const currentName = path.split('/').pop();
            const newName = window.prompt(tr('Neuer Dateiname:'), currentName);
            if (!newName || newName === currentName) return;
            try { await fileAction(`rename&storage=${encodeURIComponent(selectedStorage())}`, { path, newName }); await refresh(); }
            catch (error) { showError(`Umbenennen fehlgeschlagen: ${error.message}`); }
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
        const item = document.createElement('div');
        item.className = 'upload-item';
        item.innerHTML = `<span class="upload-name" title="${escapeHTML(file.name)}">${escapeHTML(file.name)}</span><div class="upload-progress"><span></span></div><span class="upload-status">Wartet …</span>`;
        elements.uploadList.prepend(item);
        const progress = item.querySelector('.upload-progress span');
        const status = item.querySelector('.upload-status');
        const data = new FormData();
        data.append('file', file, file.name);
        const request = new XMLHttpRequest();
        request.open('POST', `upload.php?storage=${encodeURIComponent(selectedStorage())}`);
        request.responseType = 'json';
        request.setRequestHeader('X-CSRF-Token', csrfToken);
        request.upload.addEventListener('progress', (event) => {
            if (!event.lengthComputable) return;
            const percent = Math.min(Math.max(event.loaded / event.total * 100, 0), 100);
            progress.style.width = `${percent}%`;
            status.textContent = `${percent.toFixed(0)} %`;
        });
        request.upload.addEventListener('load', () => { progress.style.width = '100%'; status.textContent = 'Wird gespeichert …'; });
        request.addEventListener('load', () => {
            if (request.status >= 200 && request.status < 300) { item.classList.add('success'); status.textContent = 'Fertig'; refresh(); return; }
            item.classList.add('error'); status.textContent = request.response?.error || `Fehler ${request.status}`;
        });
        request.addEventListener('error', () => { item.classList.add('error'); status.textContent = 'Netzwerkfehler'; });
        request.send(data);
    }

    function showError(message) { elements.errorAlert.textContent = message; elements.errorAlert.classList.remove('hidden'); }
    function extension(path) { const part = path.split('.').pop(); return part && part !== path ? part.slice(0, 4).toUpperCase() : 'FILE'; }
    function formatDate(value) { return value ? new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' }).format(new Date(value)) : '–'; }
    function formatBytes(value) {
        let bytes = Number(value) || 0;
        const units = ['B', 'KB', 'MB', 'GB', 'TB'];
        let unit = 0;
        while (bytes >= 1024 && unit < units.length - 1) { bytes /= 1024; unit += 1; }
        return `${bytes.toLocaleString(locale, { maximumFractionDigits: unit ? 1 : 0 })} ${units[unit]}`;
    }
    function escapeHTML(value) { return String(value ?? '').replace(/[&<>'"]/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' })[character]); }

    function renderStorageAdmin() {
        if (!isAdmin || !$('storageRows')) return;
        $('storageRows').innerHTML = (registry.storages || []).map(storageRow).join('');
        $('storageRuleRows').innerHTML = (registry.rules || []).map(ruleRow).join('');
    }
    function storageRow(s) { const readOnly=Boolean(s.readOnly); return `<tr data-id="${escapeHTML(s.id)}"><td><div class="storage-identity"><label><span>Technische ID</span><input class="sid" value="${escapeHTML(s.id)}" placeholder="z. B. firmware-prod"></label><label><span>Anzeigename</span><input class="sname" value="${escapeHTML(s.name)}" placeholder="z. B. Firmware Produktion"></label><label><span>Beschreibung</span><input class="sdescription" value="${escapeHTML(s.description || '')}" placeholder="Optionaler Verwendungszweck"></label></div></td><td><label class="storage-field"><span>Serverpfad</span><input class="spath" value="${escapeHTML(s.path)}" placeholder="/app/external-storage/data"></label></td><td><div class="storage-options"><div class="storage-checks"><label><input class="senabled" type="checkbox" ${s.enabled?'checked':''}> Aktiv</label><label><input class="sreadonly" type="checkbox" ${readOnly?'checked':''}> Schreibgeschützt</label><label title="Vorhandene Dateien dürfen beim Upload ersetzt werden"><input class="soverwrite" type="checkbox" ${s.allowOverwrite&&!readOnly?'checked':''} ${readOnly?'disabled':''}> Überschreiben erlauben</label></div><label class="storage-quota">Quota in GiB · 0 = unbegrenzt<input class="squota" type="number" min="0" step="0.1" value="${(Number(s.quotaBytes||0)/1073741824).toFixed(s.quotaBytes?1:0)}"></label><small class="storage-usage">${formatBytes(s.usedBytes)} belegt</small></div></td><td><button class="button danger remove-storage" type="button" ${s.id==='tftp-download'||s.id==='tftp-upload'?'disabled title="Reservierter TFTP-Storage"':''}>Löschen</button></td></tr>`; }
    function ruleRow(r={}) {
        const opts=(values,current)=>values.map(([value,label])=>`<option value="${escapeHTML(value)}" ${value===current?'selected':''}>${escapeHTML(label)}</option>`).join('');
        const existingRule=Boolean(r.id);
        const id=r.id||`rule-${Date.now()}-${Math.random().toString(36).slice(2,7)}`;
        const storageOptions=[['*','Alle Storages'],...registry.storages.map(s=>[s.id,s.name||s.id])];
        const legacyOperations=r.operation==='*'?['download','upload','list','modify']:r.operation==='both'?['download','upload']:r.operation?[r.operation]:[];
        const selectedOperations=new Set(Array.isArray(r.operations)?r.operations:legacyOperations);
        const permissionChecks=[['download','Download'],['upload','Upload'],['list','Auflisten'],['modify','Ändern / Löschen']].map(([value,label])=>`<label class="acl-permission"><input class="roperation" type="checkbox" value="${value}" ${selectedOperations.has(value)?'checked':''}><span>${label}</span></label>`).join('');
        return `<tr class="acl-rule-row"><td><div class="acl-rule-identity"><button class="acl-drag-handle" type="button" draggable="true" title="Regel verschieben" aria-label="Regel verschieben">⋮⋮</button><label><span>Regelname</span><input class="rname" value="${escapeHTML(r.name||'Neue Regel')}" placeholder="z. B. Produktion erlauben"></label><input class="rid" type="hidden" value="${escapeHTML(id)}"></div></td><td><div class="acl-fields"><label><span>Client-IP oder Netzwerk</span><input class="rnetwork" value="${escapeHTML(r.network||'0.0.0.0/0')}" placeholder="z. B. 198.51.100.0/24"></label><label><span>Storage</span><select class="rstorage">${opts(storageOptions,r.storageId||'*')}</select></label></div></td><td><div class="acl-fields"><label><span>Protokoll</span><select class="rprotocol">${opts([['*','Alle Protokolle'],['tftp','TFTP'],['ftp','FTP'],['ftps','FTPS'],['sftp','SFTP']],r.protocol||'*')}</select></label><fieldset class="acl-permissions"><legend>Berechtigungen</legend><div class="acl-permission-grid">${permissionChecks}</div></fieldset></div></td><td><div class="acl-decision"><label><span>Entscheidung</span><select class="raction">${opts([['allow','Erlauben'],['deny','Blockieren']],r.action||(existingRule?'allow':'deny'))}</select></label><label class="acl-enabled"><input class="renabled" type="checkbox" ${existingRule&&r.enabled!==false?'checked':''}><span>Regel aktiv</span></label></div></td><td><button class="button danger remove-rule" type="button">Löschen</button></td></tr>`;
    }
    async function saveRegistry() {
        const storages=[...$('storageRows').rows].map(row=>({id:row.querySelector('.sid').value,name:row.querySelector('.sname').value,description:row.querySelector('.sdescription').value,path:row.querySelector('.spath').value,enabled:row.querySelector('.senabled').checked,readOnly:row.querySelector('.sreadonly').checked,allowOverwrite:row.querySelector('.soverwrite').checked,quotaBytes:Math.round((Number(row.querySelector('.squota').value)||0)*1073741824)}));
        const changedPaths=storages.filter(next=>{const old=registry.storages.find(item=>item.id===next.id);return old&&old.path.replace(/[\\/]+$/,'').toLowerCase()!==next.path.replace(/[\\/]+$/,'').toLowerCase();});
        if(changedPaths.length&&!window.confirm('Mindestens ein Storage-Pfad wurde geändert. Vorhandene Dateien werden aus Sicherheitsgründen nicht automatisch verschoben und bleiben am bisherigen Ort. Pfadänderung trotzdem speichern?'))return;
        const rules=[...$('storageRuleRows').rows].map((row,index)=>({id:row.querySelector('.rid').value,name:row.querySelector('.rname').value,network:row.querySelector('.rnetwork').value,storageId:row.querySelector('.rstorage').value,protocol:row.querySelector('.rprotocol').value,operations:[...row.querySelectorAll('.roperation:checked')].map(input=>input.value),action:row.querySelector('.raction').value,priority:(index+1)*10,enabled:row.querySelector('.renabled').checked}));
        const incompleteRule=rules.find(rule=>rule.operations.length===0);
        if(incompleteRule)throw new Error(`Regel „${incompleteRule.name||incompleteRule.id}“ benötigt mindestens eine Berechtigung.`);
        const response=await fetch('storage-api.php',{method:'PUT',headers:{'Content-Type':'application/json','X-CSRF-Token':csrfToken,Accept:'application/json'},body:JSON.stringify({defaultAction:'deny',storages,rules})});const result=await response.json();if(!response.ok)throw new Error(result.detail||result.error||`Fehler ${response.status}`);registry={defaultAction:'deny',storages:Array.isArray(result?.storages)?result.storages:[],rules:Array.isArray(result?.rules)?result.rules:[]};renderStorageSelect();renderStorageAdmin();await refresh();
    }

    elements.refreshButton.addEventListener('click', refresh);
    elements.storageSelect.addEventListener('change', refresh);
    elements.fileGrid.addEventListener('click', handleFileAction);
    if (elements.dropZone && elements.fileInput && elements.uploadList) {
        elements.dropZone.addEventListener('click', () => elements.fileInput.click());
        elements.fileInput.addEventListener('change', () => queueUploads(elements.fileInput.files));
        ['dragenter', 'dragover'].forEach((type) => elements.dropZone.addEventListener(type, (event) => { event.preventDefault(); elements.dropZone.classList.add('dragging'); }));
        ['dragleave', 'drop'].forEach((type) => elements.dropZone.addEventListener(type, (event) => { event.preventDefault(); elements.dropZone.classList.remove('dragging'); }));
        elements.dropZone.addEventListener('drop', (event) => queueUploads(event.dataTransfer.files));
    }
    if (isAdmin) {
        $('addStorage').addEventListener('click',()=>{const storage={id:`storage-${Date.now()}`,name:'Neuer Storage',description:'',path:'/app/external-storage/data',enabled:true,readOnly:false,allowOverwrite:false,quotaBytes:0};registry.storages.push(storage);const holder=document.createElement('tbody');holder.innerHTML=storageRow(storage);$('storageRows').append(holder.firstElementChild);});
        $('addStorageRule').addEventListener('click',()=>{const holder=document.createElement('tbody');holder.innerHTML=ruleRow();$('storageRuleRows').append(holder.firstElementChild);});
        $('storageRows').addEventListener('click',(e)=>{if(e.target.closest('.remove-storage'))e.target.closest('tr').remove();});
        $('storageRows').addEventListener('change',(e)=>{const row=e.target.closest('tr');if(!row)return;const readOnly=row.querySelector('.sreadonly');const overwrite=row.querySelector('.soverwrite');if(e.target===readOnly){if(readOnly.checked)overwrite.checked=false;overwrite.disabled=readOnly.checked;}else if(e.target===overwrite&&overwrite.checked){readOnly.checked=false;readOnly.dispatchEvent(new Event('change',{bubbles:true}));}});
        $('storageRuleRows').addEventListener('click',(e)=>{if(e.target.closest('.remove-rule'))e.target.closest('tr').remove();});
        let draggedRule=null;
        $('storageRuleRows').addEventListener('dragstart',(e)=>{const handle=e.target.closest('.acl-drag-handle');if(!handle){e.preventDefault();return;}draggedRule=handle.closest('tr');draggedRule.classList.add('dragging');e.dataTransfer.effectAllowed='move';e.dataTransfer.setData('text/plain',draggedRule.querySelector('.rid').value);});
        $('storageRuleRows').addEventListener('dragover',(e)=>{if(!draggedRule)return;e.preventDefault();e.dataTransfer.dropEffect='move';const target=e.target.closest('tr');if(!target||target===draggedRule)return;const bounds=target.getBoundingClientRect();$('storageRuleRows').insertBefore(draggedRule,e.clientY<bounds.top+bounds.height/2?target:target.nextSibling);});
        $('storageRuleRows').addEventListener('drop',(e)=>{if(draggedRule)e.preventDefault();});
        $('storageRuleRows').addEventListener('dragend',()=>{if(draggedRule)draggedRule.classList.remove('dragging');draggedRule=null;});
        $('saveStorages').addEventListener('click',()=>saveRegistry().catch(e=>showError(`Speichern fehlgeschlagen: ${e.message}`)));
    }
    document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
    refresh();
    window.setInterval(refresh, 15000);
})();
