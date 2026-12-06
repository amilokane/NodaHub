#!/usr/bin/env bash
set -euo pipefail
umask 077

repo="amilokane/NodaHub"
ref="${NODAHUB_REF:-main}"
domain="${1:-}"
install_dir="${NODAHUB_INSTALL_DIR:-/opt/nodahub}"

die() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

if [[ $EUID -ne 0 ]]; then
  die 'Run with sudo, for example: curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install.sh | sudo bash -s -- hub.example.com'
fi
if [[ ! $domain =~ ^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$ ]]; then
  die 'Pass a public domain name pointing to this server, for example hub.example.com'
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
if [[ ! $install_dir =~ ^/[A-Za-z0-9_./-]+$ || $(realpath -m -- "$install_dir") != "$install_dir" ]]; then
  die 'NODAHUB_INSTALL_DIR must be a canonical absolute path'
fi
for tool in curl tar openssl docker realpath sha256sum; do
  command -v "$tool" >/dev/null || die "Install $tool before running this installer"
done
docker compose version >/dev/null 2>&1 || die 'Install Docker Compose v2 before running this installer'
docker info >/dev/null 2>&1 || die 'Start the Docker daemon before running this installer'
[[ ! -e $install_dir ]] || die "$install_dir already exists. Choose a new NODAHUB_INSTALL_DIR or update the existing installation manually."

parent=$(dirname "$install_dir")
install -d -m 0755 "$parent"
stage=$(mktemp -d "$parent/.nodahub-install.XXXXXX")
archive=$(mktemp "$parent/.nodahub-source.XXXXXX.tar.gz")
cleanup() {
  rm -rf -- "$stage"
  rm -f -- "$archive"
}
trap cleanup EXIT

printf 'Downloading NodaHub (%s)...\n' "$ref"
curl -fsSL --retry 3 \
  "$archive_url" -o "$archive" ||
  die 'Could not download the requested source. Set NODAHUB_REF to an existing branch, tag, or commit.'
tar -xzf "$archive" --strip-components=1 -C "$stage"

admin_password=$(openssl rand -hex 24)
install_id=$(printf '%s' "$install_dir" | sha256sum | cut -c1-12)
printf 'NODAHUB_DOMAIN=%s\nNODAHUB_ADMIN_PASS=%s\nNODAHUB_INSTALL_DIR=%s\nNODAHUB_INSTALL_ID=%s\n' \
  "$domain" "$admin_password" "$install_dir" "$install_id" > "$stage/.env"
chmod 0600 "$stage/.env"
touch "$stage/.nodahub-managed"

printf 'Building NodaHub and starting the HTTPS reverse proxy...\n'
docker compose --env-file "$stage/.env" \
  -f "$stage/deploy/docker-compose.quickstart.yml" config -q
docker compose --env-file "$stage/.env" \
  -f "$stage/deploy/docker-compose.quickstart.yml" build
install -d -m 0750 "$install_dir"
cp -a "$stage/." "$install_dir/"

docker compose --env-file "$install_dir/.env" \
  -f "$install_dir/deploy/docker-compose.quickstart.yml" up -d

ready=false
for _ in {1..60}; do
  if curl -fsS --connect-timeout 5 --max-time 10 "https://$domain/healthz" >/dev/null; then
    ready=true
    break
  fi
  sleep 5
done
if [[ $ready != true ]]; then
  printf 'Hub and reverse proxy are running, but HTTPS is not ready. Check DNS and inbound ports 80/443.\n' >&2
  printf 'Inspect logs with: docker compose --env-file %q -f %q logs caddy\n' "$install_dir/.env" "$install_dir/deploy/docker-compose.quickstart.yml" >&2
  printf 'The initial admin password is: %s\n' "$admin_password" >&2
  exit 1
fi

printf 'NodaHub is ready. The admin username is admin.\n'
printf 'Save this initial admin password now: %s\n' "$admin_password"
printf 'Installer directory: %s\n' "$install_dir"
printf 'HTTPS health check passed. Sign in at https://%s\n' "$domain"
