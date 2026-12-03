import asyncio
import json

import pytest

from ryskV12.client import Env, Rysk, _parse_version
from ryskV12.models import (
    ErrorData,
    JSONRPCResponse,
    Leg,
    Quote,
    Request,
    RequestV2,
    Trade,
    Transfer,
    TypedDataDomain,
    is_error_data,
    is_json_rpc_response,
    is_quote,
    is_quote_notification,
    is_request,
    is_transfer,
)
from ryskV12.nonce import NonceCounter

MAKER = "0x1000000000000000000000000000000000000001"
HANDLER = "0x2000000000000000000000000000000000000002"
ASSET = "0x98d56648c9b7f3cb49531f4135115b5000ab1733"


@pytest.fixture
def sdk():
    """A SDK whose constructor does not shell out to a CLI that may not exist."""
    instance = Rysk.__new__(Rysk)
    instance._env = Env.TESTNET
    instance._cli_path = "./rysk"
    instance._private_key = "test-key"
    instance._strict_version = False
    return instance


def quote(**overrides) -> Quote:
    fields = dict(
        assetAddress=ASSET,
        chainId=84532,
        expiry=1767225600,
        isPut=True,
        isTakerBuy=False,
        maker=MAKER,
        nonce="42",
        price="1250000000000000000",
        quantity="1000000000000000000",
        strike="300000000000",
        validUntil=1767139500,
        usd=ASSET,
        collateralAsset=ASSET,
    )
    fields.update(overrides)
    return Quote(**fields)


def flag_value(args, flag):
    return args[args.index(flag) + 1]


def test_approve_leaves_the_asset_to_the_cli_unless_one_is_given(sdk):
    fallback = sdk.approve_args(84532, "1", "https://rpc")
    assert "--asset" not in fallback

    explicit = sdk.approve_args(84532, "1", "https://rpc", ASSET)
    assert flag_value(explicit, "--asset") == ASSET


def test_approve_can_be_told_to_approve_any_erc20(sdk):
    other = "0x1111111111111111111111111111111111111111"
    args = sdk.approve_args(84532, "1", "https://rpc", other)
    assert flag_value(args, "--asset") == other
    assert flag_value(args, "--amount") == "1"


def test_no_arg_builder_carries_the_private_key(sdk):
    transfer = Transfer(
        user=MAKER, amount="1", asset=ASSET, chain_id=84532, is_deposit=True, nonce="1"
    )

    builders = [
        sdk.connect_args("maker"),
        sdk.approve_args(84532, "1", "https://rpc"),
        sdk.balances_args(MAKER),
        sdk.positions_args(MAKER),
        sdk.transfer_args(transfer),
        sdk.quote_args("rfq", quote()),
        sdk.v8_requests_args(MAKER),
        sdk.v8_quotes_args(MAKER),
        sdk.v8_quote_status_args("id"),
        sdk.v8_quote_batch_args("batch.json"),
        sdk.v8_cancel_args("id", 84532, "43"),
        sdk.v8_pools_args(),
        sdk.v8_request_args("requests.json", 84532, "43"),
        sdk.v8_taker_requests_args(MAKER),
        sdk.v8_request_quotes_args("id"),
        sdk.v8_cancel_request_args("id", 84532, "43"),
        sdk.v8_execute_args("id", "43"),
        sdk.will_redeem_args(84532, MAKER, ASSET, True, "1"),
        sdk.self_redeem_args(84532, "1"),
    ]

    for args in builders:
        assert "--private_key" not in args, args[:2]
        assert "test-key" not in args, args[:2]


def test_connect(sdk):
    assert sdk.connect_args("maker") == [
        "v12", "connect",
        "--url",
        "wss://rip-testnet.rysk.finance/maker",
    ]


def test_send_writes_one_json_line_per_command():
    """cat stands in for connect: whatever send writes comes straight back."""
    sdk = Rysk(Env.TESTNET, "test-key", cli_path="cat")
    args = sdk.balances_args(MAKER)

    proc = sdk.execute([])
    sdk.send(proc, args)
    assert json.loads(proc.stdout.readline()) == args
    proc.terminate()

    async def via_async():
        lines = []
        proc = await sdk.execute_async([], lines.append)
        sdk.send(proc, args)
        proc.stdin.close()
        await asyncio.gather(*sdk._readers)  # the reader ends at eof
        return lines

    assert [json.loads(line) for line in asyncio.run(via_async())] == [args]


def test_quote_passes_terms_and_flags(sdk):
    args = sdk.quote_args("rfq-1", quote(isTakerBuy=True))

    assert flag_value(args, "--rfq_id") == "rfq-1"
    assert flag_value(args, "--asset") == ASSET
    assert flag_value(args, "--collateral") == ASSET
    assert flag_value(args, "--valid_until") == "1767139500"
    assert "--is_put" in args
    assert "--is_taker_buy" in args

    call = sdk.quote_args("rfq-1", quote(isPut=False, isTakerBuy=False))
    assert "--is_put" not in call
    assert "--is_taker_buy" not in call


