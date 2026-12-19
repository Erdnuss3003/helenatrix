(() => {
    'use strict';

    const dot = document.getElementById('connectionDot');
    const text = document.getElementById('connectionText');
    if (!dot || !text) return;

    const apiBase = document.body.dataset.apiBase || 'api-proxy.php?resource=';

    function showStatus(online) {
        dot.className = `status-dot ${online ? 'online' : 'offline'}`;
        text.textContent = online ? 'API verbunden' : 'API nicht erreichbar';
    }

    async function checkConnection() {
        try {
            const response = await fetch(`${apiBase}/status`, {
                headers: { Accept: 'application/json' },
                cache: 'no-store'
            });
            showStatus(response.ok);
        } catch (_error) {
            showStatus(false);
        }
    }

    document.addEventListener('visibilitychange', () => {
        if (!document.hidden) checkConnection();
    });
    checkConnection();
    window.setInterval(checkConnection, 15000);
})();
