# v0.9.0.0 — First public beta

Linux amd64 all-in-one container with a web console, MariaDB and persistent data under /data. Includes TFTP, FTP, FTPS, SFTP, storage ACLs, OIDC and backups. No activation is required.

Uploads over TFTP now acknowledge completion after committing the file. Empty downloads work with curl. FTP releases sessions earlier and rotates passive ports.

## Evaluation limits

Use a dedicated host on a trusted network. Restrict port access before starting the container and complete administrator setup privately. TFTP and plain FTP do not encrypt transfers. Prefer SFTP or FTPS with a trusted certificate.

Start with a fresh volume. Migration from earlier builds, long-duration testing and production readiness have not been certified. Keep independent backups. Do not mount existing production data for evaluation.
