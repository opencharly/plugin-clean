---
name: clean
description: |-
  Prune reusable build artifacts to the local document's retention (images, check runs) and sweep one-time build-candy leftovers — `charly clean`, section.operations.retention, image-tag pruning, .check run cleanup.
---

# charly clean -- Build-artifact retention + cleanup

## Overview

`charly clean` reclaims disk by applying the project's configured retention to
**reusable** build artifacts and removing **one-time** transient leftovers. It is
the on-demand counterpart to the auto-pruning that runs after `charly box build`
and `charly check run`.

`charly clean` is served by `plugin-clean` as the `subcommand:clean` capability on the method-table server (`run` row, DESIGN §4.2). The plugin owns the command AND the retention engine behind it — `pruneImagesByRetention`, `pruneCheckRuns`, `pruneBuildCandyDirs`, `invalidateImageTags`, `pruneDeepDanglingImages` and the charly-labeled image-tag CalVer/label inventory (`retention.go`), all on sdk-portable primitives (`kit.CalVer`/`kit.ListLocalImages`/`kit.BuildActivityDir`). It owns the flag grammar (`--dry-run` / `--images` / `--check` / `--deep` / `--cache` / `--scopes` / `--build-cache` / `--exports` / `--store` / `--volumes` / `--keep` / `--invalidate`), DERIVED from the declared category set in `schema/clean.cue`, the category orchestration and the report output. What it keeps is the machine's: the retention is read from the local document's `section.operations.retention` (DESIGN D-STORE-16) through the host `get config` row, and no other plugin calls into clean. `--cache`, `--scopes`, `--build-cache` and `--exports` need neither the retention nor the container engine, so they run on a host whose podman is broken; `--store` needs both the container engine and the user configuration, and refuses when a state surface or the configuration is unreadable, and uses the plugin's 32 GiB fallback ceiling when the configuration authors none.

Two artifact classes, two policies (operator principle):

- **Reusable → keep-last-N, configurable in the local document's `section:`.** Container
  image tags and `.check` run output. Retention is the MACHINE's, never a project's: it is set
  in the operations plugin's section of the local (per-host) document and applied
  automatically at creation; `charly clean` applies it on demand.

## Config (the local document's `section.operations.retention`)

```yaml
# the local document (per-host charly.yml)
section:
  operations:
    retention:
      image: 3       # per box: newest 3 distinct images, and at most 3 tags
                     # of each, after `charly box build`
      check_run: 3   # newest run dirs to keep per bed/score after `charly check run`
```

An absent count **disables** that retention (DESIGN D-STORE-16): a machine gets no surprise
pruning until it sets a value. A repository's `charly.yml` carries none of it — a project file is
shared, a host's disk is not. Every pruning command reads this one section (`kit.LocalRetention`).

## References

Read the reference for the question in hand; each is self-contained.

- `references/commands.md` — every command and flag, with the report each prints.
- `references/stores.md` — `--store` (D-STORE-7), the older store roots and how `--cache` routes each store to its reader.
- `references/pruning.md` — what gets pruned and what never does, the auto-prune at creation, and what is out of scope.

## Implementation

The repository root holds the command plugin that OWNS `charly clean` AND the retention
ENGINE: `schema/clean.cue` (the DECLARED category set — `#CleanPlugin.categories`, one row per
category with its flag, contract, `bare:` and `implies:`; the CLI grammar is derived from it),
`categories.go` (decodes that declaration from the SAME embedded schema `NewMeta` serves, and
resolves it into a `cleanPlan` — the `bare:`/`implies:` discipline as data), `command.go` (the flag grammar registered FROM the declaration, `cleanCategories`,
and the per-root report),
`exports.go` (the `--exports` category: the archive/temp name predicate, the live-build floor, and
the /proc open-handle scan) and `buildcache.go` (the `--build-cache` category: the live root's flock guard, the quarantined-sibling
discovery, and the measure-then-refuse-or-remove walk),
`store_eviction.go` (the `--store` category: `readStoreStateInventory` — the engine + quadlet
surfaces and their refusals, `planStoreEviction` — the pure per-entry verdict, `runStoreSweep` — the
live-build decline, the eviction, the reclaim and the budget verdict, plus `storeBlobBytes`),
`store_identity.go` (`classifyStore` — the reader chosen from the store's own index,
`discoverStores` — the deduped inventory, `sweepStoreBlobs` — the ONE per-store reclaim both
`--cache` and `--store` call),
`plugin.go` (`NewMeta` advertising `subcommand:clean`, `NewServer`, `CLIMain`), `runrow.go` (the `run` row: it decodes `config.args`, streams the output as chunks and ends with the exit status), `retention.go` (the engine: `pruneImagesByRetention`, `pruneCheckRuns`, `pruneBuildCandyDirs`, `invalidateImageTags`, `pruneDeepDanglingImages`, and the `charlyImageTags` inventory, importing only `sdk/kit` and `spec/spec`). `--deep` shares its engine with the default charly-labeled dangling sweep through `pruneDanglingImages`/`selectDanglingImages` in `retention.go`, parameterized by an `onlyCharly` bool: `pruneDanglingCharlyImages` (onlyCharly=true, the default sweep) and `pruneDeepDanglingImages` (onlyCharly=false, `--deep`) are thin wrappers over the one selection and removal engine, so the two categories share no duplicated listing or removal logic. `charly clean` calls `runRetention` in-package. Its input is the retention the local document's `section.operations.retention` holds, read through `kit.LocalRetention` and the host `get config` row; the engine never reads a document itself. The section is typed by CUE (`#OperationsSection` / `#Retention` in spec/schema/section.cue, each count a `#Count`), which is the one place its range is stated.

## Cross-References

- `/charly-build:build` — `charly box build` + the `retention.image` auto-prune.
- `/charly-check:check` — `charly check run` + the `retention.check_run` auto-prune.
- `/charly-vm:vm` — `charly vm destroy --disk` for VM disk removal.
