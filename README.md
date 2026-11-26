<div align="center">
  <img src="docs/lumen-icon.svg" width="112" height="112" alt="Lumen icon" />

  <h1>Lumen</h1>

  <p><strong>The AI pentest console that finally looks as good as it works.</strong></p>

  <p>Point it at a target you're authorized to test. AI agents map it, find what's broken and prove it.<br/>
  You approve the risky steps, read the report, and hand off the fix. All on your own machine.</p>

  <p>
    <a href="https://github.com/franciscogfsm/Lumen/stargazers"><img alt="stars" src="https://img.shields.io/github/stars/franciscogfsm/Lumen?label=stars&color=e3b341" /></a>
    <a href="https://github.com/franciscogfsm/Lumen/commits/main"><img alt="last commit" src="https://img.shields.io/github/last-commit/franciscogfsm/Lumen?label=updated&color=0a84ff" /></a>
    <a href="LICENSE"><img alt="licence AGPL-3.0" src="https://img.shields.io/badge/licence-AGPL--3.0-b62324" /></a>
    <img alt="Docker ready" src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white" />
    <img alt="self-hosted" src="https://img.shields.io/badge/self--hosted-100%25-34c759" />
  </p>

  <h3><a href="#-quick-start">Get started in 2 minutes →</a></h3>

  <sub>Docker · Windows, macOS, Linux · No account · No telemetry from us</sub>

  <br/><br/>

  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/dashboard.png" />
    <img src="docs/screenshots/dashboard.png" width="900" alt="Lumen dashboard with the Liquid Glass theme" />
  </picture>

  <p>
    <a href="#-whats-new-in-lumen">What's new</a> ·
    <a href="#-screenshots">Screenshots</a> ·
    <a href="#-quick-start">Quick start</a> ·
    <a href="#-transparency--security">Transparency &amp; Security</a> ·
    <a href="#-documentation">Docs</a>
  </p>
</div>

<br/>

