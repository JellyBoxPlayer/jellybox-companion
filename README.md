# JellyBox Companion

Runs next to your Jellyfin, Emby or Navidrome server. Its first feature is
**JellyBox Import**: drop in a folder, an archive or a disc image with its `.cue`
file. The companion splits the image into tracks, converts them if you asked for
it, finds the album on MusicBrainz, writes tags and cover art, and copies the
finished album into your music folder.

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
    user: "1000:1000"                  # the owner of your music files
```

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

## Settings

Every setting is a flag or the matching environment variable.

| Variable | Flag | Default | |
|---|---|---|---|
| `LIBRARY` | `--library` | `/music` in the image | Music folders to import into. Repeat the flag, or separate folders like `PATH`. |
| `PORT` | `--port` | `4550` | Page and API |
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