def test_quote_sends_premium_asset_only_when_set(sdk):
    with_asset = sdk.quote_args("rfq", quote(premiumAsset=HANDLER))
    assert flag_value(with_asset, "--premium_asset") == HANDLER
    assert "--premium_asset" not in sdk.quote_args("rfq", quote())


def test_premium_url_is_this_envs_unless_given(sdk):
    assert flag_value(sdk.v8_requests_args(MAKER), "--url") == "https://insti-testnet.rysk.finance"
    args = sdk.v8_requests_args(MAKER, "http://localhost:8080")
    assert flag_value(args, "--url") == "http://localhost:8080"


def test_premium_taker_builders(sdk):
    url = "http://localhost:8080"
    env_url = ["--url", "https://insti-testnet.rysk.finance"]
    assert sdk.v8_pools_args() == ["v8", "pools", *env_url]
    assert sdk.v8_request_args("-", 84532, "43", url) == [
        "v8", "request", "--batch", "-", "--chain_id", "84532", "--nonce", "43", "--url", url,
    ]
    assert sdk.v8_taker_requests_args(MAKER) == ["v8", "taker-requests", "--taker", MAKER, *env_url]
    assert sdk.v8_request_quotes_args("r1") == ["v8", "request-quotes", "--id", "r1", *env_url]
    assert sdk.v8_cancel_request_args("r1", 84532, "43") == [
        "v8", "cancel-request", "--id", "r1", "--chain_id", "84532", "--nonce", "43", *env_url,
    ]
    assert sdk.v8_execute_args("q1", "43", url) == [
        "v8", "execute", "--quote_id", "q1", "--nonce", "43", "--url", url,
    ]


@pytest.mark.parametrize(
    "domain, message",
    [
        (None, "missing verifyingContract"),
        (
            TypedDataDomain(verifyingContract=HANDLER, salt="0x01"),
            "salt is not supported",
        ),
        (
            TypedDataDomain(verifyingContract=HANDLER, chainId=8453),
            "does not match the quote's chain 84532",
        ),
    ],
)
def test_premium_rejects_unsignable_domains(sdk, domain, message):
    with pytest.raises(ValueError, match=message):
        sdk.v8_quote_batch([("req", quote(domain=domain))])


def test_premium_accepts_a_matching_hex_chain_id(sdk):
    domain = TypedDataDomain(verifyingContract=HANDLER, chainId="0x14a34")
    assert sdk.v8_quote_batch([("req", quote(domain=domain))])


def test_websocket_quote_needs_a_whole_domain(sdk):
    with pytest.raises(ValueError, match="missing version, verifyingContract"):
        sdk.quote_args("rfq", quote(domain=TypedDataDomain(name="rysk")))


def test_premium_quote_batch_serialises_entries(sdk):
    domain = TypedDataDomain(verifyingContract=HANDLER)
    batch = json.loads(
        sdk.v8_quote_batch(
            [("req-0", quote(domain=domain)), ("req-1", quote(nonce="43", domain=domain))]
        )
    )

    assert len(batch) == 2
    assert batch[0]["requestId"] == "req-0"
    assert batch[1]["nonce"] == "43"
    assert batch[0]["domain"]["verifyingContract"] == HANDLER
    assert batch[0]["assetAddress"] == ASSET


def test_premium_quote_batch_refuses_unsignable_entries(sdk):
    with pytest.raises(ValueError, match="missing verifyingContract"):
        sdk.v8_quote_batch([("req", quote())])


def test_nonce_counter_never_repeats_or_rewinds(tmp_path):
    path = str(tmp_path / "counter")

    first = NonceCounter(path)
    issued = [first.next(), first.next(), first.next()]
    assert len(set(issued)) == len(issued), "handed out a nonce twice"
    assert all(nonce.isdigit() for nonce in issued)
    assert issued == sorted(issued, key=int), "nonces have to climb"

    # a restart continues from the file, not from zero
    assert int(NonceCounter(path).next()) > int(issued[-1])

    # a stored counter ahead of the clock still wins
    with open(path, "w") as f:
        f.write("99999999999999")
    assert NonceCounter(path).next() == "100000000000000"

    # and a corrupt file falls back to the clock rather than throwing
    with open(path, "w") as f:
        f.write("not a number")
    assert int(NonceCounter(path).next()) > 0


@pytest.mark.parametrize(
    "raw, expected",
    [
        ("3.2.0", (3, 2, 0)),
        ("v3.2.1", (3, 2, 1)),
        ("3.10.0", (3, 10, 0)),
        ("10.0.0", (10, 0, 0)),
        ("3.2.0-rc1", (3, 2, 0)),
        ("dev", None),
        ("", None),
    ],
)
def test_version_parsing(raw, expected):
    assert _parse_version(raw) == expected


