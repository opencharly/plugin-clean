# charly clean — the commands and their flags

## Commands

```bash
charly clean              # apply retention now: prune images + check runs + build-candy leftovers
charly clean --dry-run    # print everything that WOULD be removed; touch nothing
charly clean --images     # only image-tag retention
charly clean --check       # only check-run retention
charly clean --deep        # store-wide untagged/dangling-image purge (see below); runs ONLY
                           # this category unless combined with --images/--check
charly clean --deep --dry-run   # the safe default probe: report the would-remove count +
                                # an UPPER-BOUND reclaimable-bytes figure for --deep; touch nothing
charly clean --keep N     # override the retention count for this run (0 = section.operations.retention)
charly clean --invalidate '<glob>'   # remove charly-labeled image tags matching the glob
                                     # (full ref or last segment; in-use skipped; runs ONLY this)
charly clean --cache      # reclaim unreferenced blobs from every named charly cache (the
                          # content-addressed ArtifactStore's own GC); reports each store's live
                          # entries + the blobs/bytes it would reclaim; runs ONLY this category
charly clean --scopes     # reap HUNG transient build scopes — the systemd user scopes
                          # buildah/podman put a build container into (runc-buildah-*.scope).
                          # A scope is stopped only when it has hung; a live one is left alone
charly clean --build-cache        # reclaim the builder's persistent cache — the daemon's state
                                  # root (<cache>/buildkitd) when no daemon owns it, plus every
                                  # quarantined sibling (buildkitd.broken-*); bytes per root
charly clean --build-cache --dry-run  # the same report; removes nothing, and does not even
                                      # create the daemon's lock file to ask who owns the root
charly clean --exports    # remove the builder's INTERMEDIATE OCI export archives — the tarballs a
                          # build stages beside the daemon's cache and deletes once its bridge
                          # completes; only a failed or crashed build leaves one. Declines while
                          # any build is live and names an archive a process holds open
charly clean --store      # D-STORE-7: evict the charly image store entries the HOST's charly
                          # state no longer references (engine containers + quadlet units), free
                          # the blobs no surviving entry reaches, and report the retained size
                          # against the AUTHORED budget; REFUSES when a state surface cannot be read
charly clean --store --dry-run   # the same decision, entry by entry, with the reason for each;
                                 # touches nothing
charly clean --volumes    # REPORT ONLY: the directories under the engine's volume store that the
                          # engine does not list, by name and size. It removes nothing: with
                          # `transient_store = true` the engine forgets its records at reboot
                          # while the data stays, so such a directory can be a live volume.
                          # `podman volume create <name>` adopts one with its content
```

With **none** of `--images` / `--check` / `--deep` / `--cache` / `--scopes` / `--build-cache` /
`--exports` / `--store` / `--volumes`, the **five** DEFAULT categories run (image-tag + check-run + build-candy +
scopes + exports);
naming ANY category flag suppresses that default set and runs only what was named (plus, for
`--deep`, the scope reap below). `--scopes` IS in the default set because it is itself a category
flag, and `--deep` and `--cache` and `--build-cache` and `--store` NEVER fire implicitly — for
`--store` that is a safety property, not a preference: it is the only category that deletes
ARTIFACTS.
**The discipline is DECLARED, not coded.** The category set lives in
`schema/clean.cue` (`#CleanPlugin.categories`: one row per category, with its flag
word, its one-line contract — which is also the flag's help text — `bare:` = runs on an unqualified
`charly clean`, and `implies:` = the categories naming this one also runs). `cleanCategories`
(categories.go) derives the run set from those rows: named → runs; a running category also runs the
ones it `implies:`, transitively; `bare: true` runs when NO category was named. So `--deep` reaps
build scopes because `deep` declares `implies: ["scopes"]`, and a bare `charly clean` reaps them
because `scopes` declares `bare: true` — a new category is a row of the declaration.
`--keep N` overrides both the image and check-run retention counts for the invocation (it does
not affect `--deep`, which has no keep-N — it purges every untagged image).
**Category names, from the engine's own header** (`retention.go`): *image-tag / build-candy / check-run
pruning*, plus the `--deep` store-wide purge, the `--cache` blob sweep and the `--store` entry
eviction. The middle one prunes
`.build/_candy/<candy>.<version>/` per candy (`pruneBuildCandyDirs`).

