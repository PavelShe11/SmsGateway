#!/usr/bin/env bash
# Build one candidate, or restore the immutable release image on retries.
set -euo pipefail
archive=${1:?Pass path for OCI archive}
revision=$(git rev-parse HEAD)
version="candidate-$revision"
source_url="https://github.com/${GITHUB_REPOSITORY:?}"
if [[ ${GITHUB_REF:-} == refs/tags/backend/v* ]]; then
  version=${GITHUB_REF#refs/tags/backend/v}
  [[ "$version" =~ ^[1-9][0-9]*\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
  repository="docker.io/${DOCKERHUB_NAMESPACE:?Set release Docker Hub namespace}/sms-gateway-backend"
  registry_error=$(mktemp)
  trap 'rm -f "$registry_error"' EXIT
  if digest=$(skopeo inspect --format '{{.Digest}}' "docker://$repository:$version" 2>"$registry_error"); then
    [[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]]
    skopeo copy --preserve-digests "docker://$repository@$digest" "oci-archive:$archive"
    skopeo inspect --config "oci-archive:$archive" |
      jq -e --arg version "$version" --arg sha "$revision" --arg source "$source_url" '
        .config.Labels |
        .["org.opencontainers.image.version"] == $version and
        .["org.opencontainers.image.revision"] == $sha and
        .["org.opencontainers.image.source"] == $source'
    exit 0
  fi
  if ! grep -qi 'manifest unknown' "$registry_error"; then
    cat "$registry_error" >&2
    exit 1
  fi
fi

docker buildx build --platform linux/amd64 --target final --provenance=false --sbom=false \
  --label "org.opencontainers.image.version=$version" \
  --label "org.opencontainers.image.revision=$revision" \
  --label "org.opencontainers.image.source=$source_url" \
  --output "type=oci,dest=$archive" ./backend
