# Helenatrix

**v0.9.0.0 · Public beta** — for isolated evaluation, not production. See [release notes](CHANGELOG.md). No stable or latest image is implied.

Self-hosted TFTP, FTP, FTPS and SFTP management with a web interface, storage policies, access rules, OIDC and backups. All features are available without an activation key.

## All-in-one for Linux

Use Docker Engine on a dedicated Linux host. Restrict management access before setup. Host networking exposes the web ports 8080 and 8443 and TFTP on UDP 69. Choose unused ports for FTP and SFTP, especially if SSH already uses port 22. MariaDB and PHP-FPM use local sockets. Only trusted local processes should have access to the management API on loopback port 8081.

    docker build -f Dockerfile.aio -t helenatrix:aio .
    docker run -d --name helenatrix --restart unless-stopped --stop-timeout 60 \
      --network host -e TZ=Europe/Berlin -v helenatrix-data:/data helenatrix:aio

Alternatively run `docker compose -f compose.aio.yaml up -d --build`. Use the same volume for subsequent starts and never share it between running instances. Open http://127.0.0.1:8080 locally or via SSH tunnel to create your administrator. Configure HTTPS before remote use.

Keep /data/backup.key separately in a secure location. The application backup covers MariaDB, service configuration, storage, uploads and FTP files. For disaster recovery also back up the entire /data volume with the container stopped, including TLS, web settings and credentials. Protect external mounts separately. Only restore trusted archives. The legacy three-service development setup uses separate volumes and requires a planned migration.

## Development

Run `go test ./...` and `sh docker/aio/smoke.sh helenatrix:aio`. The Docker workflow publishes only on manual dispatch with publish selected on main and the DOCKERHUB_TOKEN repository secret configured. Replace the local image name with `erdnuss3003/helenatrix:COMMIT_SHA` once published.

## License

Helenatrix is licensed under the GNU Affero General Public License, version 3 only (SPDX: AGPL-3.0-only). See [LICENSE](LICENSE). Provided without warranty to the extent permitted by law. Third-party components retain their own licenses.

When running a modified version over a network, offer its users the corresponding source as required by section 13. Update the source links in the web interface to your exact version. For official images, use the commit identified by the image tag in [the source repository](https://github.com/erdnuss3003/helenatrix).
