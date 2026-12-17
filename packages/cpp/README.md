# rysk (C++)

C++ sdk to interact with [Rysk v12](https://rysk.finance).

Like the other sdks here, this one does not talk to the api itself. It builds
argument lists for the `rysk` cli and spawns it, so the cli keeps ownership
of the signing key, the websocket and the eip712 signing, and every sdk agrees
on flags by construction.

C++17, posix, and **no third party dependencies** — not even for json or tests.

Integration guides: [V12 websocket auction](docs/v12.md) · [Premium RFQ](docs/premium.md).

## Building

```sh
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build
ctest --test-dir build --output-on-failure
```

As a subproject:

```cmake
add_subdirectory(sdks/packages/cpp)
target_link_libraries(your_app PRIVATE rysk::rysk)
```

`RYSK_BUILD_TESTS` defaults on for a top level build and off as a subproject.

Coming from `cpp-v5.3.0`:

- The target, headers and namespace were named `ryskv12`. Link `rysk::rysk`, include
  `rysk/...` and use `namespace rysk`.
- Every `premium_*` method is now `v8_*`: `premium_quote_batch` is `v8_quote_batch`.
- The cli is `./rysk` by default, not `./ryskV12`, and a cli older than 5.4.0 will not work.

The cli binary is not bundled. Download it from
[releases](https://github.com/rysk-finance/sdks/releases) into your working
directory as `rysk`, or call `setup()` once at startup.

## Quoting

```cpp
#include "rysk/client.hpp"
#include "rysk/nonce.hpp"

using namespace rysk;

Rysk::Options options;
options.cli_path = "./rysk";
options.strict_version = true;  // throw rather than warn on an old cli
Rysk sdk(Env::Testnet, private_key, options);
// an empty key: read only, see "Read only" in the repo README
Rysk watcher(Env::Testnet, "", options);
// the premium api is the env's (Env::Testnet: https://insti-testnet.rysk.finance)

NonceCounter nonces;

Quote quote;
quote.asset_address = request.asset;
quote.chain_id      = request.chain_id;
quote.expiry        = request.expiry;
quote.is_put        = request.is_put;
quote.is_taker_buy  = request.is_taker_buy.value_or(false);
quote.maker         = maker;
quote.nonce         = nonces.next();
quote.price         = "1250000000000000000";
quote.quantity      = request.quantity;
quote.strike        = request.strike;
quote.valid_until   = now_seconds + 300;
quote.usd           = request.usd;
quote.collateral_asset = request.collateral_asset;
quote.domain        = request.type_data_domain;

// one quote or a whole strip, in one api call
std::ofstream("batch.json") << sdk.v8_quote_batch({{request_id, quote}});
Output result = sdk.run(sdk.v8_quote_batch_args("batch.json"));
if (result.exit_code != 0) std::cerr << result.err << "\n";
```

Every `*_args` method is pure: it returns what the cli would be given without
running anything, so the whole surface is testable without a binary. A domain
the cli could not sign throws `rysk::Error` before anything is spawned.

### Taking (premium rfq)

A request's taker is a pool; the sdk's key has to be one of the pool's on chain
rfq signers. A request's `validUntil` is in **milliseconds**; see the cli README
for its fields.

```cpp
sdk.run(sdk.v8_pools_args());
// a json array of requests as the api takes them; answers with no body
sdk.run(sdk.v8_request_args("requests.json", chain_id, nonce_a));
sdk.run(sdk.v8_taker_requests_args(pool));        // the pool's live requests
sdk.run(sdk.v8_request_quotes_args(request_id));  // the quotes on one
sdk.run(sdk.v8_cancel_request_args(request_id, chain_id, nonce_b));
// take a quote: prints the settling transaction's hash
Output taken = sdk.run(sdk.v8_execute_args(quote_id, nonce_c));
```

## Approving and depositing

Leave the asset out and the cli falls back to the chain's strike asset:

```cpp
sdk.run(sdk.approve_args(84532, "1000000", rpc_url));
```

Pass one to approve or deposit any erc20:

```cpp
sdk.run(sdk.approve_args(84532, "1000000", rpc_url, asset));
```

## Connections

`connect` holds a websocket open. `spawn` it, and `send` it the signed commands
(`quote_args`, `transfer_args`, `balances_args`, `positions_args`,
`will_redeem_args`): each one
goes in on the cli's stdin and is signed and sent by that same process, so
nothing new is started per quote. `kill()` disconnects.

`self_redeem_args(chain_id, nonce)` redeems your own expired otokens. It is a
plain http call to this env's api, so `run` it rather than `send` it.

The cli writes one json-rpc message per line. A failed call carries `error`
instead of `result`, so read that first:

```cpp
Process maker = sdk.spawn(sdk.connect_args("maker"));
std::thread maker_reader([&] { maker.read_lines([](const std::string& line) { /* ... */ }); });

Process rfqs = sdk.spawn(sdk.connect_args("rfqs/" + asset));
rfqs.read_lines([&](const std::string& line) {
  auto res = JsonRpcResponse::parse(line);
  if (!res) return;
  if (res->error) {
    std::cerr << "rpc " << res->id << " failed: " << res->error->message << "\n";
    return;
  }
  if (auto request = Request::from_json(*res->result)) {
    maker.send(sdk.quote_args(res->id, build_quote(*request)));
  }
});

maker.kill();
maker_reader.join();
```

`send` is safe from several threads. A command the cli rejects comes back as a
line of its own: a json-rpc error under the id the server would have used. The
connection stays up.

`from_json` returns `nullopt` for a payload of the wrong shape — a missing
required field, or one of the wrong type. That is what the `is_request` style
predicates in the other sdks are for; here the accessors simply refuse to
coerce, so `1` never passes as `"1"`.

## Strategies (turbo)

Multi-leg RFQs (covered calls, cash-secured puts, credit and debit spreads) on the
same sockets. Needs CLI 5.4.0 or newer. `turbo_quote_args` and `turbo_confirm_args` take
the rfq and the winning quote as json, as received, so their legs are signed
verbatim; `turbo_request_args` takes a `RequestV2` of `Leg`s (`taker_pays` on a debit
spread).

```cpp
maker.send(sdk.turbo_quote_args(res->id, res->result->dump(), maker_address, "15000000000000000000", nonce, valid_until));
taker.send(sdk.turbo_request_args(request));
taker.send(sdk.turbo_confirm_args(winning_quote_json, nonce));
```

## Nonces

A nonce is spent once per address, and the api keys them on (address, nonce)
alone, so quotes, cancels and confirmations from one signing key all draw from
the same sequence. `NonceCounter` persists to a file so a restart cannot rewind
into nonces the api has already seen.

## Layout

| Path | What |
| --- | --- |
| `include/rysk/client.hpp` | the arg builders and process spawning |
| `include/rysk/models.hpp` | Request, Quote, Transfer, responses |
| `include/rysk/json.hpp` | the json subset those two need |
| `include/rysk/nonce.hpp` | the file backed nonce counter |
| `tests/harness.hpp` | the test harness, small enough to not be a dependency |

The library embeds `scripts/fetch_latest_release.sh`, generated into the build
directory at configure time, so an installed library needs no repo checkout.

## Development

From the repo root:

```sh
make dev-bin    # builds the cli into every sdk package
make test-cpp   # cmake build + ctest
```

`tests/cli_test.cpp` drives the real binary against a fake api built on posix
sockets. It skips itself when no cli is present.
