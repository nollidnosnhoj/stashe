# Stashe

Stashe is a self-hosted library for code and text snippets on your homelab. Search by title or content, filter by tag or language, and favorite snippets you use often. The editor highlights code as you type.

**Disclaimer:** This application was vibe-coded. 

## Install from GitHub Container Registry

Use `:latest` for the most recently published image or pin a release such as `:v1.2.3`.

**Stashe has no login.** Anyone who can reach the app can read, edit, and delete snippets. Both Docker examples publish the port on all network interfaces. Restrict access to trusted devices.

### Docker Compose

Save this as `compose.yaml` in your deployment directory.

```yaml
services:
  stashe:
    image: ghcr.io/nollidnosnhoj/stashe:latest
    restart: unless-stopped
    user: "${PUID:-1000}:${PGID:-1000}"
    ports:
      - "${PORT:-8080}:8080"
    volumes:
      - ./data:/data
```

Run these commands in the same directory.

```sh
mkdir -p ./data
docker compose up -d
```

Open [Stashe](http://127.0.0.1:8080) on the host. To change the port, set `PORT` in `.env`. If the container can't write to `./data`, set `PUID` and `PGID` to match the directory owner's IDs.

### Docker CLI

```sh
mkdir -p ./data
docker run -d --name stashe --restart unless-stopped \
  --user "$(id -u):$(id -g)" \
  -p 8080:8080 \
  -v "$PWD/data:/data" \
  ghcr.io/nollidnosnhoj/stashe:latest
```

Open [Stashe](http://127.0.0.1:8080) on the host.

## Storage and updates

Stashe creates `./data/stashe.db` automatically and runs pending Goose migrations on startup. To update a Compose installation, pull the image and back up the database before restarting.

```sh
docker compose pull stashe
docker compose stop stashe
cp -a ./data "./stashe-backup-$(date +%Y%m%d-%H%M%S)"
docker compose up -d
```

For Docker CLI installations, pull the new image with `docker pull ghcr.io/nollidnosnhoj/stashe:latest`, stop the container, and back up `./data`. Remove the stopped container with `docker rm stashe`, then repeat the [Docker CLI](#docker-cli) commands from the same directory.

## Local development

```sh
mise trust
mise install
mise run dev
```

Air rebuilds the app and refreshes the browser on changes. Local development defaults to `127.0.0.1:8080` and `./stashe.db`. Override them with `ADDR` and `DB_PATH`.

Run `mise run test` to test or `mise run build` to build the executable. Both regenerate assets and sqlc queries as needed.

For schema changes, stop Air before creating a migration, e.g. `mise run goose create add_description sql`. Complete the new migration in `db/migrations`, update `db/queries.sql` as needed, and run the tests before restarting Air.

## Releases

From the tested commit you want to release, run `mise run tag` to create the next patch tag. Use `mise run tag minor` or `mise run tag major` for larger bumps. The task checks the version tags on `origin`, creates an annotated tag locally, and prints the push command.

Push the tag to GitHub to publish the release. For example:

```sh
git push origin v1.2.3
```

GitHub Actions runs the tests and publishes `ghcr.io/nollidnosnhoj/stashe:v1.2.3` for Linux AMD64 and ARM64. After the image is published, the workflow creates a GitHub release with both standalone Linux executables, the Docker pull command, and every commit since the previous published stable release. The workflow uses the built-in `GITHUB_TOKEN`. Each successful image push also updates `ghcr.io/nollidnosnhoj/stashe:latest` to the same build.
