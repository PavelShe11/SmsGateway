#!/usr/bin/env bash
set -euo pipefail
COMPONENT=$(jq -r .component .release/meta.json)
VERSION=$(jq -r .version .release/meta.json)
REVISION=$(jq -r .revision .release/meta.json)
REPOSITORY=$(jq -r .repository .release/meta.json)
IMAGE=$(jq -r .image .release/meta.json)
[[ "$COMPONENT" == backend || "$COMPONENT" == frontend ]]

if docker buildx imagetools inspect "$IMAGE" > .release/inspect.txt 2> .release/inspect.err; then
  echo "Image already exists; validating provenance instead of rebuilding"
else
  # shortcut: registry сообщает отсутствие через manifest unknown, пересмотреть при смене registry.
  if ! grep -qi 'manifest unknown' .release/inspect.err; then
    cat .release/inspect.err >&2
    exit 1
  fi
  if [[ "$COMPONENT" == backend ]]; then
    skopeo copy --preserve-digests oci-archive:.release/backend.tar "docker://$IMAGE"
  else
    docker buildx build --platform linux/amd64 --target final \
    --label "org.opencontainers.image.version=$VERSION" \
    --label "org.opencontainers.image.revision=$REVISION" \
    --label "org.opencontainers.image.source=https://github.com/$REPOSITORY" \
    --tag "$IMAGE" --provenance=false --sbom=false --push "./$COMPONENT"
  fi
fi

docker buildx imagetools inspect "$IMAGE" > .release/inspect.txt
DIGEST=$(awk '$1 == "Digest:" { print $2; exit }' .release/inspect.txt)
[[ "$DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]]
if [[ "$COMPONENT" == backend ]]; then
  tested=$(skopeo inspect --raw oci-archive:.release/backend.tar | sha256sum | cut -d' ' -f1)
  [[ "$DIGEST" == "sha256:$tested" ]]
fi
PINNED="${IMAGE%:*}@$DIGEST"
docker pull --platform linux/amd64 "$PINNED"
docker image inspect "$PINNED" > .release/image-config.json
jq -e --arg version "$VERSION" --arg revision "$REVISION" \
  --arg source "https://github.com/$REPOSITORY" \
  '.[0].Config.Labels |
   .["org.opencontainers.image.version"] == $version and
   .["org.opencontainers.image.revision"] == $revision and
   .["org.opencontainers.image.source"] == $source' .release/image-config.json
jq -n --arg image "$IMAGE" --arg digest "$DIGEST" --arg pinned "$PINNED" \
  '{image:$image,digest:$digest,pinned:$pinned}' > dist-release/image.json
