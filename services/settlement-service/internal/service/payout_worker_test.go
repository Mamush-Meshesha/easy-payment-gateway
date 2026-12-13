package service

import (
	"testing"
	"time"

	"payment-gateway/settlement-service/internal/domain"
)

// One partner hangs; the payout behind it is sent all the same.
func TestEachPayout_OneThatHangsDoesNotHoldUpTheNext(t *testing.T) {
	hangs, next := &domain.Payout{Rail: "hangs"}, &domain.Payout{Rail: "next"}
	sent := make(chan struct{})
	eachPayout(2, []*domain.Payout{hangs, next}, func(p *domain.Payout) {
		if p == next {
			close(sent)
			return
		}
		select {
		case <-sent:
		case <-time.After(5 * time.Second):
			t.Error("the next payout waited for the one that hangs")
		}
	})
}