**`--deep` — the store-wide untagged/dangling-image purge.** The default image-tag sweep above
only ever touches images carrying the `ai.opencharly.box` label. A multi-stage build's
INTERMEDIATE stage images (`FROM ... AS stagename`) are never labeled — `WriteLabels` stamps the
`ai.opencharly.*` labels only on the FINAL stage — so they accumulate as unlabeled dangling
images completely invisible to the default sweep, wasting disk and confounding build-corruption
diagnosis on a host with many builds behind it. `charly clean --deep` closes this gap: it lists
EVERY untagged (dangling) image in local storage, charly-labeled or not, and removes each one
(`rmi` without `-f`, so any image still referenced by a container or a kept tag is safely
skipped — the same backstop the default sweep relies on). It never runs mid-build (the same
live-build guard the default dangling sweep uses) and never fires implicitly on a plain `charly
clean` — it is strictly opt-in. Removing a dangling image also frees any layer blobs it alone
held (the engine's overlay storage GCs an unreferenced layer once its last referencing image is
gone), so `--deep` is effectively a dangling-image-plus-unused-layer prune in one pass.
`--deep --dry-run` reports the would-remove image count plus an UPPER-BOUND reclaimable-bytes
figure (summed from each candidate's reported storage size) without touching anything — the safe
default probe before running it for real.

**The reclaimable-bytes figure is "up to", never a firm prediction.** Each image's reported
storage size counts EVERY layer it references, and dangling images routinely SHARE layers with
images that stay (retained tags, other dangling images) — removing an image frees only the
layers it held UNIQUELY, so actual disk freed is usually much less than the naive per-image sum.
RDD-verified live: a `--deep` purge removing 68 untagged images (3,552 → 3,484 images) reported
~92.6 GiB via this sum but freed only ~4.6 GiB of real disk (132.6 GB → 128 GB) — most of those
bytes stayed shared with the ~3,400 remaining (largely stale-tagged) images. Pair `--deep` with
`--invalidate` (which removes stale image TAGS, freeing whatever layers only they still held) to
get closer to the reported figure and reclaim more of the store.

**`--exports` — the builder's intermediate export archives.** Every image build stages its result
as an OCI layout archive under the builder's state root (`buildkitdrive.StageDir`), bridges it into
the run engine, and deletes it. The archive has ONE consumer and no later build reuses its name, so
whatever is left there is debris: a build that failed (the exporter opens its destination before the
solve completes, so an ENOSPC leaves a partial file), a bridge that failed, a crash or a kill — and
`--build-cache` cannot cover it, because that category reclaims the WHOLE root and therefore refuses
while the daemon holds its one-instance lock, which a long-lived daemon always does. Measured on a
host with a build history: 71 archives, 68 GiB, and an export that finally failed on a full disk
under a path nobody recognised as a leak.
Two guards, both load-bearing: the sweep declines wholesale while any build is live (the same
`liveBuildFloor` every destructive category uses), and it NAMES and leaves any archive a process
holds open — the lock alone is not enough (measured: `locks/builds` was empty while a build was
mid-resolve, and a `podman load` holds its archive open exactly while it must not be removed).

**`--build-cache` — the builder's persistent cache.** `sdk/buildkitdrive`
owns the buildkitd daemon's persistent `--root` at `CacheDir()/buildkitd` (`StateRoot`). It is NOT one of
charly's stores: a store tree IS an OCI Image Layout and nothing else (D-STORE-3) — it carries no
`oci-layout` marker and it MUST carry a `buildkitd.lock` — so none of the other categories can see it
(`--images` prunes the ENGINE's storage, `--check` sweeps `.check/` run dirs, `--deep` purges dangling
engine images, `--cache` walks the OCI-layout stores under the cache root, `--scopes` reaps systemd build
scopes). Measured on a real host: the live root held 50 GiB and a quarantined sibling
(`buildkitd.broken-1794801825`) held 105 GiB that could be removed only by hand with `sudo rm -rf`
after 301 708 container-owned files refused to go — and nothing in the tree emitted that `.broken-*`
name. This category is that path, with an owner.

Two instruments, one category:

- **The live root** — removed only when no daemon owns it. A running `buildkitd` holds an exclusive
  flock on `<root>/buildkitd.lock` for its whole life (that lock is how BuildKit enforces one daemon per
  root), so the lock IS the holder's liveness signal. The sweep SEIZES the lock before it touches the
  root — so no daemon can start halfway through — and refuses, naming the daemon by its lock and its
  socket, when it cannot acquire it. A lock dies with its holder (D-STORE-7), so a store left by a
  crashed daemon is reclaimable without asking anyone.
- **Quarantined siblings** — every `<state-root>.broken-*` directory beside it is reclaimed
  UNCONDITIONALLY: a store is only quarantined because it was abandoned, so there is nothing to race.
  This plugin does not CREATE that name (quarantining is a recovery decision for the store's owner);
  it recognizes it, which is what turns an improvised directory into a shape with an owner.

Bytes are reported PER ROOT (the live root carries its own line; the quarantined roots share a count
line plus one status line each), `--dry-run` reports the SAME figures and touches nothing (it does not
even create the lock file to ask who owns the root), and the category never fires on a bare
`charly clean`. A tree this user cannot delete WHOLE — a rootless build leaves its store owned by
container-mapped UIDs, the measured case — is reported BY NAME with the blocking path and the uid that
owns it and left EXACTLY as it was: the walk that measures a root also decides whether a whole-tree
removal is possible, so the sweep never half-deletes a store and never claims a removal it did not
perform. A directory the user OWNS but cannot write is not a blocker (the owner may relax the mode);
an empty read-only directory is not a blocker either (rmdir needs write on the PARENT, not on the
directory itself). Both paths come from `sdk/buildkitdrive`; nothing here builds a `<cache>/buildkitd`
path by hand, and the sweep needs neither the container engine nor the retention — so it
works on a host whose podman is missing or broken.
