package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// Strategy RFQs (turbo): multi-leg requests over the same taker and maker
// websockets, on the same method names as v12. See cc docs/strategies-v2-api.md.

var turboAction = &Command{
	Name:        "turbo",
	Usage:       "strategy rfqs: multi-leg request, quote and confirm",
	Subcommands: []*Command{turboRequestAction, turboQuoteAction, turboConfirmAction},
}

// Leg is one option of a strategy. The server sets CollateralAmount and the leg
// order; quotes and confirmations sign the legs exactly as the rfq carried them.
type Leg struct {
	Strike           string `json:"strike"`
	IsPut            bool   `json:"isPut"`
	IsTakerBuy       bool   `json:"isTakerBuy"`
	CollateralAsset  string `json:"collateralAsset"`
	CollateralAmount string `json:"collateralAmount,omitempty"`
}

type RequestV2 struct {
	ChainID         int    `json:"chainId"`
	UnderlyingAsset string `json:"underlyingAsset"`
	StrikeAsset     string `json:"strikeAsset"`
	Expiry          int64  `json:"expiry"`
	Quantity        string `json:"quantity"`
	Taker           string `json:"taker"`
	TakerPays       bool   `json:"takerPays"`
	Legs            []Leg  `json:"legs"`
}

// QuoteV2 field names match the rfq broadcast's, so an rfq decodes straight
// into one.
type QuoteV2 struct {
	Kind            uint8   `json:"kind"`
	Maker           string  `json:"maker"`
	UnderlyingAsset string  `json:"underlyingAsset"`
	ChainID         int     `json:"chainId"`
	StrikeAsset     string  `json:"strikeAsset"`
	PremiumAsset    string  `json:"premiumAsset"`
	Nonce           string  `json:"nonce"`
	Price           string  `json:"price"`
	TakerPays       bool    `json:"takerPays"`
	Quantity        string  `json:"quantity"`
	Expiry          int64   `json:"expiry"`
	ValidUntil      int64   `json:"validUntil"`
	Legs            []Leg   `json:"legs"`
	Signature       string  `json:"signature"`
	APY             float64 `json:"apy,omitempty"`
}

// ConfirmationV2 is the row the taker endpoint takes. Strike, IsPut, IsTakerBuy
// and CollateralAsset describe the taker's sold leg; they, ValidUntil and
// QuoteValidUntil travel unsigned.
type ConfirmationV2 struct {
	Kind            uint8  `json:"kind"`
	Maker           string `json:"maker"`
	UnderlyingAsset string `json:"underlyingAsset"`
	ChainID         int    `json:"chainId"`
	StrikeAsset     string `json:"strikeAsset"`
	PremiumAsset    string `json:"premiumAsset"`
	QuoteNonce      string `json:"quoteNonce"`
	Price           string `json:"price"`
	TakerPays       bool   `json:"takerPays"`
	Quantity        string `json:"quantity"`
	Expiry          int64  `json:"expiry"`
	QuoteValidUntil int64  `json:"quoteValidUntil"`
	Legs            []Leg  `json:"legs"`
	QuoteSignature  string `json:"quoteSignature"`
	Taker           string `json:"taker"`
	Nonce           string `json:"nonce"`
	GasFee          string `json:"gasFee"`
	Strike          string `json:"strike"`
	IsPut           bool   `json:"isPut"`
	IsTakerBuy      bool   `json:"isTakerBuy"`
	CollateralAsset string `json:"collateralAsset"`
	ValidUntil      int64  `json:"validUntil"`
	Signature       string `json:"signature,omitempty"`
}

