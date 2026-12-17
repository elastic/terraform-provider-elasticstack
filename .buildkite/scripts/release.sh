#!/bin/bash

set -euo pipefail

echo "--- Download dependencies"
make vendor

echo "--- Importing GPG key"
# goreleaser passes the passphrase to gpg on every signature, so gpg-agent
# never needs to cache it: disable the cache, and stop the agent on exit as a
# backstop. The import itself needs no passphrase.
GNUPG_HOME_DIR="$(gpgconf --list-dirs homedir)"
mkdir -p "$GNUPG_HOME_DIR"
chmod 700 "$GNUPG_HOME_DIR"
printf 'default-cache-ttl 0\nmax-cache-ttl 0\n' > "$GNUPG_HOME_DIR/gpg-agent.conf"
gpgconf --kill gpg-agent
trap 'gpgconf --kill gpg-agent || true' EXIT
echo -n "$GPG_PRIVATE_SECRET" | base64 --decode | gpg --import --batch --yes

echo "--- Release the binaries"
make release
