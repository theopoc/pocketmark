#!/usr/bin/env bash
# Install psql and pg_dump matching the PostgreSQL 18 server used by tests.
set -euo pipefail

sudo apt-get update -qq
if ! apt-cache show postgresql-client-18 >/dev/null 2>&1; then
  sudo install -d /usr/share/postgresql-common/pgdg
  sudo curl --fail --silent --show-error --location \
    --output /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc \
    https://www.postgresql.org/media/keys/ACCC4CF8.asc
  . /etc/os-release
  echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt ${VERSION_CODENAME}-pgdg main" \
    | sudo tee /etc/apt/sources.list.d/pocketmark-pgdg.list >/dev/null
  sudo apt-get update -qq
fi
sudo apt-get install --yes --no-install-recommends postgresql-client-18
echo /usr/lib/postgresql/18/bin >> "$GITHUB_PATH"
