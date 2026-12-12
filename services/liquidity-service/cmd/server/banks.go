package main

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"payment-gateway/go-iso20022"
	"payment-gateway/liquidity-service/internal/channel"
	"payment-gateway/liquidity-service/internal/engine"
)

// route is how one bank is set up.
type route struct {
	name     string
	prefix   string // of its settings
	message  string // the transfer sent unless the settings say otherwise
	clearing string // the clearing system named in the messages; "" = over the banks' own accounts
	refuses  string // amounts ending in this are refused by the simulated bank
}

// routes are the banks that carry out instructions, first choice first. Each has
// two settings:
//
//	SETTLEMENT_PAPSS_DIR, SETTLEMENT_BANK_DIR          the folder exchanged with the bank; empty = not used
//	SETTLEMENT_PAPSS_MESSAGE, SETTLEMENT_BANK_MESSAGE  the transfer it wants: pacs.008 or pacs.009
var routes = []route{
	{engine.RoutePapss, "SETTLEMENT_PAPSS", "pacs.009", "PAPSS", "13"},
	{engine.RouteBank, "SETTLEMENT_BANK", "pacs.008", "", "113"},
}

// connectBanks sets up the banks. TEST money always goes to simulated ones, so
// it can never reach a real one.
func connectBanks(e *engine.Engine, get func(string) string) error {
	folders := map[string]string{}
	for _, r := range routes {
		kind, err := messageKind(get(r.prefix+"_MESSAGE"), r.message)
		if err != nil {
			return fmt.Errorf("%s_MESSAGE: %w", r.prefix, err)
		}
		e.SetBank(engine.Test, r.name, engine.Bank{Channel: channel.NewSimulator(e.Cost, r.refuses), Kind: kind, ClearingSystem: r.clearing})

		dir := strings.TrimSpace(get(r.prefix + "_DIR"))
		if dir == "" {
			log.Printf("%s_DIR not set: no LIVE instruction goes by %s", r.prefix, r.name)
			continue
		}
		dir = filepath.Clean(dir)
		if other, ok := folders[dir]; ok {
			// One bank would carry out, and answer for, the other's transfers.
			return fmt.Errorf("%s_DIR is the folder of %s", r.prefix, other)
		}
		folders[dir] = r.name
		c, err := channel.NewDirectory(dir)
		if err != nil {
			return fmt.Errorf("%s_DIR: %w", r.prefix, err)
		}
		e.SetBank(engine.Live, r.name, engine.Bank{Channel: c, Kind: kind, ClearingSystem: r.clearing})
		log.Printf("%s: %s files are exchanged in %s", r.name, kind, dir)
	}
	return nil
}

func messageKind(v, fallback string) (string, error) {
	if v = strings.TrimSpace(v); v == "" {
		v = fallback
	}
	switch v {
	case "pacs.008":
		return iso20022.CustomerTransfer, nil
	case "pacs.009":
		return iso20022.BankTransfer, nil
	}
	return "", fmt.Errorf("must be pacs.008 or pacs.009, got %q", v)
}
