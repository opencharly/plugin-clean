# charly clean — the image store: `--store`, the older roots and the `--cache` routing

## The `--store` category — `D-STORE-7`, the image store's ENTRY policy

`DESIGN.md:2488` (`D-STORE-7`): *"`charly clean` keeps what state references and evicts the rest
within a size budget; locks die with their holder."* `--store` implements that row for the charly
image store — the `registry` NAMED store under the cache root, whose entries are the artifacts every
build APPENDS (a rebuild produces a different digest, so it is a different key beside the old one,
never a replacement). Nothing else ever removed an entry, so a store measured at 283 GiB / 172
entries on the host this was written on grew by one artifact per rebuild forever.

**It is a REFERENCE rule, never a recency one.** `retention.image`'s "newest N" would delete a running
deployment's image if it happened to be the fourth; `--store` asks what charly's own state still
names, from two surfaces read through shared resolvers:

| Surface | What it is | Why it is in the inventory |
|---|---|---|
| the container engine (`podman ps -a`) | every container, running or stopped: its image ref and its image ID | the runtime truth a deploy actually runs — the surface `charly status --json` publishes as `image_ref` |
| the quadlet units (`$HOME/.config/containers/systemd/charly-*.container`, `Image=`) | the unit charly wrote for each pod deploy | the ONLY record of an ENABLED deploy whose container does not exist yet (`status --all`'s `enabled` rows carry no `image_ref`) |

Each state reference is resolved to an entry through **`ImageStore.Lookup`** — the store's own
"the newest entry whose annotation names this reference" — because state names a REFERENCE while
the store keys on the artifact's DIGEST. That resolution is also what makes a *superseded rebuild of
a referenced tag* reclaimable: when the engine still runs `vision-gate` and the store holds five
entries under that annotation, the name resolves to the newest and the four older ones are evicted
with the reason `superseded: … the store resolves it to <digest>`. One entry can answer for SEVERAL
references: identical content built under different tags is one content-keyed entry carrying every
reference it was added under (`storekit.ImageReferences`), so the sweep resolves each of them and
keeps the entry when ANY of them keeps it, naming that reference in the reason. An entry whose own content
address (digest) a container or a pin names is kept outright. An entry carrying no reference
at all is kept as `unclassifiable`, because the only verdict that
cannot be wrong is to leave it.

**It refuses rather than assume.** An unreadable state surface is NOT an empty one: "nothing is
referenced" is how a sweep deletes the image a running deployment was built from. So a failed
`podman ps`, a quadlet that cannot be read, a charly quadlet with no `Image=` line, an index that
disagrees with its own entries, or a store that cannot be enumerated **aborts the whole sweep** with
an error naming the surface and the path, and evicts nothing. `--dry-run` refuses on exactly the
same inputs — a dry run that predicted an eviction the real run then refused would be a lie about
the plan.

**The ceiling is the MACHINE's, and it never authorises evicting live state.** A machine authors it in
its USER CONFIGURATION — `~/.config/charly/charly.yml`, the per-host file `D-STORE-2` makes the home for
what the user sets — as a declared section beside `cache:`/`ledger:`/`deploy:`/`system:`:

```yaml
clean:
  store_budget:
    bytes: 274877906944      # 256 GiB
```

`bytes` is `int & >0`, projected as `int64` (256 GiB does not fit a 32-bit `int`; the wrap on 386/arm
would be silent). The plugin's own `schema/clean.cue` `#CleanPlugin.store_budget.bytes` (32 GiB) is the
FALLBACK for a machine that authors nothing, and the report names which applied: `ceiling: user config`
vs `ceiling: plugin default`. Three states, never a sentinel: absent (nil at every level) → the
fallback; authored positive → that number; unreadable or authored non-positive → REFUSE, naming the
file, because a parse failure must never evict a machine's builds under a ceiling it never wrote.

The sweep reports the store's RETAINED bytes against the ceiling and says `within budget` or `OVER
budget by <bytes>`; being over budget is REPORTED, never "fixed", because the entries left are the ones
state references.

**What a dry run can and cannot say.** The DECISION is identical in both modes (same entries, same
reasons, tested by mutation). The BYTE figure is not: a dry run measures the store as it is (`N
held of <budget>`) plus the blobs already unreferenced, while the retained size after eviction needs
the eviction — the store's public surface cannot size a hypothetical entry set without deleting it,
and a number that looked like the post-sweep size while being the pre-sweep one is exactly the kind
of figure this report exists to avoid.

A live build makes it **decline**: an artifact's blobs are published BEFORE its entry, so a sweep
between the two would free bytes an in-flight entry has not indexed yet.

**Out of scope, stated rather than guessed:** DECLARED configuration is not state. A `kind: vm`
whose disk was built from a container image is the one place a store artifact is needed without any
host record naming it.

## The older store roots

`--cache` also disposes of the store roots the migration record retires. One of them is not a cache
entry at all: the image store's data root (`$XDG_DATA_HOME/charly/images`) holds built images, though
the reader and the writer resolve the cache root's `registry` store, so a host with build history can
carry hundreds of GiB at a path nothing resolves.

That root is **ingested, never removed**: every entry is re-published into `registry` (its blobs
hardlinked where the trees share a filesystem, copied otherwise — reported either way; its descriptor
re-keyed into the current entry shape), every entry and every reference is VERIFIED in the
destination, and only then is the source tree removed. There is no keep set, so no state surface can
make it unsafe; the refusal points are the bytes it moves (an unreadable index, an entry with no
reference, a manifest the tree does not hold) and each names itself. `charly clean --store` then
applies D-STORE-7 to the ingested content: it keeps what state references and evicts the rest within
the authored budget.

There is no data-root resolver: D-STORE-1 declares four roots and data is not among them, so the
older path is a recorded fact in the retirement record — spelled once, expanded by one function that
resolves no store and feeds no reader.

## The `--cache` category's routing — one reader per store, chosen by IDENTITY

`--cache` sweeps every named store's unreferenced blobs. It used to run in two halves — `spec/cache`
layouts by name, and `storekit` stores by name — and to SKIP the storekit half whenever the two
roots resolved to the same directory. `CHARLY_CACHE_DIR` is exactly that case (it is the one
override `D-STORE-1` blesses, and how a bed isolates its cache), so on those hosts the
storekit-written `registry` store was handed to `spec/cache`'s IMAGE-BLIND `GCStats`: it deleted a
live image's manifest, config and layers and left the entry answering `Lookup(ref)` for bytes that
were gone. The mirror mistake was available too — storekit's reader
would have decoded `spec/cache` manifests as empty entries and freed their payloads.

The reader is now chosen from the STORE'S OWN INDEX (`classifyStore`): every descriptor an
`application/vnd.opencharly.store.entry.v1+json` entry manifest → storekit; every descriptor an OCI
image manifest → `spec/cache`. The two enumerations are deduped into ONE inventory by resolved
directory, so no store is skipped and none is swept twice; a store whose index mixes media types, or
cannot be read, is REFUSED and reported by name. Because the image store is never opened by
`spec/cache` any more, no `.lock` is written inside its tree either (`D-STORE-3`, `DESIGN.md:2484`).
