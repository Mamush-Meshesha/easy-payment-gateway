package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"payment-gateway/provider-service/internal/domain"
)

// decodeJSON decodes a callback body keeping numbers as their exact text.
func decodeJSON(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrMalformedCallback, err)
	}
	return nil
}

// text returns a JSON string or number as text; anything else is empty.
func text(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	}
	return ""
}

// callbackStatus reads the status words of Telebirr and CBE Birr. A word we do
// not know settles nothing: failing a payment the customer paid is worse than
// leaving it open.
func callbackStatus(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "SUCCESS", "COMPLETED", "2":
		return domain.StatusSuccess
	case "FAILED", "FAILURE", "FAIL", "DECLINED", "REJECTED", "EXPIRED", "CANCELLED", "CANCELED", "CLOSED":
		return domain.StatusFailed
	}
	return domain.StatusPending
}

// noCallbacks is embedded by adapters whose provider sends no payment callbacks.
type noCallbacks struct{}

func (noCallbacks) VerifyCallback(context.Context, domain.CallbackRequest) (domain.CallbackEvent, error) {
	return domain.CallbackEvent{}, domain.ErrNotSupported
}

func (noCallbacks) CallbackAck() domain.CallbackAck { return domain.CallbackAck{} }
