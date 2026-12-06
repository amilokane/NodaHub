#!/usr/bin/env bash
set -euo pipefail
umask 077

hub_url="${1:-}"
token=""
ref="${NODAHUB_REF:-main}"
repo="amilokane/NodaHub"

die() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

if [[ $EUID -ne 0 ]]; then
  die 'Run with sudo, for example: curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install-agent-docker.sh | sudo bash -s -- https://hub.example.com'
fi
if [[ ! $hub_url =~ ^https?://([A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?)(:[0-9]{1,5})?(/[A-Za-z0-9._~%/-]*)?$ ]]; then
  die 'Hub URL must be a public HTTP(S) base URL without credentials, query, or fragment.'
fi
if [[ -r /dev/tty ]]; then
  IFS= read -r -s -p 'Node token from the Hub console: ' token < /dev/tty
  printf '\n' > /dev/tty
fi
if [[ ! $token =~ ^[A-Za-z0-9_.-]+$ ]]; then
  die 'A node token from the Hub console is required. Run this installer from an interactive terminal.'
fi
if [[ ! $ref =~ ^[A-Za-z0-9._/-]+$ || $ref == *..* ]]; then
  die 'NODAHUB_REF must name a branch, tag, or commit'
fi
case "$ref" in
  refs/heads/*) archive_url="https://codeload.github.com/$repo/tar.gz/refs/heads/${ref#refs/heads/}" ;;
  refs/tags/*) archive_url="https://codeload.github.com/$repo/tar.gz/refs/tags/${ref#refs/tags/}" ;;
  v*) archive_url="https://codeload.github.com/$repo/tar.gz/refs/tags/$ref" ;;
  [0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]*) archive_url="https://codeload.github.com/$repo/tar.gz/$ref" ;;
  *) archive_url="https://codeload.github.com/$repo/tar.gz/refs/heads/$ref" ;;
esac
for tool in curl tar docker sha256sum; do
  command -v "$tool" >/dev/null || die "Install $tool before running this installer"
done
docker compose version >/dev/null 2>&1 || die 'Install Docker Compose v2'
docker info >/dev/null 2>&1 || die 'Start the Docker daemon before running this installer'

install_id=$(printf '%s' "$token" | sha256sum | cut -c1-12)
install_dir="/opt/nodahub-agent-$install_id"
project_name="nodahub-agent-$install_id"
[[ ! -e $install_dir ]] || die "$install_dir already exists. Remove the old installation or choose another node token."
parent=$(dirname "$install_dir")
install -d -m 0755 "$parent"
stage=$(mktemp -d "$parent/.nodahub-agent-install.XXXXXX")
archive=$(mktemp "$parent/.nodahub-agent-source.XXXXXX.tar.gz")
cleanup() {
  rm -rf -- "$stage"
  rm -f -- "$archive"
}
trap cleanup EXIT

printf 'Downloading the Agent source...\n'
curl -fsSL --retry 3 "$archive_url" -o "$archive" ||
  die 'Could not download the requested source'
tar -xzf "$archive" --strip-components=1 -C "$stage"
printf 'NODAHUB_HUB_URL=%s\nNODAHUB_NODE_TOKEN=%s\n' "$hub_url" "$token" > "$stage/.env"
chmod 0600 "$stage/.env"

if ! docker compose --project-name "$project_name" --env-file "$stage/.env" \
    -f "$stage/deploy/docker-compose.agent.yml" config >/dev/null; then
  die 'Agent Compose configuration is invalid'
fi
install -d -m 0750 "$install_dir"
cp -a "$stage/." "$install_dir/"
docker compose --project-name "$project_name" --env-file "$install_dir/.env" \
  -f "$install_dir/deploy/docker-compose.agent.yml" up -d --build

printf 'Agent installed from source in %s. Confirm that the node is online in the Hub.\n' "$install_dir"
