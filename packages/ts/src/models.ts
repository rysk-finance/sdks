export type HexString = `0x${string}`;

/**
 * EIP712 domain a quote has to be signed against. `chainId` is whatever the
 * server sent - go marshals it as a hex string - and is always the chain of the
 * request, so the CLI takes it from the quote itself.
 */
export type TypedDataDomain = {
  name?: string;
  version?: string;
  chainId?: string | number;
  verifyingContract?: HexString;
  salt?: string;
};

export type Request = {
  /** server assigned id, on premium rfq requests - the websocket flow carries it on the JSONRPC response instead */
  id?: string;
  asset: HexString;
  /** absent on premium rfq requests */
  assetName?: string;
  chainId: number;
  expiry: number;
  isPut: boolean;
  isTakerBuy?: boolean;
  quantity: string;
  strike: string;
  taker: HexString;
  usd: HexString;
  collateralAsset: HexString;
  /** unix milliseconds, on premium rfq requests */
  validUntil?: number;
  /** empty means the request is open to every maker */
  makers?: Array<HexString>;
  /** unix seconds, set by the server */
  createdAt?: number;
  /** unix milliseconds */
  auctionDeadline?: number;
  isPremium?: boolean;
  premiumAsset?: HexString;
  isEIP1271?: boolean;
  /** present when the request wants its quotes signed against a custom domain */
  typeDataDomain?: TypedDataDomain;
};

export type Quote = {
  assetAddress: HexString;
  chainId: number;
  expiry: number;
  isPut: boolean;
  isTakerBuy: boolean;
  maker: HexString;
  nonce: string;
  price: string;
  quantity: string;
  strike: string;
  validUntil: number;
  usd: HexString;
  collateralAsset: HexString;
  /** asset the premium is paid in; sent with the quote but not signed */
  premiumAsset?: HexString;
  /** domain to sign against, usually the request's `typeDataDomain` */
  domain?: TypedDataDomain;
};

/** One option of a turbo strategy. The server sets `collateralAmount` and the leg order. */
export type Leg = {
  /** 1e8 */
  strike: string;
  isPut: boolean;
  isTakerBuy: boolean;
  collateralAsset: HexString;
  collateralAmount?: string;
};

/** A turbo strategy rfq, as a taker opens it. */
export type RequestV2 = {
  chainId: number;
  underlyingAsset: HexString;
  strikeAsset: HexString;
  /** unix seconds, shared by every leg */
  expiry: number;
  /** strategy units, 1e18 */
  quantity: string;
  taker: HexString;
  /** true exactly on a debit spread */
  takerPays?: boolean;
  legs: Array<Leg>;
};

/**
 * A settled trade, one per stdout line of `tradesArgs`. On chain before it is
 * sent. Strike, quantity and price come in both scales.
 */
export type Trade = {
  /** v12: the websocket auction; v8: the premium rfq */
  source: "v12" | "v8";
  chainId: number;
  txHash: HexString;
  /** unix seconds; tells a late, backlogged trade from a new one */
  timestamp: number;
  /** of the option */
  buyer: HexString;
  seller: HexString;
  underlying: HexString;
  collateral: HexString;
  /** unix seconds */
  expiry: number;
  isPut: boolean;
  strikeE8: string;
  strikeE18: string;
  quantityE8: string;
  quantityE18: string;
  /** premium per option; empty on a v8 trade whose premium asset is unknown */
  priceE8: string;
  priceE18: string;
  /** in premium asset units */
  totalPremium: string;
  /** empty when unknown */
  premiumAsset: HexString | "";
};

export type QuoteNotification = {
  rfqId: string;
  assetAddress: string;
  chainId: number;
  newBest: string;
  yours: string;
};

export type Transfer = {
  user: HexString;
  amount: string;
  asset: HexString;
  chain_id: number;
  is_deposit: boolean;
  nonce: string;
};

/**
 * What the CLI reports instead of a result. Mirrors ErrorData in the CLI's
 * jsonrpc.go; `data` is free form there, so it stays unknown here.
 */
