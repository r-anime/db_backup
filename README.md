# db_backup
A Go script to backup the DB

## Installation

[Install Go](https://go.dev/doc/install)

```bash
# Clone the repository
git clone https://github.com/r-anime/db_backup.git
cd db_backup

# Fetch dependencies
go mod tidy

# Build the CLI
go build -o ./bin/db_backup
```

Install the linter by following the instructions
https://golangci-lint.run/docs/welcome/install/local/

which should suggest something like
```bash
curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b $(go env GOBIN) v2.15.0
```

Run the linter by running

```BASH
golangci-lint run
```

Cry if these instructions don't work, cause you're on your own.

## Usage

Configurations are stored as JSON files in `/etc/db_backup`, one file per name. Creating a configuration requires all five defaults:

```bash
sudo db_backup config create modbot \
  --docker-container modbot-db \
  --db-name r_anime \
  --backup-dir /srv/prod/backup/ \
  --min-save-size 2048 \
  --compression-level 3
```

List saved configurations and their values with:

```bash
db_backup config list
```

Run a backup by naming its configuration. Backup type remains a per-run option; explicit configuration flags override that run's saved defaults.

```bash
sudo db_backup modbot
sudo db_backup modbot --backup-type daily --compression-level 5
```

Available per-run flags:

- `-d, --docker-container`: override the configured Docker container
- `-n, --db-name`: override the configured database name
- `-t, --backup-type`: backup series label (yearly, monthly, weekly, daily, manual; default `manual`)
- `-c, --compression-level`: override compression level (1-19)
- `-b, --backup-dir`: override the configured backup directory
- `-m, --min-save-size`: override minimum file size in MiB

For local development, set `DB_BACKUP_CONFIG_DIR` to use a writable directory instead of `/etc/db_backup`:

```bash
export DB_BACKUP_CONFIG_DIR=./configs
go run . config create stage \
  --docker-container stage-modbot-db \
  --db-name r_anime_staging \
  --backup-dir ./backups \
  --min-save-size 2048 \
  --compression-level 5
go run . config list
go run . stage --backup-type daily
```

```bash
# Build and run a named configuration
go build -o ./bin/db_backup
./bin/db_backup modbot

# Help
db_backup --help
```

## Releasing

~~Install GoReleaser (This installs a metric fuckton of shit it seems)
`go install github.com/goreleaser/goreleaser/v2@latest`~~

Just push a git tag and it'll automatically make a release.

```bash
git tag -a 1.2.1 -m "1.2.1"
git push --tags
```

Then you can just download it to the server and unpack it and put it in a bin and use it.

```bash
VERSION=1.2.1 &&
wget -O db_backup.tar.gz "https://github.com/r-anime/db_backup/releases/download/${VERSION}/db_backup_${VERSION}_linux_amd64.tar.gz" &&
tar -xzf db_backup.tar.gz &&
sudo mv db_backup /usr/local/bin/ &&
sudo chmod +x /usr/local/bin/db_backup &&
rm db_backup.tar.gz
```

## Contributing

Contributions are welcome! Please open an issue or submit a pull request.

## License

This project is licensed under the MIT License.