var turboRequestAction = &Command{
	Name:  "request",
	Usage: "open a strategy rfq; the answer is the auction's winning quote",
	Flags: []Flag{
		&IntFlag{Name: "chain_id", Required: true},
		&StringFlag{Name: "underlying", Required: true, Usage: "underlying asset address"},
		&StringFlag{Name: "strike_asset", Required: true, Usage: "strike asset address"},
		&Int64Flag{Name: "expiry", Required: true, Usage: "a listed expiry, unix seconds, shared by every leg"},
		&StringFlag{Name: "quantity", Required: true, Usage: "strategy units (1e18)"},
		&StringFlag{Name: "taker", Required: true, Usage: "taker address, the one that will confirm"},
		&StringFlag{Name: "legs", Required: true, Usage: `json array of {"strike","isPut","isTakerBuy","collateralAsset"}, strikes 1e8`},
		&BoolFlag{Name: "taker_pays", Usage: "present for a debit spread"},
	},
	Action: func(c *Context) error {
		r := RequestV2{
			ChainID:         c.Int("chain_id"),
			UnderlyingAsset: c.String("underlying"),
			StrikeAsset:     c.String("strike_asset"),
			Expiry:          c.Int64("expiry"),
			Quantity:        c.String("quantity"),
			Taker:           c.String("taker"),
			TakerPays:       c.Bool("taker_pays"),
		}
		if err := json.Unmarshal([]byte(c.String("legs")), &r.Legs); err != nil {
			return fmt.Errorf("invalid legs: %w", err)
		}
		if len(r.Legs) == 0 {
			return errors.New("invalid legs: want at least one")
		}
		addresses := map[string]string{"underlying": r.UnderlyingAsset, "strike_asset": r.StrikeAsset, "taker": r.Taker}
		for i, leg := range r.Legs {
			addresses[fmt.Sprintf("legs[%d].collateralAsset", i)] = leg.CollateralAsset
		}
		for name, address := range addresses {
			if !common.IsHexAddress(address) {
				return fmt.Errorf("invalid %s %q", name, address)
			}
		}
		return send(JsonRPCRequest{JsonRPC: "2.0", ID: "request", Method: "request", Params: r})
	},
}

var turboQuoteAction = &Command{
	Name:  "quote",
	Usage: "bid on a strategy rfq",
	Flags: []Flag{
		&StringFlag{Name: "rfq_id", Required: true, Usage: "the rfq id to respond to"},
		&StringFlag{Name: "rfq", Required: true, Usage: "the rfq broadcast's result, as json; its legs are signed verbatim"},
		&StringFlag{Name: "maker", Required: true},
		&StringFlag{Name: "price", Required: true, Usage: "premium per strategy unit (1e18), > 0"},
		&Uint64Flag{Name: "nonce", Required: true},
		&Int64Flag{Name: "valid_until", Required: true, Usage: "unix seconds"},
		&StringFlag{Name: "private_key", Required: true, Usage: "private key to sign messages with", EnvVars: []string{"RYSK_PRIVATE_KEY"}},
	},
	Action: quoteV2,
}

func quoteV2(c *Context) error {
	var q QuoteV2
	if err := json.Unmarshal([]byte(c.String("rfq")), &q); err != nil {
		return fmt.Errorf("invalid rfq: %w", err)
	}
	if len(q.Legs) == 0 {
		return errors.New("invalid rfq: it has no legs, pass the rfq broadcast's result as it came")
	}
	q.Maker = c.String("maker")
	q.Price = c.String("price")
	q.Nonce = strconv.FormatUint(c.Uint64("nonce"), 10)
	q.ValidUntil = c.Int64("valid_until")
	q.PremiumAsset = q.StrikeAsset
	// the rfq may carry an apy of its own; it is not signed
	q.APY = 0

	hash, _, err := hashMessage(q, createEIP712Domain(int64(q.ChainID)), "QuoteV2", "signature")
	if err != nil {
		return err
	}
	if q.Signature, err = Sign(hash, c.String("private_key")); err != nil {
		return err
	}
	return send(JsonRPCRequest{JsonRPC: "2.0", ID: c.String("rfq_id"), Method: "quote", Params: q})
}

