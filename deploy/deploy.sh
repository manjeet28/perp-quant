#!/bin/zsh
# Deploy perp-quant to the VPS: cross-compile, sync binaries/configs/data.
# Usage: deploy/deploy.sh <ssh-host>   (host from ~/.ssh/config, user perp)
# API keys are NEVER synced: paste them on the server once (see deploy/README.md).
set -e
HOST=${1:?usage: deploy.sh <ssh-host>}
cd "$(dirname "$0")/.."

echo "== cross-compiling linux/amd64"
mkdir -p build/linux
for c in forward capture shadow calendar evalsim account fills; do
  GOOS=linux GOARCH=amd64 go build -o build/linux/$c ./cmd/$c
done

echo "== syncing binaries, configs, calendar, shadow config"
ssh $HOST 'mkdir -p ~/perp-quant/bin ~/perp-quant/data'
rsync -avz build/linux/ $HOST:~/perp-quant/bin/
rsync -avz config.yaml shadow.json data/calendar.json data/universe.json data/hourprofile.json $HOST:~/perp-quant/ --relative 2>/dev/null || {
  rsync -avz config.yaml shadow.json $HOST:~/perp-quant/
  rsync -avz data/calendar.json data/universe.json data/hourprofile.json $HOST:~/perp-quant/data/
}

echo "== syncing journals (warmup history; first run is slow, later runs delta)"
rsync -avz --exclude '*.tmp' data/binance $HOST:~/perp-quant/data/

echo "== installing systemd units (needs sudo on server)"
rsync -avz deploy/*.service $HOST:~/
ssh -t $HOST 'sudo mv ~/*.service /etc/systemd/system/ && sudo systemctl daemon-reload'

echo "done. On the server: paste keys (README), then:"
echo "  sudo systemctl enable --now perp-capture perp-forward perp-shadow"
