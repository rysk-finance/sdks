package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	V12_TRADES_URL = "wss://v12.rysk.finance/trades"
	V8_TRADES_URL  = "wss://premium.rysk.finance/api/ws"
)

var tradesAction = &Command{
	Name:  "trades",
	Usage: "stream every settled v12 and v8 trade, one json object per line",
	Flags: []Flag{
		&StringFlag{Name: "accounts", Usage: "comma separated addresses; only trades one of them bought or sold. Left out, every trade"},
		&StringFlag{Name: "v12_url", Value: V12_TRADES_URL, EnvVars: []string{"RYSK_V12_TRADES_URL"}, Usage: "the v12 api's /trades websocket"},
		&StringFlag{Name: "v8_url", Value: V8_TRADES_URL, EnvVars: []string{"RYSK_V8_TRADES_URL"}, Usage: "the premium api's websocket"},
	},
	Action: func(c *Context) error {
		return mergeTrades(c.String("v12_url"), c.String("v8_url"), accountSet(c.String("accounts")), feedTimeout, printLine)
	},
}

// sourcedTrade is a trade as a feed sent it, and which feed.
type sourcedTrade struct {
	source string
	trade  json.RawMessage
}

func accountSet(list string) map[string]bool {
	accounts := map[string]bool{}
	for _, account := range strings.Split(list, ",") {
		if account = strings.ToLower(strings.TrimSpace(account)); account != "" {
			accounts[account] = true
		}
	}
	return accounts
}

// mergeTrades follows both feeds and hands each trade to emit, from this one
// goroutine, with its feed as "source": "v12" or "v8". Both feeds send the same
// trade shape. A non-empty accounts keeps the trades one of them is the buyer
// or seller of. It returns when either feed fails.
// ponytail: no reconnect; rerun it and backfill from `v8 trades` and the v12 history
func mergeTrades(v12URL, v8URL string, accounts map[string]bool, timeout time.Duration, emit func([]byte)) error {
	trades := make(chan sourcedTrade)
	errs := make(chan error, 2)
	go func() { errs <- followV12Trades(v12URL, timeout, trades) }()
	go func() { errs <- followV8Trades(v8URL, timeout, trades) }()
	for {
		select {
		case t := <-trades:
			var trade map[string]any
			if err := json.Unmarshal(t.trade, &trade); err != nil {
				log.Printf("%s trades: skipping %s: %v", t.source, t.trade, err)
				continue
			}
			if len(accounts) > 0 && !accounts[lowerField(trade, "buyer")] && !accounts[lowerField(trade, "seller")] {
				continue
			}
			trade["source"] = t.source
			line, _ := json.Marshal(trade)
			emit(line)
		case err := <-errs:
			return err
		}
	}
}

func lowerField(trade map[string]any, key string) string {
	value, _ := trade[key].(string)
	return strings.ToLower(value)
}

// feedTimeout is how long a feed may send nothing, not even a ping, before it
// counts as dead. Both servers ping every 20s.
const feedTimeout = time.Minute

// keepAlive fails the next read once the server has been silent for
// timeout, which is how a server that died without closing the connection
// shows up. Every ping pushes the deadline back, and is answered as gorilla's
// default handler would.
func keepAlive(conn *websocket.Conn, timeout time.Duration) {
	conn.SetReadDeadline(time.Now().Add(timeout))
	conn.SetPingHandler(func(data string) error {
		conn.SetReadDeadline(time.Now().Add(timeout))
		err := conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(10*time.Second))
		var netErr net.Error
		if errors.Is(err, websocket.ErrCloseSent) || (errors.As(err, &netErr) && netErr.Timeout()) {
			return nil
		}
		return err
	})
}

// followV12Trades reads the v12 /trades feed: {"id":"trade","result":<trade>}.
func followV12Trades(url string, timeout time.Duration, trades chan<- sourcedTrade) error {
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("v12 trades: %w", err)
	}
	defer conn.Close()
	keepAlive(conn, timeout)
	for {
		var msg struct {
			ID     string          `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return fmt.Errorf("v12 trades: %w", err)
		}
		conn.SetReadDeadline(time.Now().Add(timeout))
		if msg.ID == "trade" {
			trades <- sourcedTrade{"v12", msg.Result}
		}
	}
}

// followV8Trades subscribes to the premium api's trades kind, whose
// notifications are {"result":{"event":"trade","result":<trade>}}.
func followV8Trades(url string, timeout time.Duration, trades chan<- sourcedTrade) error {
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("v8 trades: %w", err)
	}
	defer conn.Close()
	keepAlive(conn, timeout)
	subscribe := JsonRPCRequest{JsonRPC: "2.0", ID: "trades", Method: "subscribe", Params: map[string]string{"kind": "trades"}}
	if err := conn.WriteJSON(subscribe); err != nil {
		return fmt.Errorf("v8 trades: %w", err)
	}
	for {
		var msg struct {
			Error  *ErrorData `json:"error"`
			Result struct {
				Event  string          `json:"event"`
				Lagged bool            `json:"lagged"`
				Result json.RawMessage `json:"result"`
			} `json:"result"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return fmt.Errorf("v8 trades: %w", err)
		}
		conn.SetReadDeadline(time.Now().Add(timeout))
		if msg.Error != nil {
			return fmt.Errorf("v8 trades: %s", msg.Error.Message)
		}
		if msg.Result.Lagged {
			log.Print("v8 trades: fell behind, the server dropped trades before this one")
		}
		if msg.Result.Event == "trade" {
			trades <- sourcedTrade{"v8", msg.Result.Result}
		}
	}
}
