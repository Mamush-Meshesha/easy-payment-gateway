package main

import (
	"fmt"
	"log"
	"strings"

	"payment-gateway/go-iso20022"
	"payment-gateway/liquidity-service/internal/channel"
	"payment-gateway/liquidity-service/internal/engine"
)

// papss is the clearing system's name in the messages.
const papss = "PAPSS"

// connectBanks sets up the banks that carry out instructions.
//
//	SETTLEMENT_PAPSS_DIR      the folder exchanged with the PAPSS member bank; empty = no PAPSS
//	SETTLEMENT_PAPSS_MESSAGE  the transfer it wants: pacs.009 (default) or pacs.008
//
// TEST money always goes to a simulated bank, so it can never reach a real one.
func connectBanks(e *engine.Engine, get func(string) string) error {
	e.SetBank(engine.Test, engine.RoutePapss, engine.Bank{Channel: channel.NewSimulator(e.Cost), Kind: iso20022.BankTransfer, ClearingSystem: papss})

	dir := strings.TrimSpace(get("SETTLEMENT_PAPSS_DIR"))
	if dir == "" {
		log.Println("SETTLEMENT_PAPSS_DIR not set: LIVE instructions do not go over PAPSS")
		return nil
	}
	kind, err := messageKind(get("SETTLEMENT_PAPSS_MESSAGE"))
	if err != nil {
		return fmt.Errorf("SETTLEMENT_PAPSS_MESSAGE: %w", err)
	}
	c, err := channel.NewDirectory(dir)
	if err != nil {
		return fmt.Errorf("SETTLEMENT_PAPSS_DIR: %w", err)
	}
	e.SetBank(engine.Live, engine.RoutePapss, engine.Bank{Channel: c, Kind: kind, ClearingSystem: papss})
	log.Printf("PAPSS: %s files are exchanged in %s", kind, dir)
	return nil
}

func messageKind(v string) (string, error) {
	switch strings.TrimSpace(v) {
	case "", "pacs.009":
		return iso20022.BankTransfer, nil
	case "pacs.008":
		return iso20022.CustomerTransfer, nil
	}
	return "", fmt.Errorf("must be pacs.009 or pacs.008, got %q", v)
}
