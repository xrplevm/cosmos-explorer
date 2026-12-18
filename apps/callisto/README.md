# XRPL EVM Callisto - Blockchain Indexer

Callisto is a blockchain indexer (formerly BDJuno) built on the Juno framework designed to index and parse Cosmos blockchain data. It stores blockchain data in PostgreSQL and provides GraphQL APIs through Hasura.

## Requirements

- Go 1.21+ (the `go` command downloads the toolchain pinned in its `go.mod`)
- PostgreSQL 17 (provided by docker-compose)
- Docker & Docker Compose
- Hasura 2.6.1 (provided by docker-compose, auto-applies metadata via `cli-migrations-v3`)

## Quick Start

### 1. Install Go

Install any Go 1.21 or newer. The exact Go is pinned in `apps/callisto/go.mod`
(by its `go` line; a `toolchain` line would only repeat it, so `go mod tidy`
drops it) and kept equal in the `toolchain` line of `packages/juno/go.mod`, and
the `go` command downloads and uses it automatically (with the default
`GOTOOLCHAIN=auto`):

```bash
cd apps/callisto
go version   # reports the pinned toolchain
```

### 2. Build

```bash
make build
```

The binary will be created at `./build/callisto`. To install globally:

```bash
make install
```

### 3. Configuration

Running `callisto init` generates a default configuration file at `~/.callisto/config.yaml`:

```bash
./build/callisto init
```

Pre-configured network configs are provided in `configs/`:

- `configs/testnet-config.yaml` — XRPL EVM Sidechain testnet
- `configs/mainnet-config.yaml` — XRPL EVM Sidechain mainnet
- `configs/devnet-config.yaml` — XRPL EVM Sidechain devnet (runs the next node release first)

Copy the desired config before starting:

```bash
mkdir -p ~/.callisto
cp configs/testnet-config.yaml ~/.callisto/config.yaml
```

### 4. Start Indexing

```bash
# 1. Generate the ignored local environment file and Hasura admin secret
make setup-env

# 2. Start PostgreSQL and Hasura
docker compose up -d

# 3. Build and start the indexer
make build
./build/callisto start
```

Hasura requires `HASURA_GRAPHQL_ADMIN_SECRET`. The generated `.env` is ignored
by Git and is only for local development; never expose the secret to the
explorer or commit it.

### 5. Start with Make Targets

Alternatively, Make targets are available that automate the above steps (build, copy config, start services, and launch the indexer) in a single command:

```bash
# Testnet
make start-testnet

# Mainnet
make start-mainnet
```

For a clean start (drops and recreates the database schema):

```bash
make start-testnet-clean
make start-mainnet-clean
```

You can also pass a custom config:

```bash
make start CONFIG=path/to/config.yaml
```

### 6. Database Management

Commands to interact with the database without restarting Docker containers:

```bash
# Drop all tables and recreate empty schema
make db-schema-drop

# Apply all schema SQL files (database/schema/*.sql) in order
make db-schema-apply

# Full reset: drop + apply (wipes data, keeps containers running)
make db-schema-reset

# Open an interactive psql session
make db-shell

# List all tables
make db-tables

# Show size of each table
make db-size
```

Use `make db-schema-reset` when you need a fresh database without tearing down the Docker stack. The `start-*-clean` targets use this internally.

## Services

| Service | URL | Description |
|---------|-----|-------------|
| Hasura Console & GraphQL API | http://localhost:8080 | GraphQL management console and endpoint |
| Callisto Actions | http://localhost:3000 | HTTP server for Hasura actions |
| PostgreSQL | localhost:5432 | Database connection |

Both published service ports bind to `127.0.0.1`. The Hasura console and
development mode are disabled by default; `make setup-env` enables them in the
ignored local environment only.

Default database credentials (from docker-compose.yml):
- User: `user`
- Password: `password`
- Database: `database`

These must match `database.url` in `~/.callisto/config.yaml`. The repo configs (`configs/mainnet-config.yaml`, `configs/testnet-config.yaml`) are pre-aligned — install one with `make update-config CONFIG=configs/mainnet-config.yaml`.

