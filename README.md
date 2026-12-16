# JellyBox Companion

![JellyBox Companion import page](docs/screenshot.png)

JellyBox Companion is a small app that runs next to your Navidrome, Jellyfin, Emby or any other server and do Cue splitting - splits your cue/flac files into separate tracks, enriches metadata(allows manual edit) using musibrainz and imports file for you to your music server avoiding a need to manually upload files via smb share or any other way and then forces server resync(if server connected).

## Cue splitting
Cue splitting import allows you to drag & drop cue/flac files, folder or zip archive. Companion app will unpack it, parse, split, enrich with meta data from musicbrainz and move them into your music folder. If you haven't wired your server to companion then server will auto scan and import new files on next scan schedule. if you wired - companion will force rescan.

## Importing & Enrichment

Drag & drop any folder, zip archive or just a file to companion. App will identify your files, enrich metadata and put them into your music folder for your server to pick it up


## JellyBox player integration

[JellyBox](https://jellybox.app) can import music straight from the player. Connect
the companion in **Settings → Integrations**, then drag and drop folders or files
onto JellyBox and it imports them.

![Importing an album by dragging it into JellyBox](docs/player-import.gif)

## Lidarr

Lidarr can't import single-file rips (one FLAC/APE/WV image plus a `.cue`): they stay
in Activity → Queue as "Downloaded – Unable to Import". The companion watches that
queue, splits those rips, and hands the tracks back to Lidarr, which imports them as
usual and tells your media server to scan.

- Only stuck downloads that Lidarr has matched to an album and that contain a cue
  sheet are touched. The torrent's files are copied, never changed, so seeding goes on.
- The album is tagged with the release Lidarr grabbed. If the rip has a different
  number of tracks, the job waits on the companion page for you to check it.
- Each download is picked up once. Lidarr is checked every 2 minutes.

To set it up, add your download folder to the companion (read-only is enough):

```yaml
    volumes:
      - /srv/music:/music
      - /srv/downloads:/downloads:ro   # the folder your torrent client downloads to
```

Then paste Lidarr's API key (Lidarr: Settings → General) under **Settings → Lidarr**
on the companion's page. Everything else is found on its own:

- **Lidarr's address**: the companion tries `lidarr:8686`, `localhost:8686` and the
  media server's host. Type the address only if it doesn't find it.
- **Where split albums go**: through a hidden folder in your music folder, which Lidarr
  already uses as its root folder. The companion checks that both see the same folder
  and works out Lidarr's path for it. Lidarr then moves the tracks into place.
- **Downloads**: Lidarr reports where each download is, for example
  `/data/torrents/[FLAC] Some Release (2004)`. The companion looks for a folder with
  that name inside its own mounts, so the path inside the container doesn't have to
  match and the download folder can be as messy as you like. Before using a folder it
  compares the files with what Lidarr sees there (names and sizes), so a different
  folder that happens to have the same name is never picked.

Each torrent needs its own folder, which Lidarr needs anyway: in qBittorrent keep
**Torrent content layout** on "Original" or "Create subfolder". Downloads that are a
single file (one `.zip`, `.rar` or audio file) are left alone.

If Lidarr uses a different music folder than the companion, or the automatic checks
fail, the page says what's wrong; **Advanced** has a hand-off folder and download path
mappings for those setups.

## Docker

```yaml
services:
  jellybox-companion:
    image: ghcr.io/jellyboxplayer/jellybox-companion
    volumes:
      - /srv/music:/music              # the same music folder your server reads
      - ./jellybox-companion:/data     # jobs, settings, work files
    ports:
      - "4550:4550"
      - "7361:7361/udp"                # lets JellyBox find the companion
    restart: unless-stopped
```

The companion adds albums as the user who owns your music folder, the same way your
media server's files end up there, so new albums get the same owner as the rest of
your music. To pick the user yourself, add `user: "1000:1000"`.

Open `http://<server>:4550` and create your account. The page checks the music
folder and tells you what to change if something is wrong. Connecting the media
server is optional.

## Without Docker

Install ffmpeg, then:

```
jellybox-companion --library /srv/music
```

`--library` is optional; without it the page asks for the music folder.

## Forgot the password

```
docker exec jellybox-companion jellybox-companion reset-password          # lists accounts
docker exec jellybox-companion jellybox-companion reset-password <name>   # prints a new password
```

Without Docker, run `jellybox-companion reset-password` the same way (add
`--data-dir` if you started the companion with one). Everyone signed in with that
account is signed out.

## JellyBox

JellyBox can send music to the companion: drop files on the JellyBox window, or
pick them on a phone. In JellyBox, open Settings > Companion. It finds the companion
on your network, or you enter its address, and shows a code. Enter that code on the
companion's page under Settings > Devices. Remove a device there to cut it off.

## Updates

The companion checks GitHub for a new release twice a day and shows a banner to
the owner when there is one. With Docker, update with
`docker compose pull && docker compose up -d`.

## Settings

Every setting is a flag or the matching environment variable.

| Variable | Flag | Default | |
|---|---|---|---|
| `LIBRARY` | `--library` | `/music` in the image | Music folders to import into. Repeat the flag, or separate folders like `PATH`. |
| `PORT` | `--port` | `4550` | Page and API |
| `DISCOVERY_PORT` | `--discovery-port` | `7361` | UDP port JellyBox finds the companion on; `0` turns it off |
| `DATA_DIR` | `--data-dir` | `/data` in the image; `~/.local/share/jellybox-companion`, `~/Library/Application Support/JellyBox Companion` or `%LOCALAPPDATA%\JellyBox Companion` | Database, settings, work files |
| `WORK_DIR` | `--work-dir` | `DATA_DIR/work` | Uploads and conversion. Needs about twice the size of the biggest upload. |
| `WORKERS` | `--workers` | `1` | Jobs processed at the same time |
| `FFMPEG` | `--ffmpeg` | from `PATH` | ffprobe is taken from the same folder |

## Development

```
make test                # Go tests (some use ffmpeg when it is installed)
make build               # web page + binary in bin/
cd web && npm run dev    # page with hot reload, talks to the companion on :4550
make dist VERSION=v0.1.0 # release archives for every platform in dist/
```

Pushing a `v*` tag builds the Docker image for amd64 and arm64, pushes it to
`ghcr.io/jellyboxplayer/jellybox-companion`, and attaches the archives to a GitHub
release. Tags with a dash (`v0.2.0-beta.1`) are marked as pre-releases and don't
move `latest`.

Licence: AGPL-3.0.
