(() => {
    'use strict';
    const byId = (id) => document.getElementById(id);
    const fields = {enabled:byId('ssoEnabled'),issuer:byId('ssoIssuer'),clientId:byId('ssoClientId'),clientSecret:byId('ssoClientSecret'),clearClientSecret:byId('ssoClearSecret'),label:byId('ssoLabel'),adminGroup:byId('ssoAdminGroup'),usernameClaim:byId('ssoUsernameClaim'),displayNameClaim:byId('ssoDisplayNameClaim'),emailClaim:byId('ssoEmailClaim'),groupsClaim:byId('ssoGroupsClaim'),scopes:byId('ssoScopes'),allowHttp:byId('ssoAllowHttp')};
    const alert = byId('ssoAlert'); const status = byId('ssoStatus'); const save = byId('saveSso'); const test = byId('testSso');
    if (!fields.enabled || !save || !test) return;
    const show = (message, success=false) => { alert.textContent=message; alert.classList.remove('hidden','success'); if(success) alert.classList.add('success'); };
    const payload = () => ({enabled:fields.enabled.value==='true',issuer:fields.issuer.value.trim(),clientId:fields.clientId.value.trim(),clientSecret:fields.clientSecret.value,clearClientSecret:fields.clearClientSecret.checked,label:fields.label.value.trim(),adminGroup:fields.adminGroup.value.trim(),usernameClaim:fields.usernameClaim.value.trim(),displayNameClaim:fields.displayNameClaim.value.trim(),emailClaim:fields.emailClaim.value.trim(),groupsClaim:fields.groupsClaim.value.trim(),scopes:fields.scopes.value.trim(),allowHttp:fields.allowHttp.value==='true'});
    async function request(method, body=null) {
        const options={method,headers:{Accept:'application/json'},cache:'no-store'};
        if(method!=='GET') options.headers['X-CSRF-Token']=window.HELENATRIX_CONFIG?.csrfToken||'';
        if(body){options.headers['Content-Type']='application/json';options.body=JSON.stringify(body);}
        const response=await fetch('sso-config-api.php',options); const result=await response.json().catch(()=>({}));
        if(!response.ok) throw new Error(result.error||`Fehler ${response.status}`); return result;
    }
    function populate(config) {
        fields.enabled.value=String(Boolean(config.enabled)); fields.issuer.value=config.issuer||''; fields.clientId.value=config.clientId||''; fields.clientSecret.value=''; fields.clearClientSecret.checked=false; fields.label.value=config.label||'Mit SSO anmelden'; fields.adminGroup.value=config.adminGroup||''; fields.usernameClaim.value=config.usernameClaim||'preferred_username'; fields.displayNameClaim.value=config.displayNameClaim||'name'; fields.emailClaim.value=config.emailClaim||'email'; fields.groupsClaim.value=config.groupsClaim||'groups'; fields.scopes.value=config.scopes||'openid profile email'; fields.allowHttp.value=String(Boolean(config.allowHttp));
        byId('ssoSecretHint').textContent=config.clientSecretConfigured?'Secret ist gespeichert; leer lassen, um es beizubehalten':'Noch kein Client-Secret gespeichert';
        status.textContent=config.enabled?'Aktiviert':'Deaktiviert'; status.className=`pill ${config.enabled?'online':''}`;
    }
    async function load(){try{populate(await request('GET'));alert.classList.add('hidden');}catch(error){show(`SSO konnte nicht geladen werden: ${error.message}`);}}
    test.addEventListener('click',async()=>{test.disabled=true;try{const result=await request('POST',payload());show(`Verbindung erfolgreich. Issuer: ${result.issuer}`,true);}catch(error){show(`Verbindungstest fehlgeschlagen: ${error.message}`);}finally{test.disabled=false;}});
    save.addEventListener('click',async()=>{save.disabled=true;try{populate(await request('PUT',payload()));show('SSO-Konfiguration wurde gespeichert und geprüft.',true);}catch(error){show(`Speichern fehlgeschlagen: ${error.message}`);}finally{save.disabled=false;}});
    byId('ssoCallbackUrl').textContent=`${window.location.origin}${window.location.pathname.replace(/config\.php$/, '')}oidc-callback.php`;
    load();
})();
