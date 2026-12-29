#!/bin/sh
# V-23: refuses base images without a digest and CI actions without a commit.
# Otherwise somebody else could change what we build, without a change here.
set -eu
cd "$(dirname "$0")/.."

# Earlier build stages, the empty image, and images that this repository builds.
own_images='scratch|interface|program|shellhatch:local|shellhatch-shellbox:local'

unpinned_bases() {
	sed -n 's/^FROM \([^ ]*\).*/\1/p' Dockerfile shellbox/Dockerfile |
		grep -vE "^($own_images)$" | grep -vE '@sha256:[0-9a-f]{64}$' || true
}

# Every server builds its images itself, so compose.yml may not name any other.
foreign_in_compose() {
	sed -n 's/^ *image: *//p' compose.yml | grep -vE "^($own_images)$" || true
}

unpinned_in_workflows() {
	grep -hoE '(container|_IMAGE|image): *[^ ]+' .github/workflows/*.yml | grep -vE '@sha256:[0-9a-f]{64}$' || true
	grep -hoE 'uses: *[^ ]+' .github/workflows/*.yml | grep -vE '@[0-9a-f]{40}$|uses: *\./' || true
}

unpinned=$(unpinned_bases; foreign_in_compose; unpinned_in_workflows)
if [ -n "$unpinned" ]; then
	echo "Not pinned:" >&2
	echo "$unpinned" >&2
	exit 1
fi
echo "All images and actions are pinned"
