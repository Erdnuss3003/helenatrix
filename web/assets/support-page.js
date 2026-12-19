'use strict';
const alertBox=document.getElementById('supportAlert');
async function loadPreview(){
  alertBox.classList.add('hidden');
  try{
    const response=await fetch('support-api.php?action=preview',{credentials:'same-origin',cache:'no-store'});
    const result=await response.json(); if(!response.ok)throw new Error(result.error||`API-Fehler ${response.status}`);
    document.getElementById('caseId').textContent=result.supportCaseId;
    document.getElementById('casePill').textContent='Bereit';
    document.getElementById('redaction').textContent=result.redaction;
    document.getElementById('supportFiles').innerHTML=result.files.map(name=>`<li>${name.replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}</li>`).join('');
    const link=document.getElementById('downloadBundle'); link.href=`support-api.php?action=download&case=${encodeURIComponent(result.supportCaseId)}`; link.classList.remove('hidden');
  }catch(error){alertBox.textContent=`Diagnosevorschau fehlgeschlagen: ${error.message}`;alertBox.classList.remove('hidden');document.getElementById('casePill').textContent='Fehler';}
}
document.getElementById('refreshPreview').addEventListener('click',loadPreview); loadPreview();
