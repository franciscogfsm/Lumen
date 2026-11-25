<div align="center">
  <img src="docs/lumen-mark.svg" width="96" height="96" alt="Lumen crescent logo" />
  <h1>Lumen</h1>
  <p><strong>A self-hosted security assessment and remediation console.</strong></p>
  <p>
    <a href="https://github.com/BaaRai/ARTEX">Fork of ARTEX</a> ·
    <a href="LICENSE">GNU AGPL v3.0</a> ·
    <a href="#quick-start">Quick start</a> ·
    <a href="#documentation">Documentation</a>
  </p>
</div>

Lumen keeps findings, evidence, approvals, and remediation history in one workspace. Use it to review what was observed, see what changed, and hand off the work with the evidence attached.

> **Fork notice.** Lumen is an independent, modified fork of [BaaRai/ARTEX](https://github.com/BaaRai/ARTEX), the community continuation of ARTEX originally created by [Autumn-27](https://github.com/Autumn-27). Lumen-specific changes began on **25 November 2026**. This fork preserves the upstream Git history and is released under the [GNU Affero General Public License v3.0](LICENSE).

## What Lumen adds

| Area | What you can do |
| --- | --- |
| **Home** | See findings awaiting triage, pending approvals, recent activity, and token usage from the dashboard. |
| **Navigation** | Keep frequent pages one click away. Open the page search with **Ctrl/⌘ K**, or use the grouped sidebar for records, tools, approvals, and configuration. |
| **Remediation review** | Record an owner and decision at each checkpoint, compare evidence versions, and download a handoff. Closing a remediation review requires a checkpoint against the current evidence. |
| **Token use** | Review evidence, compare checkpoints, and export a remediation handoff without model calls. The dashboard makes metered token usage visible and refreshes background panels less frequently. |

Lumen inherits ARTEX's asset inventory, linked evidence, report exports, and operator approval controls. Go serves the API and the static Next.js console. PostgreSQL stores application records, and the data directory holds captured evidence and other runtime files.

## Quick start

The Compose stack builds from this checkout and publishes the console on loopback by default. It requires Docker with Compose and a PostgreSQL password in the local environment file.

```sh
git clone https://github.com/franciscogfsm/Lumen.git
cd Lumen
cp .env.example .env
```

On PowerShell, use `Copy-Item .env.example .env` for the last step. Set a strong, URL-safe `POSTGRES_PASSWORD` in `.env`, then start the stack.

```sh
docker compose up -d --build
docker compose logs artex
```

Open [http://localhost:8787](http://localhost:8787) and follow the first-run setup using the setup token shown in the service log. Treat that token as a credential. The Compose service and binary still use the name `artex` for compatibility.

## Configuration and operations

| Setting or location | Purpose |
| --- | --- |
| [`.env.example`](.env.example) | Compose settings, including the bind address, PostgreSQL credentials, and optional provider configuration. |
| [`config.example.json`](config.example.json) | Settings template for running the binary directly. |
| `data/` | Evidence, workspace files, and other local runtime data. |
| `keys/` | Signing and encryption keys. Back these up separately under the same access controls as the database backup. |

### Reverse proxy deployment

Keep the application bound to the internal interface and terminate HTTPS at your reverse proxy. The console, API, and server-sent events share port `8787`. Disable response buffering for event streams. Set `LUMEN_TRUSTED_PROXIES` only to the addresses of proxies you control. Deployment and service configuration are covered in the [operations guide](docs/OPS.md) and [systemd guide](docs/local-systemd-deployment.md).

### Backups and updates

Back up PostgreSQL, `data/`, and `keys/` before updating. A database backup alone cannot restore secrets encrypted with a missing key. For Compose deployments, rebuild from the desired Lumen revision with `docker compose up -d --build`. Keep the existing deployment directory and its volumes. See the [backup and restore instructions](docs/OPS.md#3-backup-and-restore).

## Documentation

| Guide | Covers |
| --- | --- |
| [Architecture](docs/ARCHITECTURE.md) | Data model, component boundaries, and the two linked graphs. |
| [Finding evidence](docs/vulnerability-traffic-evidence.md) | How stored evidence is linked to a finding and represented in exports. |
| [Task archives](docs/task-archive-storage.md) | Archive storage, restore behavior, and recovery. |
| [Operations](docs/OPS.md) | Startup, configuration precedence, backups, and diagnostics. |
| [Security policy](SECURITY.md) | Inherited security model and documented trust boundaries. |
| [Changelog](CHANGELOG.md) | Release history inherited from ARTEX. Lumen-specific changes are recorded in this fork's Git history. |

## Development

The versions used by the project are pinned in [`go.mod`](go.mod) and the [CI workflow](.github/workflows/ci.yml). The web workflow uses Node.js 22.

```sh
cd web
npm ci
npm run dev
```

The development frontend proxies `/api` to `localhost:8787` by default. See the [operations guide](docs/OPS.md) for backend setup and the [verification script](scripts/verify.sh) for repository checks.

Use Lumen only on systems you own or are explicitly authorized to assess. Keep production evidence, credentials, and unredacted logs out of public issues.

## Attribution and license

- **ARTEX** was originally created by [Autumn-27](https://github.com/Autumn-27). The original author's GitHub profile records their decision to discontinue public development of the original project.
- **BaaRai/ARTEX** continued the project in public. Lumen is based on [upstream commit `2411943`](https://github.com/BaaRai/ARTEX/commit/2411943de6fece8d606960c516906a428b0f1010). The existing [license file](LICENSE) originates from [Autumn-27's license commit](https://github.com/BaaRai/ARTEX/commit/e6864abe4adfe9f5fe14d20aa0b43d192c3bc95b).
- **Lumen** is the name of this fork. Its branding and interface work, navigation updates, and remediation review are recorded alongside upstream contributions in the Git history. Credit for inherited work belongs to its respective authors and contributors.
- ARTEX also credits [Cairn](https://github.com/oritera/Cairn) as prior art and [AegisHook](https://github.com/RuoJi6/AegisHook) as inspiration for the approval details interface.

The [GNU AGPL v3.0](LICENSE) governs Lumen and supplies the full terms, including warranty and liability provisions. Preserve applicable copyright and license notices and mark your modifications with a relevant date. Follow Sections 4–6 when sharing copies or distributing binaries or images, including the applicable Corresponding Source requirements.

**For hosted deployments:** Section 13 requires operators of a modified version to prominently offer all remote users access to the complete Corresponding Source for the version they are using, at no charge. Make the offer visible in the deployed service and point it to the exact deployed revision, including your changes and the scripts required by the license. For the license text and interpretation guidance, see the [GNU AGPL v3.0](https://www.gnu.org/licenses/agpl-3.0.html) and the [GNU license FAQ](https://www.gnu.org/licenses/gpl-faq.html#AGPLv3CorrespondingSource).
