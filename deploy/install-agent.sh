#!/usr/bin/env bash
set -euo pipefail
umask 077

die() { echo "$*" >&2; exit 1; }
usage() { echo 'install-agent.sh [--bin FILE] [--hub-url URL --node-token TOKEN [--data-dir DIR]] | --uninstall'; }
unit=/etc/systemd/system/nodahub-agent.service
conf=/etc/nodahub-agent.env
target=/usr/local/bin/nodahub-agent
bin= url= token= data= uninstall=false
while (($#)); do
  case "$1" in
    --help|-h) usage; exit 0 ;;
    --uninstall) uninstall=true; shift ;;
    --bin|--hub-url|--node-token|--data-dir)
      [[ $# -ge 2 && -n $2 && $2 != --* ]] || die "Missing value for $1"
      case "$1" in
        --bin) bin=$2 ;; --hub-url) url=$2 ;; --node-token) token=$2 ;; --data-dir) data=$2 ;;
      esac
      shift 2 ;;
    *) usage >&2; exit 2 ;;
  esac
done
[[ $(uname -s) == Linux && $EUID == 0 ]] || die 'Run as root on Linux with systemd'
if $uninstall; then
  if [[ -f $unit ]]; then systemctl disable --now nodahub-agent.service; fi
  rm -f -- "$unit" "$conf" "$target"
  systemctl daemon-reload
  echo 'Agent removed. Service account and data directory retained.'; exit 0
fi
case "$(uname -m)" in x86_64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) die 'Unsupported architecture' ;; esac
bin=${bin:-"$(dirname "$0")/nodahub-linux-$arch"}
[[ -f $bin ]] || die "Supply a trusted Linux $arch binary via --bin"
if [[ -n $url || -n $token || -n $data || ! -f $conf ]]; then
  data=${data:-/var/lib/nodahub-agent}
  url_pattern='^(https?|wss?)://[][a-zA-Z0-9.:-]+(/[-a-zA-Z0-9_.~%/]*)?$'
  [[ $url =~ $url_pattern ]] || die 'Expected Hub base URL without credentials or query'
  [[ $token =~ ^[a-zA-Z0-9_.-]+$ ]] || die 'Invalid or missing node token'
  [[ $data =~ ^/[a-zA-Z0-9_./-]+$ && $(realpath -m -- "$data") == "$data" ]] || die 'Expected canonical absolute data directory'
fi
if ! id nodahub-agent >/dev/null 2>&1; then
  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin nodahub-agent
fi
if [[ -n $data ]]; then
  if [[ -e $data ]]; then
    [[ -d $data && $(stat -c %U "$data") == nodahub-agent ]] || die 'Existing directory must belong to nodahub-agent'
  else
    install -d -m 0700 -o nodahub-agent -g nodahub-agent "$data"
  fi
fi
install -d /usr/local/bin
stage=$(mktemp "${target}.XXXXXX")
envtmp=$(mktemp "${conf}.XXXXXX")
trap 'rm -f -- "$stage" "$envtmp"' EXIT
install -m 0755 -- "$bin" "$stage"
mv -f -- "$stage" "$target"
if [[ -n $data ]]; then
  printf 'NODAHUB_HUB_URL=%s\nNODAHUB_NODE_TOKEN=%s\nNODAHUB_DATA_DIR=%s\n' "$url" "$token" "$data" > "$envtmp"
  mv -f -- "$envtmp" "$conf"
fi
cat > "$unit" <<'UNIT'
[Unit]
Description=NodaHub node agent
After=network-online.target
Wants=network-online.target

[Service]
User=nodahub-agent
Group=nodahub-agent
AmbientCapabilities=CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_RAW
EnvironmentFile=/etc/nodahub-agent.env
ExecStart=/usr/local/bin/nodahub-agent agent
Restart=on-failure
RestartSec=5s
UMask=0077
PrivateTmp=true
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
UNIT
chmod 0644 "$unit"
systemctl daemon-reload
systemctl enable nodahub-agent.service
systemctl restart nodahub-agent.service
systemctl --no-pager status nodahub-agent.service