export type ErrorData = {
  code: number;
  message: string;
  data?: unknown;
};

export type JSONRPCResponse = {
  jsonrpc: string;
  id: string;
  /** absent when the call failed - `error` carries the reason instead */
  result?: Record<string, any> | Array<any> | string;
  /** absent when the call succeeded */
  error?: ErrorData;
};

// A field the server may not send at all is only checked when it is there.
function isOptional(value: any, type: "string" | "number" | "boolean" | "object") {
  return value === undefined || value === null || typeof value === type;
}

// Type predicate for Request
export function isRequest(obj: any): obj is Request {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.asset === "string" &&
    typeof obj.chainId === "number" &&
    typeof obj.expiry === "number" &&
    typeof obj.isPut === "boolean" &&
    typeof obj.quantity === "string" &&
    typeof obj.strike === "string" &&
    typeof obj.taker === "string" &&
    typeof obj.usd === "string" &&
    typeof obj.collateralAsset === "string" &&
    isOptional(obj.id, "string") &&
    isOptional(obj.assetName, "string") &&
    isOptional(obj.validUntil, "number") &&
    isOptional(obj.createdAt, "number") &&
    isOptional(obj.isTakerBuy, "boolean") &&
    isOptional(obj.auctionDeadline, "number") &&
    isOptional(obj.isPremium, "boolean") &&
    isOptional(obj.premiumAsset, "string") &&
    isOptional(obj.isEIP1271, "boolean") &&
    isOptional(obj.typeDataDomain, "object")
  );
}

// Type predicate for Quote
export function isQuote(obj: any): obj is Quote {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.assetAddress === "string" &&
    typeof obj.chainId === "number" &&
    typeof obj.expiry === "number" &&
    typeof obj.isPut === "boolean" &&
    typeof obj.isTakerBuy === "boolean" &&
    typeof obj.maker === "string" &&
    typeof obj.nonce === "string" &&
    typeof obj.price === "string" &&
    typeof obj.quantity === "string" &&
    typeof obj.signature === "string" &&
    typeof obj.strike === "string" &&
    typeof obj.validUntil === "number" &&
    typeof obj.usd === "string" &&
    typeof obj.collateralAsset === "string" &&
    isOptional(obj.premiumAsset, "string") &&
    isOptional(obj.domain, "object")
  );
}

// Type predicate for Transfer.
//
// This checks the shape the CLI puts on the socket, not the `Transfer` above:
// the SDK type mirrors the CLI's snake_case *flags* (`--chain_id`,
// `--is_deposit`), while the JSON the CLI marshals is camelCase. See the
// struct tags on Transfer in the CLI's types.go.
export function isTransfer(obj: any): obj is Transfer {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.user === "string" &&
    typeof obj.amount === "string" &&
    typeof obj.asset === "string" &&
    typeof obj.chainId === "number" &&
    typeof obj.isDeposit === "boolean" &&
    typeof obj.nonce === "string"
  );
}

// Type predicate for ErrorData
export function isErrorData(obj: any): obj is ErrorData {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.code === "number" &&
    typeof obj.message === "string"
  );
}

// Type predicate for JSONRPCResponse.
//
// A failed call carries `error` and no `result` at all, so accepting only a
// well formed result would drop every error the CLI reports.
export function isJSONRPCResponse(obj: any): obj is JSONRPCResponse {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.jsonrpc === "string" &&
    typeof obj.id === "string" &&
    (isErrorData(obj.error) ||
      typeof obj.result === "object" ||
      Array.isArray(obj.result) ||
      typeof obj.result === "string")
  );
}

// Type predicate for QuoteNotification
export function isQuoteNotification(obj: any): obj is QuoteNotification {
  return (
    typeof obj === "object" &&
    obj !== null &&
    typeof obj.rfqId === "string" &&
    typeof obj.assetAddress === "string" &&
    typeof obj.chainId === "number" &&
    typeof obj.newBest === "string" &&
    typeof obj.yours === "string"
  );
}
