# v0.9.0.5 — Public Beta

- English is now the default for browsers without a valid language preference. Existing German and English preferences are preserved.
- Expanded English translations for ACLs, storage, access tokens, OIDC, backups and transfer services.

**Linux amd64:** `docker pull erdnuss3003/helenatrix:latest` or pin `erdnuss3003/helenatrix:v0.9.0.5`.

For isolated evaluation, not production. [Installation guide](https://github.com/Erdnuss3003/helenatrix/blob/v0.9.0.5/README.md#quick-start) · [Wiki](https://github.com/Erdnuss3003/helenatrix/wiki)

# v0.9.0.4 — Public beta

- Moved the AGPLv3 source link to a separate section at the bottom of the sidebar for all signed-in users.
- Removed Diagnostics from the navigation. The administrator-only diagnostics page remains available directly.

**Linux amd64:** `docker pull erdnuss3003/helenatrix:latest` (newest public beta). Pin this release with `erdnuss3003/helenatrix:v0.9.0.4`.

For isolated evaluation, not production. [Installation guide](https://github.com/Erdnuss3003/helenatrix/blob/v0.9.0.4/README.md#quick-start)

# v0.9.0.3 — Public beta

- TFTP: Ignore duplicate write requests from the same client endpoint while the original upload is active. Refresh the final ACK deadline after disk sync and quota checks.
- SFTP: Allow brief connection bursts to wait for closing sessions without raising the configured connection limit.
- Added regression tests for duplicate uploads, delayed commits and bounded SFTP admission.

**Linux amd64:** `docker pull erdnuss3003/helenatrix:v0.9.0.3`

For isolated evaluation, not production. [Installation guide](https://github.com/Erdnuss3003/helenatrix/blob/v0.9.0.3/README.md#quick-start)

# v0.9.0.2 — Public beta

This release removes the built-in update service, its scheduler, web controls, API endpoints and token permissions. Helenatrix no longer contacts an update server or sends it an installation ID or version. No license activation is required. Optional integrations still contact the destinations you configure.

**Upgrade manually:** Back up the data volume and recovery key before replacing the container. Use the same volume with only one running instance. Remove obsolete update flags from custom service commands. Old update schedules are ignored. The local installation ID remains available for backup compatibility.

**Linux amd64:** `docker pull erdnuss3003/helenatrix:v0.9.0.2`

For isolated evaluation, not production. [Installation guide](https://github.com/Erdnuss3003/helenatrix/blob/v0.9.0.2/README.md#quick-start)

# v0.9.0.1 — Public beta

- New SFTP listeners default to TCP 2222 to avoid conflicts with host SSH. Existing explicit ports are preserved.
- Helenatrix prepares a self-signed FTPS certificate when no certificate or key is configured. TLS remains required by default. Both services stay disabled until enabled by an administrator.
- Docker smoke tests now start and stop both services before testing backup and recovery.

**Upgrading from v0.9.0.0:** Back up your data and recovery key first. Reuse your existing volume with only one running container. If SFTP was already configured for port 22, change it manually to 2222 when host SSH uses port 22. For a fresh install set `HELENATRIX_TLS_IP` before first startup to include your server IP. Verify the certificate or import a trusted one.

**Docker:** `docker pull erdnuss3003/helenatrix:v0.9.0.1` (Linux amd64). For isolated evaluation, not production.

# v0.9.0.0 — First public beta

Linux amd64 all-in-one container with a web console, MariaDB and persistent data under /data. Includes TFTP, FTP, FTPS, SFTP, storage ACLs, OIDC and backups. No activation is required.

Uploads over TFTP now acknowledge completion after committing the file. Empty downloads work with curl. FTP releases sessions earlier and rotates passive ports.

## Evaluation limits

Use a dedicated host on a trusted network. Restrict port access before starting the container and complete administrator setup privately. TFTP and plain FTP do not encrypt transfers. Prefer SFTP or FTPS with a trusted certificate.

Start with a fresh volume. Migration from earlier builds, long-duration testing and production readiness have not been certified. Keep independent backups. Do not mount existing production data for evaluation.
