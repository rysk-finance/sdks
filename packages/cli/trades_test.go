package main

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// mergeTrades unwraps both feeds' envelopes into one stream of trades labelled
// by feed, keeps those an account traded, and ends when a feed fails.
func TestMergeTrades(t *testing.T) {
	done := make(chan struct{})
	feed := func(script func(*websocket.Conn)) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			script(conn)
			<-done
		}))
	}
	v12 := feed(func(conn *websocket.Conn) {
		conn.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":"other","result":{"txHash":"0xno"}}`))
		conn.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":"trade","result":{"txHash":"0xother","buyer":"0xcc","seller":"0xdd"}}`))
		conn.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":"trade","result":{"txHash":"0xa","buyer":"0xaa","seller":"0xdd"}}`))
	})
	defer v12.Close()
	v8 := feed(func(conn *websocket.Conn) {
		var sub JsonRPCRequest
		if err := conn.ReadJSON(&sub); err != nil || sub.Method != "subscribe" || sub.Params.(map[string]any)["kind"] != "trades" {
			t.Errorf("subscribe = %+v, %v", sub, err)
		}
		conn.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":"trades","result":{"subscribed":true,"kind":"trades","runs":[]}}`))
		conn.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":"trades","result":{"event":"trade","run":"","kind":"trades","scope":"1/0xp","result":{"txHash":"0xb","buyer":"0xpool","seller":"0xAA"}}}`))
	})
	defer v8.Close()

	ws := func(s *httptest.Server) string { return "ws" + strings.TrimPrefix(s.URL, "http") }
	var got []string
	err := mergeTrades(ws(v12), ws(v8), accountSet(" 0xAA ,"), time.Minute, func(trade []byte) {
		got = append(got, string(trade))
		if len(got) == 2 {
			close(done) // both feeds hang up, which ends the stream
		}
	})
	if err == nil {
		t.Fatal("a closed feed did not end the stream")
	}
	sort.Strings(got)
	want := []string{
		`{"buyer":"0xaa","seller":"0xdd","source":"v12","txHash":"0xa"}`,
		`{"buyer":"0xpool","seller":"0xAA","source":"v8","txHash":"0xb"}`,
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("trades = %q, want %q", got, want)
	}
}

// A feed that only pings stays up past feedTimeout; one that goes silent ends
// the stream instead of hanging it.
func TestTradeFeedTimeout(t *testing.T) {
	const feedTimeout = 200 * time.Millisecond

	stop := make(chan struct{})
	defer close(stop)
	server := func(ping bool, trade string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			go func() { // drain the subscribe, and the pongs
				for {
					if _, _, err := conn.NextReader(); err != nil {
						return
					}
				}
			}()
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()
			sendAt := time.After(3 * feedTimeout)
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					if ping {
						conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second))
					}
				case <-sendAt:
					conn.WriteMessage(websocket.TextMessage, []byte(trade))
				}
			}
		}))
	}
	ws := func(s *httptest.Server) string { return "ws" + strings.TrimPrefix(s.URL, "http") }

	// both pinging: the trade sent after three timeouts still arrives
	v12 := server(true, `{"jsonrpc":"2.0","id":"trade","result":{"txHash":"0xa"}}`)
	defer v12.Close()
	v8 := server(true, `{}`)
	defer v8.Close()
	got := make(chan string, 1)
	go mergeTrades(ws(v12), ws(v8), nil, feedTimeout, func(trade []byte) { got <- string(trade) })
	select {
	case trade := <-got:
		if !strings.Contains(trade, "0xa") {
			t.Fatalf("trade = %s", trade)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a pinging feed timed out")
	}

	// v8 silent: the stream ends with its timeout
	silent := server(false, `{}`)
	defer silent.Close()
	ended := make(chan error, 1)
	go func() { ended <- mergeTrades(ws(v12), ws(silent), nil, feedTimeout, func([]byte) {}) }()
	select {
	case err := <-ended:
		if err == nil || !strings.Contains(err.Error(), "v8 trades") {
			t.Fatalf("err = %v, want the silent v8 feed's timeout", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a silent feed hung the stream")
	}
}
