<div align="center">

<img src="web/assets/favicon.svg" width="80" height="80" alt="Helenatrix logo">

# Helenatrix

**TFTP, FTP, FTPS and SFTP in one self-hosted Docker container.**

Serve firmware, collect device backups and watch transfers live from one web console.

[![Docker build and tests](https://github.com/Erdnuss3003/helenatrix/actions/workflows/docker.yml/badge.svg?branch=main)](https://github.com/Erdnuss3003/helenatrix/actions/workflows/docker.yml)
[![Public beta v0.9.0.5](https://img.shields.io/badge/public_beta-v0.9.0.5-7268E8)](https://github.com/Erdnuss3003/helenatrix/releases/tag/v0.9.0.5)
[![Docker Hub](https://img.shields.io/badge/Docker_Hub-linux%2Famd64-1675D1?logo=docker&logoColor=white)](https://hub.docker.com/r/erdnuss3003/helenatrix)
[![AGPL v3 only](https://img.shields.io/badge/license-AGPL--3.0--only-16826D)](LICENSE)

**[Documentation / Wiki](https://github.com/Erdnuss3003/helenatrix/wiki)** · [English guide](https://github.com/Erdnuss3003/helenatrix/wiki/EN-Install) · [Deutsche Anleitung](https://github.com/Erdnuss3003/helenatrix/wiki/DE-Install)

[Quick start](#quick-start) · [Screenshots](#screenshots) · [Features](#features) · [API](#api) · [Backups](#backups) · [Release notes](CHANGELOG.md)

</div>

## Screenshots

[Dashboard](#dashboard) · [Live transfers](#live-transfers) · [File manager](#file-manager) · [Access rules](#access-rules)

### Dashboard

[![Helenatrix dashboard showing service health, transfer counts, backup and restore checks, and resource usage](docs/screenshots/dashboard.png)](docs/screenshots/dashboard.png)

**Check the server at a glance.** See whether TFTP is online, how many transfers are active and when the last restore rehearsal succeeded. The charts show the last five minutes of CPU, memory and network activity.

### Live transfers

Track TFTP, FTP, FTPS and SFTP transfers in one view. Each row shows the client, direction, progress and speed. Completed and failed transfers appear separately below.

[![Live TFTP, FTP, FTPS and SFTP transfers with progress bars and a separate transfer history](docs/screenshots/transfers.png)](docs/screenshots/transfers.png)

### File manager

Select a storage location, drag files into the upload area, then download, rename or delete files from the grid.

[![File manager with the Firmware storage selected, a drag-and-drop upload area and six example files](docs/screenshots/files.png)](docs/screenshots/files.png)

### Access rules

Drag rules into priority order and choose permissions for each network, storage location and protocol. The first matching rule decides. Unmatched requests are blocked.

[![Access control list allowing TFTP firmware downloads, SFTP backup uploads and FTPS image downloads for separate networks](docs/screenshots/acl.png)](docs/screenshots/acl.png)

*Screenshots from the web console with simulated data. Click an image for full size.*

## What can you do with Helenatrix?

| Workflow | Example |
| :--- | :--- |
| **Provision network devices** | Serve firmware over TFTP to a dedicated subnet without granting upload access. |
| **Collect configuration backups** | Give devices an SFTP upload destination separate from your firmware files. |
| **Automate operations** | Read service status with a scoped API token and forward events to your syslog server. |

The transfer services, web console and MariaDB run together. No separate database installation, activation key or vendor account is required.

> [!IMPORTANT]
> **Public beta · v0.9.0.5** is for evaluation in an isolated network. Long-term operation and migration from earlier builds have not been validated. Start with a fresh volume and test data.

## Quick start

### 1. Prepare a Linux host

Use a dedicated **Linux x86-64** host with Docker Engine. The container uses host networking, so it binds ports directly on the host. **Restrict access before starting** so only you can reach the initial administrator setup.

| Service | Port | Access |
| --- | --- | --- |
| Web console | TCP 8080 / 8443 | HTTP / HTTPS, management network only |
| TFTP | UDP 69 | Trusted device networks only |
| Internal service API | TCP 8081 | Loopback only. Never publish or reverse-proxy this port. |
| FTP, FTPS and SFTP | Configurable | Choose free ports. Avoid conflicts with SSH and reserve a passive port range for FTP/FTPS. |

### 2. Start the container

For new installations use `erdnuss3003/helenatrix:latest`. This tag follows the newest public beta and does not update running containers automatically. To pin this release, replace `:latest` with `:v0.9.0.5` in both commands.

```bash
docker pull erdnuss3003/helenatrix:latest

docker run -d --name helenatrix \
  --restart unless-stopped --stop-timeout 60 \
  --network host \
  -e TZ=Europe/Berlin \
  -v helenatrix-data:/data \
  erdnuss3003/helenatrix:latest
```

Check startup with `docker ps --filter name=helenatrix`. Wait for **healthy**. If startup fails, inspect `docker logs --tail 50 helenatrix`.

### 3. Create your administrator

On the host, open [http://127.0.0.1:8080](http://127.0.0.1:8080). For a headless server, run this on your workstation, replacing `user@server` with your SSH destination:

```bash
ssh -N -L 127.0.0.1:18080:127.0.0.1:8080 user@server
```

Keep the tunnel open and visit [http://127.0.0.1:18080](http://127.0.0.1:18080). Create your administrator, then configure trusted HTTPS before accessing the console directly over the network.

### 4. Try your first transfer

For a simple firmware download test, upload a harmless file to a storage location in **Files**. Add an ACL rule allowing **TFTP download** from one test device's IP address to that storage. Save the rule and request the file from the device.

Watch the transfer in **Transfers**. If access is denied, check the client IP and rule order. **The first matching rule wins. Unmatched requests are blocked.**

## Features

> **Since v0.9.0.1:** Fresh installations use TCP 2222 for SFTP and prepare a self-signed FTPS certificate on first startup. Both services remain off until enabled. Set `HELENATRIX_TLS_IP` to the server IP before first startup to include it in the certificate. For a DNS name, import a matching trusted certificate. Existing listener ports and configured certificates are preserved.
>
> **Published v0.9.0.0 image:** If SSH already uses port 22, set the SFTP listener to 2222 before starting it. Generate or import an FTPS certificate in the web console before enabling FTP with TLS required.

| | What you can do |
| --- | --- |
| **File transfers** | Serve TFTP downloads, collect uploads and manage FTP, FTPS and SFTP accounts. |
| **Storage** | Organize files across storage locations, drag and drop uploads, set quotas and protect files from overwrites. |
| **Access rules** | Match a client IP or network, protocol, storage and operation. Drag rules into priority order. |
| **Identity** | Manage local accounts or connect an OpenID Connect provider for single sign-on. |
| **Monitoring** | Follow active transfers, review completed transfers, inspect CPU, memory and network usage, and forward logs to syslog. |
| **Recovery** | Schedule backups, configure retention and test restoration. |
| **Automation** | Integrate monitoring and backup workflows using scoped API tokens. |

> [!TIP]
> Use **SFTP** or **FTPS** with certificate verification for confidential files. TFTP and plain FTP do not encrypt transfers. Keep legacy devices on a restricted network.

## API

The customer API is available through the web console at `/api/v1`. To read system status, create a token with just the `system:read` permission. Supply it through the `HELENATRIX_TOKEN` environment variable and replace the example hostname with your trusted HTTPS endpoint.

```bash
curl --fail --silent --show-error \
  -H "Authorization: Bearer ${HELENATRIX_TOKEN}" \
  https://helenatrix.example.org:8443/api/v1/system/status
```

See the [API routes and required permissions](web/api/v1/index.php). Keep restore permissions separate from routine monitoring.

## Backups

- **Persist your data.** Reuse the same volume at `/data` when recreating the container. Never share it between running instances.
- **Protect the recovery key.** Store a secure copy of `/data/backup.key` separately from encrypted backups.
- **Plan for recovery.** Application backups cover MariaDB, service configuration, storage, uploads and FTP files. For full disaster recovery, also back up the entire volume with the container stopped, including TLS, web settings and credentials.
- **Test before relying on backups.** Protect external mounts separately. Restore only trusted archives. The legacy three-service development setup uses separate volumes and requires a planned migration.

## Privacy and updates

Helenatrix has no built-in updater, license activation or vendor telemetry. It does not send an installation ID to a release server. The local installation ID is retained for backup compatibility. Optional integrations such as OIDC, syslog, time checks and remote backups communicate with the destinations you configure.

Upgrades are manual: review the [release notes](CHANGELOG.md), back up your data and replace the image with a verified release. Pulling `latest` does not change a running container.

## Build from source

<details>
<summary><strong>Build and test the public beta locally</strong></summary>

Use Git, Docker Engine and the Go version specified in [go.mod](go.mod).

```bash
git clone --branch v0.9.0.5 --depth 1 https://github.com/Erdnuss3003/helenatrix.git
cd helenatrix
go test ./...
docker build -f Dockerfile.aio -t helenatrix:aio .
sh docker/aio/smoke.sh helenatrix:aio
```

The smoke test checks first-time setup, backup, restore and restart in a temporary container. For a normal Compose installation use `docker compose -f compose.aio.yaml up -d --pull always` to pull `erdnuss3003/helenatrix:latest`. To run the local build instead, use `HELENATRIX_IMAGE=helenatrix:aio docker compose -f compose.aio.yaml up -d --pull never`. Compose creates its own data volume.

</details>

## Feedback

[Report a bug](https://github.com/Erdnuss3003/helenatrix/issues/new) with your version, platform, protocol and steps to reproduce it. Remove passwords, tokens, private keys, internal addresses and personal data from logs and screenshots. Do not post sensitive security reports in public issues.

## License

Helenatrix is licensed under the [GNU Affero General Public License v3.0 only](LICENSE) (`AGPL-3.0-only`). Provided without warranty to the extent permitted by law. Third-party components retain their own licenses.

When running a modified version over a network, offer its users the corresponding source as required by section 13. Update the source links in the web interface to your exact version.

[Source for the v0.9.0.5 Docker image](https://github.com/Erdnuss3003/helenatrix/tree/v0.9.0.5) · [Docker Hub](https://hub.docker.com/r/erdnuss3003/helenatrix) · [Releases](https://github.com/Erdnuss3003/helenatrix/releases)