var turboConfirmAction = &Command{
	Name:  "confirm",
	Usage: "take the quote a strategy rfq won",
	Flags: []Flag{
		&StringFlag{Name: "quote", Required: true, Usage: "the winning quote, as json, exactly as the request's answer carried it"},
		&Uint64Flag{Name: "nonce", Required: true, Usage: "unused confirmation nonce for this taker"},
		&StringFlag{Name: "private_key", Required: true, Usage: "private key of the request's taker", EnvVars: []string{"RYSK_PRIVATE_KEY"}},
		&StringFlag{Name: "api_url", Usage: "http base of the api, for the gas fee; defaults to the connect's host"},
	},
	Action: confirmV2,
}

func confirmV2(c *Context) error {
	var q QuoteV2
	if err := json.Unmarshal([]byte(c.String("quote")), &q); err != nil {
		return fmt.Errorf("invalid quote: %w", err)
	}
	if q.Signature == "" {
		return errors.New("invalid quote: it has no signature, pass the request's answer as it came")
	}
	privateKey := c.String("private_key")
	taker, err := newAccountFromPrivateKey(privateKey)
	if err != nil {
		return err
	}
	api, err := takerAPIURL(c.String("api_url"))
	if err != nil {
		return err
	}
	conf, err := newConfirmationV2(q, strings.ToLower(taker.Public.Hex()), strconv.FormatUint(c.Uint64("nonce"), 10))
	if err != nil {
		return err
	}
	// the gas fee is signed, and the api refuses one below its own estimate
	if conf.GasFee, err = gasFee(api, conf); err != nil {
		return err
	}
	if conf.Signature, err = signConfirmationV2(conf, privateKey); err != nil {
		return err
	}
	return send(JsonRPCRequest{JsonRPC: "2.0", ID: "confirm", Method: "confirm", Params: conf})
}

func newConfirmationV2(q QuoteV2, taker, nonce string) (ConfirmationV2, error) {
	conf := ConfirmationV2{
		Kind:            q.Kind,
		Maker:           q.Maker,
		UnderlyingAsset: q.UnderlyingAsset,
		ChainID:         q.ChainID,
		StrikeAsset:     q.StrikeAsset,
		PremiumAsset:    q.PremiumAsset,
		QuoteNonce:      q.Nonce,
		Price:           q.Price,
		TakerPays:       q.TakerPays,
		Quantity:        q.Quantity,
		Expiry:          q.Expiry,
		QuoteValidUntil: q.ValidUntil,
		Legs:            q.Legs,
		QuoteSignature:  q.Signature,
		Taker:           taker,
		Nonce:           nonce,
		// the api turns a confirmation down once its validUntil has passed; the
		// quote's own validUntil bounds it anyway
		ValidUntil: time.Now().Add(time.Minute).Unix(),
	}
	// every launch kind has exactly one leg the taker sells
	for _, leg := range q.Legs {
		if !leg.IsTakerBuy {
			conf.Strike, conf.IsPut, conf.CollateralAsset = leg.Strike, leg.IsPut, leg.CollateralAsset
			return conf, nil
		}
	}
	return conf, errors.New("invalid quote: no leg the taker sells")
}

func signConfirmationV2(conf ConfirmationV2, privateKey string) (string, error) {
	data, err := json.Marshal(conf)
	if err != nil {
		return "", err
	}
	var message map[string]any
	if err := json.Unmarshal(data, &message); err != nil {
		return "", err
	}
	message["validUntil"] = message["quoteValidUntil"]
	for _, unsigned := range []string{"quoteValidUntil", "strike", "isPut", "isTakerBuy", "collateralAsset", "signature"} {
		delete(message, unsigned)
	}
	hash, err := EncodeTypedData(createEIP712TypedData(createEIP712Domain(int64(conf.ChainID)), "ConfirmationV2", message))
	if err != nil {
		return "", err
	}
	return Sign(hash.Bytes(), privateKey)
}
