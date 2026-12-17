# One-node VM

**Unverified:** this deployment has not been run on a real VM.

Choose a Linux VM that qualifies under your own provider's free allocation.
Check region, disk, public IPv4 and traffic costs first. No cloud resources
are provisioned by this repository. Use a small persistent disk, systemd,
SSH key login and an inbound firewall allowing only SSH from your address.
Keep port 7100 closed to external traffic. One node cannot survive host loss.

1. Copy the extracted source onto the VM. Install Go 1.23+, OpenSSL and curl.
   Check `go version`. The installer builds as your login user, then uses sudo
   to install the binary and unit, create /etc/arena.env with mode 0600 on
   first install, enable the service and restart it. Review those paths before
   re-running on an existing host.
2. From ARENA run `sh deploy/install.sh`. Check
   `sudo systemctl is-active raftkv` and
   `sudo journalctl -u raftkv -n 30 --no-pager`.
   The dynamic service user has a persistent systemd StateDirectory.
3. Run the following over SSH on the VM. Use fresh IDs if repeating the
   procedure. The last read must return green and the service must elect
   itself leader again. The helper reads the authorization header through
   stdin without printing the token.

```sh
node() {
  sudo sed 's/^ARENA_TOKEN=/Authorization: Bearer /' /etc/arena.env |
    curl -fsS -H @- -H 'Content-Type: application/json' "$@"
}
url=http://127.0.0.1:7100
node "$url/status"
node "$url/kv" -d '{"op":"write","id":"vm-w1","key":"color","value":"green"}'
sudo systemctl restart raftkv
sleep 2
node "$url/status"
node "$url/kv" -d '{"op":"read","id":"vm-r1","key":"color"}'
```

4. Confirm an unauthenticated request receives 401 and `ss -lnt` shows
   127.0.0.1:7100 only. Use SSH port forwarding if remote access is needed.
   Stop with `sudo systemctl disable --now raftkv`. Preserve the data and
   private environment file for restart. Rotation requires a new random
   token in /etc/arena.env followed by a service restart.
