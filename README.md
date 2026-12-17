# subnet-doctor

Single-binary, read-only diagnostic CLI for Bittensor subnet owners, validators, and miners.
Checks endpoint health, JSON-RPC responsiveness, subnet epoch/finality safety (including the 8-block MEV mortal-era window), multi-node runtime/sync drift, and exports redacted support bundles.

## Install / Build

```bash
go build -o subnet-doctor ./cmd/subnet-doctor
```

## Quick Start

```bash
# Check a Finney RPC endpoint and print a summary table
subnet-doctor --endpoint https://entrypoint-finney.opentensor.ai:443

# Compute subnet epoch window + finality lag safety offline
subnet-doctor --no-rpc --netuid 76 --tempo 360 --block 5000000 \
  --best-block 5000000 --finalized-block 4999996 --max-safe-lag 12

# Compare two node snapshots for runtime or sync drift
subnet-doctor --no-rpc --compare-a node-a.json --compare-b node-b.json --json

# Export a redacted support bundle (strips keys, tokens, URL credentials, seed phrases)
subnet-doctor --endpoint https://entrypoint-finney.opentensor.ai:443 --bundle
```

Maintained by The Ormas team (MIT license). Public-repo development is driven through Ormas Graded outcomes.