def test_version_comparison_uses_every_component():
    # the old check compared the first character, so 10.x read as older than 3.x
    assert _parse_version("10.0.0") > _parse_version("3.2.0")
    assert _parse_version("3.10.0") > _parse_version("3.9.9")
    assert _parse_version("3.1.9") < _parse_version("3.2.0")


def test_predicates_accept_websocket_and_premium_requests():
    websocket = {
        "asset": ASSET,
        "assetName": "ETH",
        "chainId": 84532,
        "expiry": 1767225600,
        "isPut": False,
        "quantity": "1",
        "strike": "1",
        "taker": MAKER,
        "usd": ASSET,
        "collateralAsset": ASSET,
    }
    premium = {
        "id": "b7c2",
        "asset": ASSET,
        "chainId": 84532,
        "expiry": 1767225600,
        "isPut": False,
        "isTakerBuy": False,
        "quantity": "1",
        "strike": "1",
        "taker": MAKER,
        "usd": ASSET,
        "collateralAsset": ASSET,
        "validUntil": 1787740878814,
        "makers": [],
        "premiumAsset": ASSET,
        "isPremium": True,
        "createdAt": 1787740279,
        "typeDataDomain": {
            "name": "PremiumOptionHandler",
            "version": "1",
            "chainId": "0x14a34",
            "verifyingContract": HANDLER,
        },
    }

    assert is_request(websocket)
    assert is_request(premium)
    assert not is_request({**premium, "chainId": "84532"})
    assert not is_request({**premium, "isPremium": "yes"})
    assert not is_request(None)

    parsed = Request.from_json(json.dumps(premium))
    assert parsed.id == "b7c2"
    assert parsed.makers == []
    assert parsed.typeDataDomain.verifyingContract == HANDLER
    assert parsed.assetName is None

    # an older server's payload still parses, with the premium fields unset
    older = Request.from_json(json.dumps(websocket))
    assert older.id is None
    assert older.typeDataDomain is None


def test_remaining_predicates():
    signed = {**json.loads(json.dumps(quote().__dict__)), "signature": "0x00"}
    assert is_quote(signed)
    assert not is_quote({k: v for k, v in signed.items() if k != "signature"})
    assert is_transfer(
        {
            "user": MAKER,
            "amount": "1",
            "asset": ASSET,
            "chainId": 1,
            "isDeposit": True,
            "nonce": "1",
        }
    )
    assert is_json_rpc_response({"jsonrpc": "2.0", "id": "1", "result": {}})
    assert not is_json_rpc_response({"jsonrpc": "2.0", "id": 1, "result": {}})
    assert is_error_data({"code": -32000, "message": "nope"})
    assert not is_error_data({"code": "-32000", "message": "nope"})
    assert not is_error_data({"code": -32000})
    assert is_quote_notification(
        {"rfqId": "1", "assetAddress": ASSET, "chainId": 84532, "newBest": "1", "yours": "1"}
    )


def test_a_failed_call_is_still_a_response():
    """The cli sends error and omits result entirely, so a guard that insists on
    a well formed result drops every error it reports."""
    failed = {"jsonrpc": "2.0", "id": "1", "error": {"code": -32000, "message": "nope"}}
    assert is_json_rpc_response(failed)

    # neither half is not a response either way
    assert not is_json_rpc_response({"jsonrpc": "2.0", "id": "1"})
    # a malformed error cannot stand in for a result
    assert not is_json_rpc_response(
        {"jsonrpc": "2.0", "id": "1", "error": {"message": "no code"}}
    )


def test_error_survives_from_json():
    res = JSONRPCResponse.from_json(
        json.dumps(
            {
                "jsonrpc": "2.0",
                "id": "7",
                "error": {"code": -32000, "message": "nope", "data": {"why": "late"}},
            }
        )
    )
    assert res.result is None
    assert res.error == ErrorData(code=-32000, message="nope", data={"why": "late"})


def test_a_successful_call_has_no_error():
    res = JSONRPCResponse.from_json(
        json.dumps({"jsonrpc": "2.0", "id": "7", "result": {"ok": True}})
    )
    assert res.error is None
    assert res.result == {"ok": True}


def test_will_redeem_and_self_redeem(sdk):
    assert sdk.will_redeem_args(84532, MAKER, ASSET, True, "7") == [
        "v12", "will_redeem", "--chain_id", "84532", "--account", MAKER, "--otoken", ASSET, "--nonce", "7", "--will_redeem",
    ]
    assert "--will_redeem" not in sdk.will_redeem_args(84532, MAKER, ASSET, False, "7")
    assert sdk.self_redeem_args(84532, "8") == [
        "v12", "self-redeem", "--url", "https://rip-testnet.rysk.finance", "--chain_id", "84532", "--nonce", "8",
    ]
    assert sdk.self_redeem_args(84532, "8", 1767225600, [ASSET, MAKER], "http://x")[3:] == [
        "http://x", "--chain_id", "84532", "--nonce", "8", "--expiry", "1767225600", "--exclude_assets", f"{ASSET},{MAKER}",
    ]