Security tooling is usually powerful and painful to look at. Lumen takes the agentic pentest engine from [ARTEX](https://github.com/BaaRai/ARTEX) and rebuilds the console around it: translucent glass surfaces, calm motion, readable reports and a remediation workflow that ends with a handoff you can actually send to someone.

Run it on your own machine. Your targets, evidence and keys never leave it unless you send them somewhere.

## ✨ What's new in Lumen

Everything below was built on top of ARTEX [`2411943`](https://github.com/BaaRai/ARTEX/commit/2411943de6fece8d606960c516906a428b0f1010). About 250 files changed.

### 🫧 Liquid Glass redesign
- A full **glass theme**: translucent cards, soft depth and a custom glyph set, in light and dark.
- **Floating glass side panels** (all 19 of them), inset from the screen edge with rounded corners and a smooth glide in and out.
- A **pinned top bar** that lifts as you scroll, with content fading out underneath instead of being cut off.
- A **floating glass header** inside each task: name, ID, goal, model, status and controls in one card.
- A **motion system** for page transitions, tool calls and thinking states, with an instant page skeleton so navigation never feels blank.

### 💬 Chat that feels like a product
- A **one-box composer** with round buttons, centered at reading width.
- **Chat bubbles** with aligned agent tags and an "AI writing" reveal.
- **Collapsible tool calls**: you see what ran without wading through raw output.
- Task sessions use the same chat, so the main agent and workers look and behave the same way.
- **Side questions** you can ask without derailing the running agent.
- Untrusted tool output is shown as untrusted, and a stop you trigger is recorded as yours, not as a failure.

### 🎯 Findings and remediation
- A **findings detail page** with a severity tile, a cleaner header and a responsive card layout.
- **Remediation review**: record an owner and a decision at each checkpoint, compare evidence versions, and export a handoff. A review can only be closed against a checkpoint on the current evidence.
- **Reports that read like documents**: centered at reading width, with section labels, callouts and `[High]` tags rendered as colored severity pills.
- **Calm status pills** across the app: a neutral pill where only the dot carries color, and the dot pulses while a state is live.

### 🧭 Navigation and tables
- **Ctrl/⌘ K** page search, plus a grouped sidebar whose subgroups unfold in place.
- The **tasks table fits at 1440px without side-scrolling**: 13 columns down to 10, with token totals and goals moved into tooltips.
- Long approval text truncates cleanly instead of overlapping the next column.
- Quiet, thin scrollbars, and none on the page itself.

### 📊 Cost you can see
- The dashboard shows **metered token usage and real billed spend**.
- Reviewing evidence, comparing checkpoints and exporting a handoff use **no model calls**.
- Background panels refresh less often.

### 🌍 Also
- Rebranded throughout, with new Turkish and Chinese strings.
- Light mode by default for readability.

Lumen keeps everything ARTEX already does: autonomous agents, asset inventory, traffic capture and interception, linked evidence, report exports, MCP and skills, and operator approvals for risky actions.

## 📸 Screenshots

Screenshots follow your GitHub theme. The data shown is the built-in demo (`NEXT_PUBLIC_MOCK=1`), aimed at a fictional company.

<table>
  <tr>
    <td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/chat.png" /><img src="docs/screenshots/chat.png" alt="Chat with the main agent" /></picture><br/><sub><b>Chat</b>: one-box composer, collapsible tool calls</sub></td>
    <td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/task.png" /><img src="docs/screenshots/task.png" alt="Task view with floating glass header" /></picture><br/><sub><b>Task</b>: floating glass header, live workers</sub></td>
  </tr>
  <tr>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/finding-detail.png" /><img src="docs/screenshots/finding-detail.png" alt="Finding detail with remediation review" /></picture><br/><sub><b>Remediation review</b>: checkpoints, retests, handoff</sub></td>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/report.png" /><img src="docs/screenshots/report.png" alt="Pentest report rendered as a document" /></picture><br/><sub><b>Report</b>: reads like a document</sub></td>
  </tr>
  <tr>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/findings.png" /><img src="docs/screenshots/findings.png" alt="Findings list" /></picture><br/><sub><b>Findings</b>: severity at a glance</sub></td>
    <td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dark/traffic.png" /><img src="docs/screenshots/traffic.png" alt="Captured HTTP traffic" /></picture><br/><sub><b>Traffic</b>: every request, linkable to a finding</sub></td>
  </tr>
</table>

**Try the UI with no backend:** `cd web && npm ci && NEXT_PUBLIC_MOCK=1 npm run dev`, then open the URL it prints.

## 🚀 Quick start

You need Docker with Compose. The console listens on loopback only by default.

```sh
git clone https://github.com/franciscogfsm/Lumen.git
cd Lumen
cp .env.example .env          # PowerShell: Copy-Item .env.example .env
```

Set a strong, URL-safe `POSTGRES_PASSWORD` in `.env`, then:

```sh
docker compose up -d --build
docker compose logs artex     # copy the setup token from here
```

Open **[http://localhost:8787](http://localhost:8787)** and finish setup with the token. Treat the token as a password. The Compose service and binary are still called `artex` for compatibility.

## 🔐 Transparency & Security

This project is an independent Liquid Glass UI redesign.

All source code and changes are publicly available for inspection. Users are encouraged to review the source and build the project locally rather than trust precompiled binaries.

No claims of security are made without independent verification.

What that means in practice:

- **Build it yourself.** The Quick start above builds from this checkout. You do not need any binary from us.
- **Every change is in the Git history.** Lumen's work starts after upstream commit [`2411943`](https://github.com/BaaRai/ARTEX/commit/2411943de6fece8d606960c516906a428b0f1010). To see exactly what this fork changed, run `git diff 2411943 HEAD`.
- **The security model is inherited.** Scope enforcement, approvals, egress checks and other hardening come from ARTEX and are documented in [SECURITY.md](SECURITY.md). Lumen's changes are mostly in the web console, and they have not been independently audited.
- **Your data goes where you point it.** Lumen sends nothing to us. Agent prompts and tool output do go to the LLM provider you configure, so pick one you trust with your targets.
- **Only test what you own or are authorized to test.** Lumen is an offensive-security tool. Keep real evidence, credentials and unredacted logs out of public issues.

## ⚙️ Configuration and operations

| Setting or location | Purpose |
| --- | --- |
| [`.env.example`](.env.example) | Compose settings: bind address, PostgreSQL credentials, optional provider configuration. |
| [`config.example.json`](config.example.json) | Settings template for running the binary directly. |
| `data/` | Evidence, workspace files and other runtime data. |
| `keys/` | Signing and encryption keys. Back these up separately, with the same access controls as the database backup. |

**Reverse proxy.** Keep the app on the internal interface and terminate HTTPS at your proxy. The console, API and server-sent events share port `8787`, so turn off response buffering for event streams. Set `LUMEN_TRUSTED_PROXIES` only to proxies you control. See the [operations guide](docs/OPS.md) and the [systemd guide](docs/local-systemd-deployment.md).

**Backups and updates.** Back up PostgreSQL, `data/` and `keys/` before updating. A database backup can't restore secrets encrypted with a key you've lost. To update with Compose, pull the revision you want and run `docker compose up -d --build`, keeping the same directory and volumes. See [backup and restore](docs/OPS.md#3-backup-and-restore).

## 📚 Documentation

| Guide | Covers |
| --- | --- |
| [Architecture](docs/ARCHITECTURE.md) | Data model, component boundaries and the two linked graphs. |
| [Finding evidence](docs/vulnerability-traffic-evidence.md) | How stored evidence links to a finding and appears in exports. |
| [Task archives](docs/task-archive-storage.md) | Archive storage, restore and recovery. |
| [Operations](docs/OPS.md) | Startup, configuration precedence, backups and diagnostics. |
| [Security policy](SECURITY.md) | Inherited security model and trust boundaries. |
| [Changelog](CHANGELOG.md) | Release history inherited from ARTEX. Lumen's changes are in this fork's Git history. |

## 🛠️ Development

Versions are pinned in [`go.mod`](go.mod) and the [CI workflow](.github/workflows/ci.yml). The web app uses Node.js 22.

```sh
cd web
npm ci
npm run dev
```

The dev frontend proxies `/api` to `localhost:8787`. See the [operations guide](docs/OPS.md) for the backend and [`scripts/verify.sh`](scripts/verify.sh) for repository checks.

## ⭐ Like it?

Star the repo, open an issue with what you'd want next, or send a PR. Screenshots of Lumen running on your own lab are very welcome.

## 📜 Attribution and license

> **Fork notice.** Lumen is an independent, modified fork of [BaaRai/ARTEX](https://github.com/BaaRai/ARTEX), the community continuation of ARTEX originally created by [Autumn-27](https://github.com/Autumn-27). Lumen-specific changes began on **25 November 2026**. This fork preserves the upstream Git history and is released under the [GNU Affero General Public License v3.0](LICENSE).

- **ARTEX** was originally created by [Autumn-27](https://github.com/Autumn-27). The original author's GitHub profile records their decision to discontinue public development of the original project.
- **BaaRai/ARTEX** continued the project in public. Lumen is based on [upstream commit `2411943`](https://github.com/BaaRai/ARTEX/commit/2411943de6fece8d606960c516906a428b0f1010). The existing [license file](LICENSE) comes from [Autumn-27's license commit](https://github.com/BaaRai/ARTEX/commit/e6864abe4adfe9f5fe14d20aa0b43d192c3bc95b).
- **Lumen** is the name of this fork. Its branding, interface work, navigation updates and remediation review are recorded alongside upstream contributions in the Git history. Credit for inherited work belongs to its authors and contributors.
- ARTEX also credits [Cairn](https://github.com/oritera/Cairn) as prior art and [AegisHook](https://github.com/RuoJi6/AegisHook) as inspiration for the approval details interface.

The [GNU AGPL v3.0](LICENSE) governs Lumen and supplies the full terms, including warranty and liability provisions. Preserve applicable copyright and license notices and mark your modifications with a relevant date. Follow Sections 4–6 when sharing copies or distributing binaries or images, including the applicable Corresponding Source requirements.

**For hosted deployments:** Section 13 requires operators of a modified version to prominently offer all remote users access to the complete Corresponding Source for the version they are using, at no charge. Make the offer visible in the deployed service and point it to the exact deployed revision, including your changes and the scripts required by the license. For the license text and interpretation guidance, see the [GNU AGPL v3.0](https://www.gnu.org/licenses/agpl-3.0.html) and the [GNU license FAQ](https://www.gnu.org/licenses/gpl-faq.html#AGPLv3CorrespondingSource).
