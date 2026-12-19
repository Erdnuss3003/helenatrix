(() => {
    'use strict';
    const tr = window.tftpTranslate || ((value) => value);
    document.querySelectorAll('.delete-user-form').forEach((form) => {
        form.addEventListener('submit', (event) => {
            const username = form.dataset.username || '';
            const message = tr('Benutzer „{username}“ dauerhaft löschen? Diese Aktion kann nicht rückgängig gemacht werden.').replace('{username}', username);
            if (!window.confirm(message)) event.preventDefault();
        });
    });
    document.querySelectorAll('.delete-api-token-form').forEach((form) => {
        form.addEventListener('submit', (event) => {
            const name = form.dataset.tokenName || '';
            const message = `API-Token „${name}“ dauerhaft löschen? Der Token kann danach nicht wiederhergestellt werden.`;
            if (!window.confirm(message)) event.preventDefault();
        });
    });
    document.querySelectorAll('.copy-api-token').forEach((button) => {
        button.addEventListener('click', async () => {
            const source = document.getElementById(button.dataset.copyTarget || '');
            const value = source?.textContent?.trim() || '';
            const result = button.closest('.api-token-secret')?.querySelector('.copy-api-token-result');
            if (!value) return;
            try {
                if (navigator.clipboard && window.isSecureContext) {
                    await navigator.clipboard.writeText(value);
                } else {
                    const temporary = document.createElement('textarea');
                    temporary.value = value;
                    temporary.setAttribute('readonly', '');
                    temporary.style.position = 'fixed';
                    temporary.style.opacity = '0';
                    document.body.appendChild(temporary);
                    temporary.select();
                    if (!document.execCommand('copy')) throw new Error('copy failed');
                    temporary.remove();
                }
                if (result) result.textContent = 'Token wurde in die Zwischenablage kopiert.';
            } catch (_error) {
                if (result) result.textContent = 'Kopieren war nicht möglich. Bitte den Token markieren und manuell kopieren.';
            }
        });
    });
})();
