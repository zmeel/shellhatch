#!/bin/sh
# Builds both images for Intel/AMD and ARM, and shows which digests belong to
# this commit. Only runs in CI, from publish.yml.
set -eu
cd "$(dirname "$0")/.."

registry=ghcr.io/$(echo "$GITHUB_REPOSITORY" | tr '[:upper:]' '[:lower:]')
metadata=$(mktemp)
trap 'rm -f "$metadata"' EXIT INT TERM

# Prints the line for the .env file.
publish() {
	variable=$1 name=$2 folder=$3
	docker buildx build --platform linux/amd64,linux/arm64 --provenance=false --push \
		--label "org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY" \
		--label "org.opencontainers.image.revision=$GITHUB_SHA" \
		--tag "$name:$GITHUB_SHA" --metadata-file "$metadata" "$folder" >&2
	echo "$variable=$name@$(jq -re '."containerimage.digest"' "$metadata")"
}

shellhatch=$(publish SHELLHATCH_IMAGE "$registry" .)
shellbox=$(publish SHELLBOX_IMAGE "$registry-shellbox" shellbox)

{
	echo "Images of commit $GITHUB_SHA. Put these lines in the .env file on your NAS:"
	echo '```'
	echo "$shellhatch"
	echo "$shellbox"
	echo '```'
} >>"$GITHUB_STEP_SUMMARY"
