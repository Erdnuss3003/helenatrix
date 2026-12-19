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
