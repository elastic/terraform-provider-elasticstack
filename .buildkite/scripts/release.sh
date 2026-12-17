#!/bin/bash

set -euo pipefail

echo "--- Download dependencies"
make vendor

echo "--- Importing GPG key"
# Stop gpg-agent on exit so a passphrase cached by the signing step does not
# outlive the release. The import itself needs no passphrase.
trap 'gpgconf --kill gpg-agent || true' EXIT
echo -n "$GPG_PRIVATE_SECRET" | base64 --decode | gpg --import --batch --yes

echo "--- Release the binaries"
make release
