# gsingh Umbrel App Store

Personal Community App Store for [umbrelOS](https://umbrel.com) (`id: gsingh`).

## Add to Umbrel

1. Open your Umbrel **App Store**.
2. Click **⋯** (top right) → **Community App Stores**.
3. Paste:

   ```text
   https://github.com/gsingh704/umbrel-app-store
   ```

4. Click **Add**, then open **gsingh App Store** and install the app you want.

## Apps

| App | ID | Port | Description |
| --- | --- | --- | --- |
| **agy CLI** | `gsingh-agy-cli` | `7681` | Launches Google Antigravity CLI (`agy`) directly with automatic Remote Control (`umbrel-agy`) and optional `AGY_YOLO_MODE` toggle (off by default). |
| **Android Tools** | `gsingh-android-tools` | `7682` | `adb`, `fastboot`, OpenJDK 21, and Android SDK `cmdline-tools` under `/home/coder/android`. |
| **DevDeck** | `gsingh-devdeck` | `7690` | Self-contained Arch Linux desktop launcher: pinned app grid with per-app `ttyd` terminals, live `pacman`/AUR App Store, and declarative Dockerfile editor. |
| **Rivulet Engine** | `gsingh-rivulet` | `11472` | Self-hosted Stremio Web (`v6.3.3`) pre-wired to Rivulet Engine (`11470`) on one origin — works in Chrome/Brave/Safari with zero mixed-content errors, plus VAAPI `/dev/dri`, BT `11471`, optional HTTPS `12470`, and `RIVULET_BT_PROXY`. |
| **Cloudflare WARP Proxy** | `gsingh-warp` | `7701` | Standalone SOCKS5 & HTTP proxy on port `1080` (`caomingjun/warp`) with a live `cdn-cgi/trace` status UI. |
| **AdGuard VPN** | `gsingh-adguard-vpn` | `7702` | Official AdGuard VPN CLI (`v1.9.4`) with browser device-code login, auto-connect on startup, zero-config LAN SOCKS5 (`1081`) / TUN mode, location picker, and exit IP check. |

## Shared Dev Home (`/Home/Dev`)

All devtools apps in this store mount `${UMBREL_ROOT}/home/Dev` to `/home/coder` (also exposed via `folderAccess` as **Shared Dev Home**), so dotfiles, `.local/bin`, `.config`, `.gemini`, `android/`, and `workspace/` are shared as one common home directory.

## Container Images

Images are built automatically by GitHub Actions for `linux/amd64` and pushed to GitHub Container Registry (`ghcr.io/gsingh704/*`).

- Make sure the GHCR package visibility is set to **Public** after the first push so Umbrel can pull it without authentication.
- After bumping `version` in `gsingh-agy-cli/umbrel-app.yml`, update the matching image tag in `gsingh-agy-cli/docker-compose.yml` and push to `main`.
