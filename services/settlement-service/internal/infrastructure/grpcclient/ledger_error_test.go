package grpcclient

import (
	"errors"
	"testing"

	"payment-gateway/settlement-service/internal/domain"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestLedgerCallError(t *testing.T) {
	cases := []struct {
		code    codes.Code
		ok      bool // treated as success
		refused bool
	}{
		{codes.AlreadyExists, true, false},
		{codes.FailedPrecondition, false, true},
		{codes.InvalidArgument, false, true},
		{codes.DeadlineExceeded, false, false},
		{codes.Unavailable, false, false},
		{codes.Internal, false, false},
	}
	for _, tc := range cases {
		err := ledgerCallError("ReserveFunds", status.Error(tc.code, "x"))
		if (err == nil) != tc.ok || errors.Is(err, domain.ErrLedgerRefused) != tc.refused {
			t.Errorf("%s: err = %v", tc.code, err)
		}
	}
}
