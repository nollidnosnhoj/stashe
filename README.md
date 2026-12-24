# Stashe

Stashe is a self-hosted library for code and text snippets on your homelab. Search by title or content, filter by tag or language, and favorite snippets you use often. The editor highlights code as you type.

## Docker Compose

**Stashe has no login.** Anyone who can reach the app can read, edit, and delete snippets. Both Docker examples publish the port on all network interfaces. Restrict access to trusted devices.

```yaml
services:
  stashe:
    build: .
    restart: unless-stopped
    user: "${PUID:-1000}:${PGID:-1000}"
    ports:
      - "${PORT:-8080}:8080"
    volumes:
      - ./data:/data
```

For a new installation, run these commands from the project directory.

```sh
mkdir -p ./data
docker compose up -d --build
```

Open [Stashe](http://127.0.0.1:8080) on the host. To change the port, set `PORT` in `.env`. If the container can't write to `./data`, set `PUID` and `PGID` to match the directory owner's IDs.

## Docker CLI

To run without Compose, build and start Stashe from the project directory.

```sh
mkdir -p ./data
docker build -t stashe .
docker run -d --name stashe --restart unless-stopped \
  --user "$(id -u):$(id -g)" \
  -p 8080:8080 \
  -v "$PWD/data:/data" \
  stashe
```

Open [Stashe](http://127.0.0.1:8080) on the host.

## Storage and updates

Stashe creates `./data/stashe.db` automatically and runs pending Goose migrations on startup. Back up the data directory before upgrading.

```sh
docker compose stop stashe
cp -a ./data "./stashe-backup-$(date +%Y%m%d-%H%M%S)"
docker compose up -d --build
```

## Local development

```sh
mise trust
mise install
mise run dev
```

Air rebuilds the app and refreshes the browser on changes. Local development defaults to `127.0.0.1:8080` and `./stashe.db`. Override them with `ADDR` and `DB_PATH`.

Run `mise run test` to test or `mise run build` to build the executable. Both regenerate assets and sqlc queries as needed.

For schema changes, stop Air before creating a migration, e.g. `mise run goose create add_description sql`. Complete the new migration in `db/migrations`, update `db/queries.sql` as needed, and run the tests before restarting Air.
