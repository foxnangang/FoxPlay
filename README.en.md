<div align="center">

<img src="resources/icon.png" width="112" alt="FoxPlay icon">

# FoxPlay

**Open-source native multi-platform video, live-stream, short-drama and novel client (Windows / Linux / Docker; Android TV & iOS sources ready, releases pending)**

[![Release](https://img.shields.io/github/v/release/foxnangang/FoxPlay?style=flat-square)](https://github.com/foxnangang/FoxPlay/releases/latest)
[![License](https://img.shields.io/badge/License-Apache%202.0-2563eb?style=flat-square)](LICENSE)

[Website](https://foxplay.foxnan.com) · [Releases](https://github.com/foxnangang/FoxPlay/releases/latest) · [Changelog](CHANGELOG.md) · [Roadmap](ROADMAP.md) · [Contributing](CONTRIBUTING.md) · [License](LICENSE) · [Notices](NOTICE)

</div>

> [!IMPORTANT]
> FoxPlay is an independent personal open-source project, not affiliated with Douyin, Hongguo, Fanqie, TikTok, ByteDance, Bilibili, YouTube / Google, Renren, Huya, Douyu, Ximalaya or any other platform. Use personal accounts only and follow each platform's terms.

## Preview

<div align="center">
  <img src="docs/screenshots/hero.webp" alt="FoxPlay desktop app: Gravity feed (light theme)" width="100%">
</div>


## What is FoxPlay

A native desktop client built with Go and MyGo as a single executable — no Electron, Android emulator, Node or ffmpeg required.

- **Ten content modes**: Douyin, Hongguo short drama, TikTok, Bilibili, YouTube, Renren Video, FoxTV (TVBox VOD), Fanqie Novel, aggregated live streaming, Ximalaya — extensible via plugins.
- **Native performance**: system hardware decoding, danmaku, comments, subtitles, playback speed, mini player, split view, incognito, watch history, downloads and local favorites.
- **Multi-platform**: Windows / Linux desktop; Docker Companion (sync + TVBox T3 engine for Android TV) and Docker Web; Android TV/phone and iOS clients are migrated in this repo and will ship in later releases.
- **Anonymous usage statistics**: only a random install id, event names and non-identifying fields (version / platform / arch / locale, feature usage counts) are sent; no account, watch or search content, raw IP or device identifiers. Raw events are deleted after 180 days. History and sessions stay on your device (or your own WebDAV).

## Download & install

See [Releases](https://github.com/foxnangang/FoxPlay/releases/latest). Versioning is FoxPlay's own line (`vX.Y.Z`).

### Windows 10 / 11 (x64)
- `FoxPlay-<ver>-windows-amd64-portable.zip` — recommended portable package (extract and run `FoxPlay.exe`; all data stays in its `data\` folder)
- `FoxPlay-<ver>-windows-amd64.exe` — single file; create an empty `portable.flag` beside it for portable mode
- `foxplay-setup-<ver>-amd64.exe` — installer

### Linux (amd64 / arm64)
- `foxplay-<ver>-linux-<arch>.tar.gz` — portable tarball (run `./foxplay` or `install.sh`)
- `foxplay_<ver>_<arch>.deb`, `foxplay-<ver>-1.<arch>.rpm` — packages

### Docker (Companion + Web)
```bash
docker compose up -d                                                       # Companion (43219/43220/43221)
FOXPLAY_WEB_PASSWORD='a-strong-password' docker compose -f docker-compose.web.yml up -d   # Web (8080)
```
Images: `ghcr.io/foxnangang/foxplay-companion:<ver>`, `ghcr.io/foxnangang/foxplay-web:<ver>` (also `:latest`), multi-arch amd64/arm64. Environment variables use the `FOXPLAY_*` prefix.

## Build

Requires Go 1.27+.

```bash
go test -short ./...
go tool mygo build -platform windows/amd64 -skip-installer -o dist
go tool mygo build -platform linux/amd64 -o dist
```

`mygo.json` holds the app name, identifier (`com.foxnangang.foxplay`), version and update feed (placeholder). A `portable.flag` file beside the executable redirects all data into `data\` next to it.

## Plugins

Built-in plugins ship with the app (`internal/plugin/builtin/`). The remote plugin market points to `foxnangang/foxplay-plugins` (to be published); until then the market shows built-in plugins, and you can set your own subscription URL. Plugin API module: `foxplay:kit/*` (see `sdk/`).

## Privacy & network

Anonymous usage statistics are sent in batches to the self-hosted endpoint `https://stats.foxplay.foxnan.com/v1/events`: a random install id (resettable), a session id, app version / platform / arch / OS major / locale / channel, and event names with a small set of non-sensitive properties (mode name, plugin id, usage counts). It never collects accounts, cookies or login state, watched or searched content, raw IP addresses (no access logs on the collector or reverse proxy), MAC/IMEI/Android ID/IDFA, GPS, file paths or crash logs; no third-party analytics, ad or crash-reporting SDK is used. Raw events are kept for 180 days; aggregates are kept long-term. Logs and crash records stay in local `logs/`. Network access is otherwise limited to the content/login APIs of the platforms you use, user-configured WebDAV and AI services, system components (WebView2, HEVC extension), and update/remote-config endpoints (currently unsigned/placeholders you can self-host).

## License & attribution

Apache License 2.0. FoxPlay is an independent branded fork; upstream and third-party copyright notices are retained in [`NOTICE`](NOTICE), [`LICENSE`](LICENSE) and source headers.

> Trademark note: "Fox" is a trademark of third parties in some classes; do your own trademark search before commercial distribution or app-store listing.