def test_premium_trades_filters_only_when_given(sdk):
    assert sdk.v8_trades_args(MAKER) == ["v8", "trades", "--account", MAKER, "--url", "https://insti-testnet.rysk.finance"]
    assert sdk.v8_trades_args(MAKER, 84532, "0x6e37fb1f933f53f389a072277d7f942593a760dd", "http://x") == [
        "v8", "trades", "--account", MAKER, "--chain_id", "84532", "--pool", "0x6e37fb1f933f53f389a072277d7f942593a760dd", "--url", "http://x",
    ]


LEGS = [
    Leg(strike="300000000000", isPut=True, isTakerBuy=False, collateralAsset=ASSET),
    Leg(strike="280000000000", isPut=True, isTakerBuy=True, collateralAsset=ASSET),
]


def request_v2(**overrides) -> RequestV2:
    fields = dict(
        chainId=84532,
        underlyingAsset=HANDLER,
        strikeAsset=ASSET,
        expiry=1767225600,
        quantity="1000000000000000000",
        taker=MAKER,
        legs=LEGS,
    )
    fields.update(overrides)
    return RequestV2(**fields)


def test_turbo_request_spells_the_cli_flags_and_carries_the_legs_as_json(sdk):
    args = sdk.turbo_request_args(request_v2())
    assert args[:2] == ["turbo", "request"]
    assert flag_value(args, "--underlying") == HANDLER
    assert flag_value(args, "--strike_asset") == ASSET
    # an unset collateralAmount is left for the server, not sent as null
    assert json.loads(flag_value(args, "--legs")) == [
        {"strike": "300000000000", "isPut": True, "isTakerBuy": False, "collateralAsset": ASSET},
        {"strike": "280000000000", "isPut": True, "isTakerBuy": True, "collateralAsset": ASSET},
    ]
    assert "--taker_pays" not in args
    assert "--taker_pays" in sdk.turbo_request_args(request_v2(takerPays=True))


def test_turbo_quote_and_confirm_pass_json_through(sdk):
    rfq = {"chainId": 84532, "legs": []}
    from_dict = sdk.turbo_quote_args("rfq-1", rfq, MAKER, "1", "42", 1767139500)
    assert from_dict == sdk.turbo_quote_args("rfq-1", json.dumps(rfq), MAKER, "1", "42", 1767139500)
    assert from_dict[:4] == ["turbo", "quote", "--rfq_id", "rfq-1"]
    assert flag_value(from_dict, "--valid_until") == "1767139500"

    confirm = sdk.turbo_confirm_args({"signature": "0x1"}, "7")
    assert confirm == ["turbo", "confirm", "--quote", '{"signature": "0x1"}', "--nonce", "7"]
    assert flag_value(sdk.turbo_confirm_args("{}", "7", "http://api"), "--api_url") == "http://api"

    for args in (from_dict, confirm, sdk.turbo_request_args(request_v2())):
        assert "test-key" not in args
        assert "" not in args


def test_trades_follows_this_envs_feeds_and_filters_by_account_only_when_asked(sdk):
    assert sdk.trades_args() == [
        "trades",
        "--v12_url",
        "wss://rip-testnet.rysk.finance/trades",
        "--v8_url",
        "wss://insti-testnet.rysk.finance/api/ws",
    ]
    sdk._env = Env.LOCAL
    assert flag_value(sdk.trades_args(), "--v8_url") == "ws://localhost/api/ws"
    assert flag_value(sdk.trades_args([MAKER, HANDLER]), "--accounts") == f"{MAKER},{HANDLER}"


def test_a_trade_line_parses():
    trade = Trade.from_json('{"source":"v8","chainId":1,"txHash":"0xa","timestamp":1767000000,"buyer":"0xb","priceE18":""}')
    assert (trade.source, trade.chainId, trade.timestamp, trade.buyer, trade.priceE18, trade.seller) == (
        "v8", 1, 1767000000, "0xb", "", None
    )


def test_without_a_key_the_cli_sees_a_blank_one_never_this_process(monkeypatch):
    monkeypatch.setenv("RYSK_PRIVATE_KEY", "leaked")
    monkeypatch.setattr(Rysk, "_sdk_version_check", lambda self: None)
    read_only = Rysk(Env.TESTNET, cli_path="/usr/bin/env")
    out, _ = read_only.execute().communicate()
    assert "RYSK_PRIVATE_KEY=" in out.splitlines()