Postgres uses an anonymous Docker volume; `docker compose down -v` wipes it. The image is `postgres:17` (required to restore the project's `callisto.backup`, which is format v1.16).

## Migrations

After restoring a backup or upgrading Callisto, run each missing migration in order before starting the indexer or applying Hasura metadata. Each command applies only the version you specify.

Run v7 again if you applied the earlier version on devnet. It sets `proposal.height` and the final tally to the block that closed voting. For open proposals, `height` is the latest status update. The migration reads governance data over gRPC and uses indexed block times. The node must serve any missing blocks. Callisto retries missing staking snapshots at the block before voting closed.

```bash
# from repo root
pnpm migrate:callisto            # list available versions
pnpm migrate:callisto v7         # apply migration v7

# or from this directory
make migrate VERSION=v7
# or use the binary directly
./build/callisto migrate v7
```

Each migration's DDL is idempotent (`IF NOT EXISTS` / `IF EXISTS`), so re-running is safe.

## CLI Commands

| Command | Description |
|---------|-------------|
| `callisto init` | Generate default config at `~/.callisto/config.yaml` |
| `callisto start` | Start continuous block indexing |
| `callisto version` | Display version information |
| `callisto migrate <version>` | Apply a schema migration (e.g. `v7`) |

## Database Schema

The database schema is located in `database/schema/` and consists of:

| File | Module | Purpose |
|------|--------|---------|
| 00-cosmos.sql | Core | Blocks, transactions, validators, messages |
| 01-auth.sql | x/auth | Vesting accounts and periods |
| 02-bank.sql | x/bank | Total supply tracking |
| 03-staking.sql | x/staking | Validators, delegations, staking pool |
| 04-consensus.sql | Consensus | Pre-commits and validator state |
| 05-mint.sql | x/mint | Inflation and minting parameters (excluded, not used in XRPL EVM Sidechain) |
| 06-distribution.sql | x/distribution | Community pool and distribution |
| 07-pricefeed.sql | x/pricefeed | Token prices and market data |
| 08-gov.sql | x/gov | Proposals, votes, deposits |
| 09-modules.sql | Modules | Module tracking |
| 10-slashing.sql | x/slashing | Slashing parameters and signing info |
| 11-feegrant.sql | x/feegrant | Fee grant allowances |
| 12-upgrade.sql | x/upgrade | Software upgrade plans |

## Development

### Run Tests

```bash
# Start test database
make start-docker-test

# Run unit tests
make test-unit

# Stop test database
make stop-docker-test
```

### Linting and Formatting

```bash
# Run linter
make lint

# Auto-fix lint issues
make lint-fix

# Format code
make format
```

### Clean Build

```bash
make clean
```

## Troubleshooting

### Block height not available

```
ERR re-enqueueing failed block err="failed to get block from node: error in json rpc client, with http response metadata: (Status: 200 OK, Protocol HTTP/1.1). RPC error -32603 - Internal error: height 4 is not available, lowest height is 4133001" height=5
```

This error means the node you are connected to has pruned blocks below its lowest available height. To fix it, either:

1. **Connect to an archive/full node** that has all block heights available by updating the RPC/gRPC endpoints in your config.
2. **Update `start_height`** in your config (`parsing.start_height`) to the lowest height available on the node (e.g. `4133001` in the example above).

### Hasura image platform mismatch

```
The requested image's platform (linux/arm64/v8) does not match the detected host platform (linux/amd64/v3) and no specific platform was requested
```

This happens when the Hasura image in `docker-compose.yml` is set to the ARM variant. Update the image from:

```yaml
image: hasura/graphql-engine:v2.6.1.cli-migrations-v3.ubuntu.arm64
```

to:

```yaml
image: hasura/graphql-engine:v2.6.1.cli-migrations-v3
```

## References

- [Official Documentation](https://docs.bigdipper.live/cosmos-based/parser/overview/)
- [GitHub Repository](https://github.com/xrplevm/cosmos-explorer) (`apps/callisto`)
- [Upstream Callisto](https://github.com/forbole/callisto) (original fork source)
