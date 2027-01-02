# DevDeck

Lightweight, self-hosted **mini-Coder** for Umbrel — a single zero-dependency Go binary with an embedded web UI for:

- **Launcher**: start, stop, rebuild, and delete Dockerfile-based workspaces in one click.
- **Template Store** (*yay-style*): searchable catalog of recipes (`arch-dev` featured, plus `ubuntu-dev` and `android-tools`).
- **UI-First Dockerfile Editor**: visual base-image & package-chip builder synced directly to raw `Dockerfile`, `compose.yaml`, and `.env` tabs, plus live lint tips.
- **Live Build Logs**: streamed over Server-Sent Events (SSE).

## Quick local test (Mock Docker — zero Docker required)

```bash
cd /home/coder/workspace/devdeck
go run .
```

Open `http://localhost:7690`. Because no `/var/run/docker.sock` is present, DevDeck automatically runs in **Mock Docker** mode: it edits *real* files in `data/workspaces/` and simulates streaming build & lifecycle logs.

## Live testing on Umbrel (Dockge — zero GHCR push loop)

1. Point **Dockge** (or SSH `docker compose -f compose.dev.yml up -d --build`) at this folder inside `/Home/Dev/workspace/devdeck`.
2. `compose.dev.yml` mounts `/var/run/docker.sock` and `./data`, switching DevDeck to **Live Docker** mode (`MOCK_DOCKER=0`) so real `arch-dev` containers build and run.
3. Only push a release image to GHCR / your Umbrel App Store when a milestone is ready.

## Project layout

```text
devdeck/
├── main.go                    # HTTP + SSE API & embedded web UI
├── internal/
│   ├── store/store.go         # Filesystem store for templates & workspaces
│   └── runner/runner.go       # MockRunner + RealRunner (docker compose)
├── web/                       # Zero-CDN dark UI (Launcher, Store, Visual Editor)
├── data/templates/            # arch-dev (featured), ubuntu-dev, android-tools
├── Dockerfile                 # Multi-stage Go + docker-cli image
└── compose.dev.yml            # Drop-in Dockge stack for Umbrel
```
