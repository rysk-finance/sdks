package main

import (
	"context"
	"log"
	"os"
)

// updated at build time
var Version = ""

var app = &Command{
	Name: "rysk",
	Subcommands: []*Command{
		v12Action,
		premiumAction,
		turboAction,
		tradesAction,
		versionAction,
	},
}

// v12Action is the websocket auction: one option per rfq.
var v12Action = &Command{
	Name:  "v12",
	Usage: "single option rfqs over the maker and taker websockets",
	Subcommands: []*Command{
		approveAction,
		balancesAction,
		confirmAction,
		connectAction,
		inventoryAction,
		positionsAction,
		quoteAction,
		requestAction,
		selfRedeemAction,
		transferAction,
		willRedeemAction,
	},
}

func main() {
	if err := app.Run(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
