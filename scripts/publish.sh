#!/usr/bin/env bash
# Called only by the serialized publication job after both native smoke tests.
set -euo pipefail
repo="repos/$GITHUB_REPOSITORY"
if [[ $GITHUB_REF == refs/heads/main ]]; then
    tip=$(gh api "$repo/commits/main" --jq .sha)
    if [[ $tip != "$GITHUB_SHA" ]]; then
        echo "Skipping superseded main build"
        exit 0
    fi
fi
existing=$(gh api --paginate "$repo/releases" --jq '.[].tag_name')
aliases=$(python3 scripts/release-tags.py "$VERSION" <<< "$existing")
read -ra tags <<< "$aliases"
for arch in amd64 arm64; do
    name="docsis-toolkit-$VERSION-linux-$arch"
    mkdir -p "dist/image/out/$arch"
    tar -xzf "dist/$name.tar.gz" -C "dist/image/out/$arch" --strip-components=1 "$name/docsis-toolkit"
    if [[ $GITHUB_REF == refs/heads/main ]]; then
        mv "dist/$name.tar.gz" "dist/docsis-toolkit-main-linux-$arch.tar.gz"
    fi
done
(cd dist && sha256sum ./*.tar.gz > SHA256SUMS && sha256sum -c SHA256SUMS)
files=(dist/*.tar.gz dist/SHA256SUMS)
args=()
for tag in "${tags[@]}"; do args+=(-t "$IMAGE:$tag"); done

if [[ $GITHUB_REF_TYPE == tag ]]; then
    # Ignore only a missing tag. An authentication or registry failure must stop publication.
    if result=$(docker buildx imagetools inspect "$IMAGE:${tags[0]}" 2>&1); then
        echo 'Exact image tag already exists' >&2
        exit 1
    elif [[ $result != *"not found"* && $result != *"MANIFEST_UNKNOWN"* ]]; then
        echo "$result" >&2
        exit 1
    fi
    awk -v heading="## ${VERSION%-rc.*}" '/^## / { if (printing) exit; printing=($0==heading); next } printing' CHANGELOG.md > dist/notes
    grep -q '[[:alnum:]]' dist/notes
    printf '\n[API guide](%s/%s/blob/%s/docs/api.md)\n' "$GITHUB_SERVER_URL" "$GITHUB_REPOSITORY" "$GITHUB_SHA" >> dist/notes
    options=(--latest=false)
    if [[ $VERSION == *-rc.* ]]; then options+=(--prerelease); fi
    gh release create "$VERSION" --verify-tag --draft --title "$VERSION" --notes-file dist/notes "${options[@]}" "${files[@]}"
fi

docker buildx build --platform linux/amd64,linux/arm64 --build-context binaries=dist/image \
    --label "org.opencontainers.image.source=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY" \
    --label "org.opencontainers.image.revision=$GITHUB_SHA" --label "org.opencontainers.image.version=$VERSION" \
    "${args[@]}" --push .

if [[ $GITHUB_REF_TYPE == tag ]]; then
    latest=false
    if [[ " $aliases " == *' latest '* ]]; then latest=true; fi
    gh release edit "$VERSION" --draft=false --latest="$latest"
else
    notes="Preview of main at $GITHUB_SHA. Use a numbered release for production."
    if grep -qx rolling-main <<< "$existing"; then
        gh api --method PATCH "$repo/git/refs/tags/rolling-main" -f sha="$GITHUB_SHA" -F force=true
        gh release upload rolling-main --clobber "${files[@]}"
        gh release edit rolling-main --notes "$notes" --title main --prerelease --latest=false
    else
        gh release create rolling-main --target "$GITHUB_SHA" --notes "$notes" --title main --prerelease --latest=false "${files[@]}"
    fi
fi
