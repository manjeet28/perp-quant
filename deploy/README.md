# VPS deployment

One small Linux VM keeps every daemon alive independent of any laptop:
systemd restarts on crash and on reboot; the loops' own reconnect logic
handles network blips.

## Provision (once)
1. Any provider, smallest tier is plenty (1 vCPU / 1-2 GB, e.g. Hetzner
   CX22, DigitalOcean basic, AWS Lightsail). Ubuntu 24.04 LTS.
2. Create user `perp`, SSH key auth only, disable password login.
3. `timedatectl set-timezone UTC && apt install -y rsync`
4. Add the host to ~/.ssh/config locally as e.g. `perpvps` (User perp).

## Keys (once, on the server — never synced, never in the repo)
    mkdir -p ~/.config/perpquant && chmod 700 ~/.config/perpquant
    read -s key && printf '%s' "$key" > ~/.config/perpquant/api-key && chmod 600 $_

## Deploy / update (from your machine)
    deploy/deploy.sh perpvps

## Start / status
    sudo systemctl enable --now perp-capture perp-forward perp-shadow
    systemctl status 'perp-*'
    tail -f ~/perp-quant/forward.log

## CUTOVER RULE (hard)
Never run the same account's -live loop in two places. Order is always:
stop the local loop, confirm it is dead (pgrep), then start the systemd
unit — or the reverse when pulling back to the laptop.

## Notes
- Calendar self-refreshes in-process; capture keeps journals growing on the
  VPS from cutover (deploy.sh syncs existing journals for warmup).
- `shadow -report` reads local files: run it wherever the journals live.
- `perp-forward.service` is a dry run. Add `-live` and your strategy flags to
  its ExecStart to place orders.
