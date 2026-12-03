# rysk sdks

Monorepo for the Rysk client stack: the Go CLI and the SDKs that wrap it.

| Package | Path | Published as | Release tag |
| --- | --- | --- | --- |
| CLI | [`packages/cli`](packages/cli) | GitHub release binaries | `cli-vX.Y.Z` |
| TypeScript SDK | [`packages/ts`](packages/ts) | npm [`ryskv12`](https://www.npmjs.com/package/ryskv12) | `ts-vX.Y.Z` |
| Python SDK | [`packages/py`](packages/py) | PyPI [`ryskV12`](https://pypi.org/project/ryskV12/) | `py-vX.Y.Z` |
| Rust SDK | [`packages/rs`](packages/rs) | crates.io `ryskv12` | `rs-vX.Y.Z` |
| C++ SDK | [`packages/cpp`](packages/cpp) | source, via CMake | `cpp-vX.Y.Z` |

The SDKs do not reimplement the protocol — they spawn the CLI binary and talk
to it over stdio. A websocket connection is one long-lived `connect` process:
server messages come out on its stdout, and the SDK writes commands (quotes,
transfers, account reads) to its stdin, where they are signed and sent in that
same process. Published SDK packages download the CLI from this
repo's releases (`scripts/fetch_latest_release.sh`, picking the newest `cli-v*`
release). Point them elsewhere with `RYSK_CLI_REPO` / `RYSK_CLI_TAG_PREFIX`.

How the two RFQ flows work end to end, whichever package you use:

- [`docs/v12.md`](docs/v12.md): the websocket auction. Makers listen for RFQs,
  bid in real time and pay premiums from a deposited balance.
- [`docs/premium.md`](docs/premium.md): the HTTP premium RFQ. A pool opens
  requests, makers post signed quotes, and the pool takes one on chain.

Every settled trade from both, already on chain, streams from `rysk trades`
(`tradesArgs` / `trades_args` in the SDKs): one json trade per line, labelled
`"source": "v12"` or `"v8"`, with strike, quantity and price in both e8 and
e18, and a `timestamp`: a backlog indexed after a restart arrives late, and it
tells that from new trades. `--accounts 0xA,0xB` keeps only the trades those accounts bought or sold.
It needs no key, and exits when either feed drops: rerun it to resume.

### Read only

Build an SDK without a private key (or with `""`) to watch without trading. The
CLI then gets a blank key, which hides any `RYSK_PRIVATE_KEY` in your
environment, so a command that signs fails with
`Required flag "private_key" not set`. These need no key:

| | |
| --- | --- |
| `v12` | `connect` (and listening on it), `balances`, `positions`, `inventory` |
| `v8` | `requests`, `quotes`, `quote-status`, `trades`, `pools`, `taker-requests`, `request-quotes` |
| top level | `trades`, `version` |

`v12 request` and `turbo request` are not signed either, so a keyless client
can still open an auction; it just cannot confirm one.

Each SDK declares the oldest CLI it works with, and warns (or fails, under
`strict_version`) when the binary it finds is older. Release the CLI before the
SDK that requires it.

## Local development

```sh
make dev-bin     # build the CLI from source into every SDK package
make build       # build all five packages
make test-py     # python test suite
make test-rs     # rust test suite
make test-cpp    # c++ test suite
make help        # everything else
```

`make dev-bin` puts a locally built binary at `packages/ts/rysk`,
`packages/py/rysk`, `packages/rs/rysk` and `packages/cpp/rysk` — the paths each SDK's
integration tests already look in — so they exercise your working
tree, not a published release. Every SDK's integration tests skip themselves
when that binary is absent.

## Releasing

Versions are independent per package, and every release is manual: nothing
publishes on a merge.

1. **Bump** the version in the package's manifest, in a PR. `version-check.yaml`
   fails a PR that changes an SDK without bumping it.
2. **Release the CLI first** if the SDK needs a newer one — run *Release CLI*
   with a version (e.g. `4.0.0`). It cross-compiles linux and darwin on both
   architectures and publishes a `cli-v4.0.0` release with the binaries attached.
3. **Run the SDK's release workflow.** It builds from `main`, refuses to
   republish a version that is already tagged, checks that a CLI release exists
   satisfying that SDK's minimum, then tags, releases and publishes.

To do 2 and 3 in one go, tick *release_sdks* when running *Release CLI*. Once
the CLI release exists, it starts the release workflow of every SDK whose
manifest version is not tagged yet, and skips the rest.

## Publishing credentials

npm, PyPI and crates.io publish over OIDC trusted publishing — there is no long lived token
in the repo. Each registry's trusted publisher must name this repository and the
workflow file that publishes it:

| Registry | Workflow | Environment |
| --- | --- | --- |
| PyPI | `py-release.yaml` | `pypi` |
| npm | `ts-release.yaml` | none |
| crates.io | `rs-release.yaml` | `crates-io` |

crates.io only takes a trusted publisher for a crate that already exists, so the
first `ryskv12` release uses an api token: put it in a `CARGO_REGISTRY_TOKEN`
secret on the `crates-io` environment and run the workflow. Then add the trusted
publisher and delete the secret. The C++ SDK publishes nothing: its
workflow only tags `cpp-vX.Y.Z` for FetchContent or a submodule to pin.

The environment is part of the OIDC claim, so a publisher configured with the
wrong one — or with none where the job declares one — is rejected.
