#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
go build -buildvcs=false -o bin/raftkv ./core
sudo install -m 0755 bin/raftkv /usr/local/bin/raftkv
sudo install -m 0644 deploy/raftkv.service /etc/systemd/system/raftkv.service
if ! sudo test -f /etc/arena.env; then
  token=$(openssl rand -hex 32)
  printf 'ARENA_TOKEN=%s\n' "$token" | sudo install -m 0600 /dev/stdin /etc/arena.env
fi
sudo systemctl daemon-reload
sudo systemctl enable raftkv.service
sudo systemctl restart raftkv.service
sudo systemctl --no-pager status raftkv.service
