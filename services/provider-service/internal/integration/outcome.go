package integration

import (
	"fmt"

	"payment-gateway/provider-service/internal/domain"
)

func failed(err error) (domain.Result, error) {
	return domain.Result{Status: domain.StatusFailed}, err
}

func unknown(err error) (domain.Result, error) {
	return domain.Result{Status: domain.StatusUnknown}, err
}

// notSupported refuses an operation the scheme (or this integration) cannot do.
// A status query that cannot be made is UNKNOWN, never FAILED: the operation
// itself may still have happened.
func notSupported(op string) (domain.Result, error) {
	if op == domain.OpCollect || op == domain.OpPayout || op == domain.OpRefund {
		return unknown(domain.ErrNotSupported)
	}
	return failed(domain.ErrNotSupported)
}

// asyncOutcome maps the HTTP status of an asynchronous provider request
// (refund, reversal, payout) to a result. Accepted is PENDING, never SUCCESS;
// a client error means the request was refused; anything else is UNKNOWN.
func asyncOutcome(op string, code int, externalRef string) (domain.Result, error) {
	switch {
	case code == 200 || code == 202:
		return domain.Result{Status: domain.StatusPending, ExternalRef: externalRef}, nil
	case code >= 400 && code < 500:
		return failed(fmt.Errorf("%s rejected with HTTP %d", op, code))
	default:
		return unknown(fmt.Errorf("%s returned HTTP %d", op, code))
	}
}
