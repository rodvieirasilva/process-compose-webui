# RELEASE.md — process-compose-webui

## Versioning

SemVer. `vMAJOR.MINOR.PATCH`. Breaking API/config changes bump MAJOR; new features MINOR; fixes PATCH.

## Pre-release checks

```sh
mise run check        # lint + format:check + go tests + e2e + gitleaks — must be green
mise run release      # goreleaser --clean --skip=publish dry-run — must succeed
```

Also verify the arm64 binary boots: `./process-compose-webui-linux-arm64 --version --json` shows the new tag.

## Tagging

```sh
git tag -a v0.1.0 -m "v0.1.0: multi-instance cluster with config-as-code"
git push origin v0.1.0
```

Pushing a `v*` tag triggers `.github/workflows/release.yml`, which runs GoReleaser: cross-builds linux amd64/arm64 (+ darwin amd64/arm64), strips binaries, injects version/commit/date via ldflags, produces checksums + SBOM, and creates the GitHub release with archives named `process-compose-webui_<version>_<os>_<arch>`.

## Smoke test after release

1. Download `process-compose-webui_0.1.0_linux_arm64.tar.gz` from the release, extract, run `./process-compose-webui --version --json` — version must equal the tag.
2. Run `process-compose-webui config validate --config config.example.yaml` — exit 2 only if tokens are unset (warnings), 0 with tokens set.
3. Check CI (`ci.yml`) is green on the tag commit.

## Rollback

Releases are immutable. To roll back, tag a new patch release with the previous code (`git tag v0.1.1 <previous-commit>`), or point users at the previous release assets. Never delete a published tag.
