#!/bin/sh
# V-23: refuses base images without a digest and CI actions without a commit.
# Otherwise somebody else could change what we build, without a change here.
set -eu
cd "$(dirname "$0")/.."

# Earlier build stages, the empty image, and images that this repository builds.
own_images='scratch|interface|program|shellhatch:test|shellhatch-shellbox:test'

unpinned_bases() {
	sed -n 's/^FROM \(--platform=[^ ]* \)\{0,1\}\([^ ]*\).*/\2/p' Dockerfile shellbox/Dockerfile |
		grep -vE "^($own_images)$" | grep -vE '@sha256:[0-9a-f]{64}$' || true
}

unpinned_in_workflows() {
	grep -hoE '(container|_IMAGE|image): *[^ ]+' .github/workflows/*.yml | grep -vE '@sha256:[0-9a-f]{64}$' || true
	grep -hoE 'uses: *[^ ]+' .github/workflows/*.yml | grep -vE '@[0-9a-f]{40}$|uses: *\./' || true
}

unpinned=$(unpinned_bases; unpinned_in_workflows)
if [ -n "$unpinned" ]; then
	echo "Not pinned:" >&2
	echo "$unpinned" >&2
	exit 1
fi
echo "All images and actions are pinned"
