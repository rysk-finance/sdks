package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Digests from cc's chain.CreateQuoteV2Message and CreateConfirmationV2Message
// (feat/strategies_v2) over the fixture below.
const (
	serverQuoteV2Digest        = "6e5c8b9495bfa6002dd08cb014d4e064f8be2e243c7a780f731bbf0ded1287a1"
	serverConfirmationV2Digest = "a7eed0fdc762de702cd45eaaad7724c1c7b54b73ccf402a2b40d1b752e889366"
	v2TestKey                  = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
	usdc                       = "0x98d56648c9b7f3cb49531f4135115b5000ab1733"
)

const testRFQ = `{"chainId":84532,"kind":2,"underlyingAsset":"0x1000000000000000000000000000000000000003",
"strikeAsset":"` + usdc + `","expiry":1767225600,"quantity":"1000000000000000000","taker":"0x1000000000000000000000000000000000000002",
"takerPays":false,"auctionDeadline":1767100002000,"isPremium":false,"isEIP1271":false,"legs":[
{"strike":"280000000000","isPut":true,"isTakerBuy":true,"collateralAsset":"` + usdc + `","collateralAmount":"0"},
{"strike":"300000000000","isPut":true,"isTakerBuy":false,"collateralAsset":"` + usdc + `","collateralAmount":"200000000"}]}`

// assertSignedBy fails unless sig is the test key's signature over digest.
func assertSignedBy(t *testing.T, digest, sig string) {
	t.Helper()
	raw := common.FromHex(sig)
	raw[64] -= 27
	pub, err := crypto.SigToPub(common.FromHex(digest), raw)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := crypto.HexToECDSA(v2TestKey)
	if got, want := crypto.PubkeyToAddress(*pub), crypto.PubkeyToAddress(key.PublicKey); got != want {
		t.Fatalf("signature does not match the server digest: recovered %s, want %s", got, want)
	}
}

func TestV2QuoteMatchesServerDigest(t *testing.T) {
	var req JsonRPCRequest
	original := send
	send = func(payload any) error { req = payload.(JsonRPCRequest); return nil }
	t.Cleanup(func() { send = original })

	err := app.Run(context.Background(), []string{"turbo", "quote",
		"--rfq_id", "rfq-1", "--rfq", testRFQ,
		"--maker", "0x1000000000000000000000000000000000000001",
		"--price", "15000000000000000000", "--nonce", "42", "--valid_until", "1767100030",
		"--private_key", v2TestKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	q := req.Params.(QuoteV2)
	if req.ID != "rfq-1" || q.PremiumAsset != usdc || len(q.Legs) != 2 {
		t.Fatalf("unexpected quote %+v", req)
	}
	assertSignedBy(t, serverQuoteV2Digest, q.Signature)
}

func TestV2ConfirmationMatchesServerDigest(t *testing.T) {
	q := QuoteV2{
		Kind: 2, Maker: "0x1000000000000000000000000000000000000001",
		UnderlyingAsset: "0x1000000000000000000000000000000000000003", ChainID: 84532,
		StrikeAsset: usdc, PremiumAsset: usdc, Nonce: "42", Price: "15000000000000000000",
		Quantity: "1000000000000000000", Expiry: 1767225600, ValidUntil: 1767100030,
		Legs: []Leg{
			{Strike: "280000000000", IsPut: true, IsTakerBuy: true, CollateralAsset: usdc, CollateralAmount: "0"},
			{Strike: "300000000000", IsPut: true, CollateralAsset: usdc, CollateralAmount: "200000000"},
		},
		Signature: "0x" + fmt.Sprintf("%0130x", 1),
	}
	conf, err := newConfirmationV2(q, "0x1000000000000000000000000000000000000002", "7")
	if err != nil {
		t.Fatal(err)
	}
	if conf.Strike != "300000000000" || !conf.IsPut || conf.CollateralAsset != usdc {
		t.Fatalf("flat columns are not the sold leg: %+v", conf)
	}
	conf.GasFee = "1000"
	sig, err := signConfirmationV2(conf, v2TestKey)
	if err != nil {
		t.Fatal(err)
	}
	assertSignedBy(t, serverConfirmationV2Digest, sig)
}

func TestTurboCommandID(t *testing.T) {
	for args, want := range map[string][]string{
		"rfq-1":   {"turbo", "quote", "--rfq_id", "rfq-1"},
		"request": {"turbo", "request"},
		"turbo":   {"turbo"},
	} {
		if got := commandID(want); got != args {
			t.Errorf("commandID(%v) = %q, want %q", want, got, args)
		}
	}
}
