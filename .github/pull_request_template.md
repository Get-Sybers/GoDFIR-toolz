<!-- The title becomes the squash commit: `type(scope): summary` (Conventional Commits). -->

## What and why

<!-- What changes, and the reasoning that is not in the diff. -->

## Checklist

- [ ] A changed `Dockerfile` raises its `GODFIR_RELEASE` (breaking change to our contract: major; new capability in our code: minor; everything else: patch)
- [ ] `./conform.sh <tool>` passes for every tool this touches
- [ ] `<tool>/contract.yml` and `images.yml` are copied to the roles that ship them
- [ ] `CHANGELOG.md` has an entry under `## [Unreleased]`
- [ ] No evidence, credentials or generated output is committed
