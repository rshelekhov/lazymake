# Releasing lazymake

Pushing a `v*` tag triggers the [release workflow](.github/workflows/release.yml). GoReleaser publishes the archives, packages and checksums to GitHub Releases. A separate step updates the existing formula in [rshelekhov/homebrew-tap](https://github.com/rshelekhov/homebrew-tap). Homebrew Core maintains its own formula.

## Before tagging

1. Prepare a release PR with the version and date in [CHANGELOG.md](CHANGELOG.md). Check the installation instructions and examples in [README.md](README.md).
2. Verify that CI passes. Test the release locally with Go, GNU Make, GoReleaser v2 and Ruby with ERB. Use a clean checkout because the snapshot replaces `dist/` and runs `go mod tidy`.

```sh
make test
goreleaser check
make snapshot
(cd dist && shasum -a 256 -c checksums.txt)
```

The snapshot builds archives for macOS, Linux and Windows on amd64 and arm64, plus Linux deb, rpm and apk packages. It renders and syntax-checks `dist/lazymake.rb` without publishing anything. The snapshot version is based on the last tag. Its download URLs are for inspection only.

Run the binary for your platform. For example, on Apple Silicon you can use the following commands.

```sh
bin=dist/lazymake_darwin_arm64_v8.0/lazymake
"$bin" --version
"$bin" list -f Makefile --json
"$bin" explain build -f Makefile --json
"$bin" check -f examples/dangerous.mk --fail-on none
```

## Publish

After merging the release PR, confirm the version and release date on the intended commit. Set `tag` to the new version and push only that tag.

```sh
git switch main
git pull --ff-only origin main
git log -1 --oneline
tag=v0.6.0
git tag -a "$tag" -m "Release $tag"
git push origin "$tag"
```

The workflow uses `GITHUB_TOKEN` to publish the release. Only the tap update step uses `HOMEBREW_TAP_GITHUB_TOKEN`, which needs permission to read and write contents in `rshelekhov/homebrew-tap`.

## Verify

- Check the [workflow run](https://github.com/rshelekhov/lazymake/actions/workflows/release.yml) and [release assets](https://github.com/rshelekhov/lazymake/releases). Compare the binary's `--version` output with the tag without its leading `v`.
- Check the four URLs and SHA-256 values in `Formula/lazymake.rb` in the tap. On a clean machine, run `brew install rshelekhov/tap/lazymake` and `brew test rshelekhov/tap/lazymake`.
- If updating the tap fails after publication, check the existing release first. Compare the published checksums with the archives used to generate the formula. Fix the tap credentials or formula separately and leave the published tag in place.
