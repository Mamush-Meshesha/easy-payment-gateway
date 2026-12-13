package grpc

import (
	"context"
	"errors"
	"log"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/ledger-service/internal/domain"
	pb "payment-gateway/ledger-service/proto"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type LedgerGrpcServer struct {
	pb.UnimplementedLedgerServiceServer
	service domain.LedgerService
}

func NewLedgerGrpcServer(service domain.LedgerService) *LedgerGrpcServer {
	return &LedgerGrpcServer{service: service}
}

func (s *LedgerGrpcServer) RecordJournalEntry(ctx context.Context, req *pb.RecordJournalEntryRequest) (*pb.RecordJournalEntryResponse, error) {
	lines := make([]domain.RecordLineRequest, len(req.Lines))
	for i, l := range req.Lines {
		if l.AccountId == "" && l.AccountGroup != "" {
			// A system account, resolved per currency by the repository.
			lines[i] = domain.RecordLineRequest{
				AccountGroup: l.AccountGroup,
				Holder:       l.Holder,
				Direction:    domain.JournalDirection(l.Direction),
				Amount:       l.Amount,
				NoOverdraft:  l.NoOverdraft,
			}
			continue
		}
		accountID, err := uuid.Parse(l.AccountId)
		if err != nil {
			return &pb.RecordJournalEntryResponse{
				Success: false,
				Error:   "invalid account UUID: " + l.AccountId,
			}, nil
		}
		lines[i] = domain.RecordLineRequest{
			AccountID:   accountID,
			Direction:   domain.JournalDirection(l.Direction),
			Amount:      l.Amount,
			NoOverdraft: l.NoOverdraft,
		}
	}

	var pID, pTxID *string
	if req.ProviderId != "" {
		pID = &req.ProviderId
	}
	if req.ProviderTransactionId != "" {
		pTxID = &req.ProviderTransactionId
	}

	svcReq := &domain.RecordEntryRequest{
		ReferenceType:         req.ReferenceType,
		ReferenceID:           req.ReferenceId,
		ProviderID:            pID,
		ProviderTransactionID: pTxID,
		Currency:              req.Currency,
		Environment:           req.Environment,
		Lines:                 lines,
	}

	entry, err := s.service.RecordTransaction(ctx, svcReq)
	if err != nil {
		log.Printf("Ledger RecordTransaction failed: %v", err)
		return &pb.RecordJournalEntryResponse{
			Success:           false,
			Error:             err.Error(),
			InsufficientFunds: errors.Is(err, domain.ErrInsufficientFunds),
		}, nil
	}

	return &pb.RecordJournalEntryResponse{
		Success:        true,
		Error:          "",
		JournalEntryId: entry.ID.String(),
	}, nil
}

func (s *LedgerGrpcServer) GetLedgerEntriesByReferences(ctx context.Context, req *pb.GetLedgerEntriesRequest) (*pb.GetLedgerEntriesResponse, error) {
	entries, err := s.service.GetJournalEntriesByProviderReferences(ctx, req.ProviderId, req.ProviderTransactionIds)
	if err != nil {
		return nil, err
	}

	var pbEntries []*pb.LedgerEntry
	for _, entry := range entries {
		var amount int64
		for _, line := range entry.Lines {
			if line.Direction == domain.DirectionDebit {
				amount += line.Amount
			}
		}

		pid := ""
		if entry.ProviderID != nil {
			pid = entry.ProviderID.String()
		}
		ptx := ""
		if entry.ProviderTransactionID != nil {
			ptx = *entry.ProviderTransactionID
		}

		pbEntries = append(pbEntries, &pb.LedgerEntry{
			JournalEntryId:        entry.ID.String(),
			ReferenceType:         entry.ReferenceType,
			ReferenceId:           entry.ReferenceID,
			ProviderId:            pid,
			ProviderTransactionId: ptx,
			Amount:                amount,
			Currency:              entry.Currency,
			EffectiveAt:           entry.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	return &pb.GetLedgerEntriesResponse{
		Entries: pbEntries,
	}, nil
}

func (s *LedgerGrpcServer) ReserveFunds(ctx context.Context, req *pb.ReserveFundsRequest) (*pb.ReserveFundsResponse, error) {
	var merchantID uuid.UUID
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant_id uuid")
		}
		merchantID = parsed
	}

	if err := s.service.ReserveFunds(ctx, merchantID, req.Environment, req.Currency, req.Amount, req.ReferenceId); err != nil {
		return nil, settlementError(err)
	}

	return &pb.ReserveFundsResponse{Status: "SUCCESS"}, nil
}

func (s *LedgerGrpcServer) ReleaseReservedFunds(ctx context.Context, req *pb.ReleaseReservedFundsRequest) (*pb.ReleaseReservedFundsResponse, error) {
	var merchantID uuid.UUID
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant_id uuid")
		}
		merchantID = parsed
	}

	if err := s.service.ReleaseReservedFunds(ctx, merchantID, req.Environment, req.Currency, req.Amount, req.OriginalReferenceId); err != nil {
		return nil, settlementError(err)
	}

	return &pb.ReleaseReservedFundsResponse{Status: "SUCCESS"}, nil
}

func (s *LedgerGrpcServer) CompleteSettlement(ctx context.Context, req *pb.CompleteSettlementRequest) (*pb.CompleteSettlementResponse, error) {
	var merchantID uuid.UUID
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant_id uuid")
		}
		merchantID = parsed
	}

	if err := s.service.CompleteSettlement(ctx, merchantID, req.Environment, req.Currency, req.Amount, req.OriginalReferenceId); err != nil {
		return nil, settlementError(err)
	}

	return &pb.CompleteSettlementResponse{Status: "SUCCESS"}, nil
}

func (s *LedgerGrpcServer) GetLedgerBalances(ctx context.Context, req *pb.GetLedgerBalancesRequest) (*pb.GetLedgerBalancesResponse, error) {
	merchantID, err := authorizeMerchantRead(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}

	var currency *string
	if req.Currency != "" {
		currency = &req.Currency
	}

	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	env := ""
	if reqCtx != nil {
		env = reqCtx.Environment
	}

	accounts, err := s.service.GetAccountsByMerchant(ctx, merchantID, env, currency)
	if err != nil {
		return nil, err
	}

	var balances []*pb.AccountBalance
	for _, acc := range accounts {
		balances = append(balances, &pb.AccountBalance{
			AccountId:         acc.ID.String(),
			AccountType:       string(acc.Type),
			AccountGroup:      string(acc.AccountGroup),
			Currency:          acc.Currency,
			BalanceMinorUnits: acc.Balance,
		})
	}

	return &pb.GetLedgerBalancesResponse{
		Balances: balances,
	}, nil
}

func (s *LedgerGrpcServer) GetLedgerEntriesPaginated(ctx context.Context, req *pb.GetLedgerEntriesPaginatedRequest) (*pb.GetLedgerEntriesPaginatedResponse, error) {
	merchantID, err := authorizeMerchantRead(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}

	limit := int(req.Limit)
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var currency *string
	if req.Currency != "" {
		currency = &req.Currency
	}

	var after *domain.EntryCursor
	if req.AfterCursor != "" {
		if after, err = domain.DecodeEntryCursor(req.AfterCursor); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	env := ""
	if reqCtx != nil {
		env = reqCtx.Environment
	}

	// One extra row tells whether another page exists.
	entries, err := s.service.GetLedgerEntriesPaginated(ctx, merchantID, env, currency, limit+1, after)
	if err != nil {
		return nil, err
	}
	hasMore := len(entries) > limit
	if hasMore {
		entries = entries[:limit]
	}

	// The merchant's own accounts, to show what each entry did to their balances.
	owned := map[uuid.UUID]domain.Account{}
	if merchantID != uuid.Nil {
		accounts, err := s.service.GetAccountsByMerchant(ctx, merchantID, env, nil)
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			owned[a.ID] = a
		}
	}

	pbEntries := make([]*pb.LedgerEntry, 0, len(entries))
	for _, entry := range entries {
		var amount int64
		for _, line := range entry.Lines {
			if line.Direction == domain.DirectionDebit {
				amount += line.Amount
			}
		}

		pid := ""
		if entry.ProviderID != nil {
			pid = entry.ProviderID.String()
		}
		ptx := ""
		if entry.ProviderTransactionID != nil {
			ptx = *entry.ProviderTransactionID
		}

		pbEntries = append(pbEntries, &pb.LedgerEntry{
			JournalEntryId:        entry.ID.String(),
			ReferenceType:         entry.ReferenceType,
			ReferenceId:           entry.ReferenceID,
			ProviderId:            pid,
			ProviderTransactionId: ptx,
			Amount:                amount,
			Currency:              entry.Currency,
			EffectiveAt:           entry.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			Changes:               balanceChanges(entry.Lines, owned),
		})
	}

	nextCursor := ""
	if hasMore {
		last := entries[len(entries)-1]
		nextCursor = domain.EntryCursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
	}

	return &pb.GetLedgerEntriesPaginatedResponse{
		Entries:    pbEntries,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// balanceChanges sums an entry's effect on each of the merchant's account
// groups, in the order the lines name them; groups that net to zero are left out.
func balanceChanges(lines []domain.JournalLine, owned map[uuid.UUID]domain.Account) []*pb.BalanceChange {
	var order []string
	sums := map[string]int64{}
	for _, line := range lines {
		acc, ok := owned[line.AccountID]
		if !ok {
			continue
		}
		if _, seen := sums[acc.AccountGroup]; !seen {
			order = append(order, acc.AccountGroup)
		}
		sums[acc.AccountGroup] += acc.BalanceEffect(line.Direction, line.Amount)
	}
	changes := make([]*pb.BalanceChange, 0, len(order))
	for _, group := range order {
		if sums[group] != 0 {
			changes = append(changes, &pb.BalanceChange{AccountGroup: group, Amount: sums[group]})
		}
	}
	return changes
}

// authorizeMerchantRead parses the requested merchant and checks the caller may
// read it. A user may read only their own merchant; only a super admin (or a
// service) may leave the merchant empty to read across merchants.
func authorizeMerchantRead(ctx context.Context, requested string) (uuid.UUID, error) {
	if err := grpcauth.RequireMerchant(ctx, requested); err != nil {
		return uuid.Nil, status.Error(codes.PermissionDenied, err.Error())
	}
	if requested == "" {
		if reqCtx, _ := grpcauth.GetRequestContext(ctx); reqCtx != nil && reqCtx.AuthType == "USER" && !hasRole(reqCtx.Roles, "SUPER_ADMIN") {
			return uuid.Nil, status.Error(codes.PermissionDenied, "merchant is required")
		}
		return uuid.Nil, nil
	}
	parsed, err := uuid.Parse(requested)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "invalid merchant id")
	}
	return parsed, nil
}

func hasRole(roles []string, role string) bool {
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

func (s *LedgerGrpcServer) GetOrCreateMerchantAccount(ctx context.Context, req *pb.GetOrCreateMerchantAccountRequest) (*pb.GetOrCreateMerchantAccountResponse, error) {
	if req.MerchantId == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id uuid")
	}

	env := req.Environment
	if env == "" {
		reqCtx, _ := grpcauth.GetRequestContext(ctx)
		if reqCtx != nil && reqCtx.Environment != "" {
			env = reqCtx.Environment
		} else {
			env = "LIVE"
		}
	}

	group := req.AccountGroup
	if group == "" {
		group = "MERCHANT_PAYABLE"
	}

	currency := req.Currency
	if currency == "" {
		currency = "ETB"
	}

	acc, err := s.service.GetOrCreateAccount(ctx, &merchantID, group, currency, env)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get or create account: %v", err)
	}

	return &pb.GetOrCreateMerchantAccountResponse{
		AccountId:         acc.ID.String(),
		Name:              acc.Name,
		AccountType:       string(acc.Type),
		AccountGroup:      string(acc.AccountGroup),
		Currency:          acc.Currency,
		BalanceMinorUnits: acc.Balance,
	}, nil
}

// RecordCrossBorderEntry posts a collected cross-border payment (two entries,
// one per currency, in one transaction). Errors are data, as in RecordJournalEntry.
func (s *LedgerGrpcServer) RecordCrossBorderEntry(ctx context.Context, req *pb.RecordCrossBorderEntryRequest) (*pb.RecordCrossBorderEntryResponse, error) {
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return &pb.RecordCrossBorderEntryResponse{Success: false, Error: "invalid merchant_id"}, nil
	}
	var pID, pTxID *string
	if req.ProviderId != "" {
		pID = &req.ProviderId
	}
	if req.ProviderTransactionId != "" {
		pTxID = &req.ProviderTransactionId
	}
	res, err := s.service.RecordCrossBorder(ctx, &domain.CrossBorderRequest{
		PaymentID: req.PaymentId, MerchantID: merchantID, Environment: req.Environment,
		ProviderID: pID, ProviderTransactionID: pTxID,
		SourceCurrency: strings.ToUpper(req.SourceCurrency), SourceAmount: req.SourceAmount, PlatformFee: req.PlatformFee,
		TargetCurrency: strings.ToUpper(req.TargetCurrency), TargetAmount: req.TargetAmount, FxLockID: req.FxLockId,
		TaxAmount: req.TaxAmount, TaxCountry: strings.ToUpper(req.TaxCountry),
	})
	if err != nil {
		log.Printf("Ledger RecordCrossBorder %s failed: %v", req.PaymentId, err)
		return &pb.RecordCrossBorderEntryResponse{Success: false, Error: err.Error()}, nil
	}
	return &pb.RecordCrossBorderEntryResponse{Success: true, MerchantCredit: res.MerchantCredit}, nil
}

func (s *LedgerGrpcServer) ListFxPositions(ctx context.Context, req *pb.ListFxPositionsRequest) (*pb.ListFxPositionsResponse, error) {
	if req.Environment != "TEST" && req.Environment != "LIVE" {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	accounts, err := s.service.FXPositions(ctx, req.Environment)
	if err != nil {
		log.Printf("Ledger ListFxPositions failed: %v", err)
		return nil, status.Error(codes.Internal, "positions not available")
	}
	out := &pb.ListFxPositionsResponse{}
	for _, a := range accounts {
		out.Positions = append(out.Positions, &pb.CurrencyPosition{Currency: a.Currency, Balance: a.Balance})
	}
	return out, nil
}

// RecordFxTrade books a currency exchange treasury made at a bank.
func (s *LedgerGrpcServer) RecordFxTrade(ctx context.Context, req *pb.RecordFxTradeRequest) (*pb.RecordFxTradeResponse, error) {
	err := s.service.RecordFXTrade(ctx, domain.FXTrade{
		ID: req.TradeId, Environment: req.Environment, SoldCurrency: req.SoldCurrency, SoldAmount: req.SoldAmount,
		BoughtCurrency: req.BoughtCurrency, BoughtAmount: req.BoughtAmount, BankReference: req.BankReference,
	})
	switch {
	case err == nil:
		log.Printf("FX trade %s booked: sold %d %s, bought %d %s (%s)", req.TradeId, req.SoldAmount, req.SoldCurrency, req.BoughtAmount, req.BoughtCurrency, req.Environment)
		return &pb.RecordFxTradeResponse{}, nil
	case errors.Is(err, domain.ErrInvalidEntry):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrDuplicatePosting):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	}
	log.Printf("Ledger RecordFxTrade %s failed: %v", req.TradeId, err)
	return nil, status.Error(codes.Internal, "trade not booked")
}

// ListPayables returns what is owed to partners and tax offices.
func (s *LedgerGrpcServer) ListPayables(ctx context.Context, req *pb.ListPayablesRequest) (*pb.ListPayablesResponse, error) {
	if req.Environment != "TEST" && req.Environment != "LIVE" {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	accounts, err := s.service.Payables(ctx, req.Environment)
	if err != nil {
		log.Printf("Ledger ListPayables failed: %v", err)
		return nil, status.Error(codes.Internal, "payables not available")
	}
	out := &pb.ListPayablesResponse{}
	for _, a := range accounts {
		out.Payables = append(out.Payables, &pb.Payable{AccountGroup: a.AccountGroup, Holder: a.Name, Currency: a.Currency, Balance: a.Balance})
	}
	return out, nil
}

// PayPayable books a bank payment to a partner or a tax office.
func (s *LedgerGrpcServer) PayPayable(ctx context.Context, req *pb.PayPayableRequest) (*pb.PayPayableResponse, error) {
	err := s.service.PayPayable(ctx, domain.PayablePayment{
		ID: req.PaymentId, Environment: req.Environment, Group: req.AccountGroup, Holder: req.Holder,
		Currency: req.Currency, Amount: req.Amount, BankReference: req.BankReference,
	})
	switch {
	case err == nil:
		log.Printf("Payable payment %s booked: %s %s %d %s (%s)", req.PaymentId, req.AccountGroup, req.Holder, req.Amount, req.Currency, req.Environment)
		return &pb.PayPayableResponse{}, nil
	case errors.Is(err, domain.ErrInvalidEntry):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		return nil, status.Error(codes.FailedPrecondition, "that is more than is owed")
	case errors.Is(err, domain.ErrDuplicatePosting):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	}
	log.Printf("Ledger PayPayable %s failed: %v", req.PaymentId, err)
	return nil, status.Error(codes.Internal, "payment not booked")
}

// RecordReturn books a cross-border payment going back to its payer.
func (s *LedgerGrpcServer) RecordReturn(ctx context.Context, req *pb.RecordReturnRequest) (*pb.RecordReturnResponse, error) {
	if req.PaymentId == "" {
		return nil, status.Error(codes.InvalidArgument, "payment_id is required")
	}
	var err error
	switch req.Step {
	case pb.RecordReturnRequest_OWED:
		err = s.service.RecordReturnOwed(ctx, req.PaymentId)
	case pb.RecordReturnRequest_PAID:
		err = s.service.RecordReturnPaid(ctx, req.PaymentId)
	default:
		return nil, status.Error(codes.InvalidArgument, "step must be OWED or PAID")
	}
	switch {
	case err == nil:
		return &pb.RecordReturnResponse{}, nil
	case errors.Is(err, domain.ErrEntryNotFound):
		return nil, status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		return nil, status.Error(codes.FailedPrecondition, "the merchant no longer holds the payment's credit")
	}
	log.Printf("Ledger RecordReturn %s %s failed: %v", req.PaymentId, req.Step, err)
	return nil, status.Error(codes.Internal, "return not booked")
}

// GetMerchantStatement serves settlement-service's calculations and statements.
func (s *LedgerGrpcServer) GetMerchantStatement(ctx context.Context, req *pb.GetMerchantStatementRequest) (*pb.GetMerchantStatementResponse, error) {
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id uuid")
	}
	from, err1 := time.Parse(time.RFC3339, req.From)
	to, err2 := time.Parse(time.RFC3339, req.To)
	if err1 != nil || err2 != nil {
		return nil, status.Error(codes.InvalidArgument, "from and to must be RFC 3339 times")
	}
	st, err := s.service.GetMerchantStatement(ctx, merchantID, strings.ToUpper(req.Environment), strings.ToUpper(req.Currency), from, to)
	if errors.Is(err, domain.ErrInvalidEntry) {
		return nil, status.Error(codes.InvalidArgument, "merchant, environment, 3-letter currency and from < to are required")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &pb.GetMerchantStatementResponse{
		OpeningBalance: st.Opening, ClosingBalance: st.Closing,
		PaymentsNet: st.PaymentsNet, PaymentsCount: st.PaymentsCount, Fees: st.Fees,
		Refunds: st.Refunds, Reserved: st.Reserved, Released: st.Released,
		PaidOut: st.PaidOut, Other: st.Other,
	}, nil
}

// settlementError gives settlement-service a code it can act on. A refusal
// (FailedPrecondition, InvalidArgument) means nothing was moved; AlreadyExists
// means this reference was already posted (a retry). Anything else leaves the
// outcome unknown to the caller, which must check again.
func settlementError(err error) error {
	switch {
	case errors.Is(err, domain.ErrDuplicatePosting):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrMissingAccounts):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// RecordPartnerEntries books lines of partners' statements, in order. When one
// fails the ones before it stay; the caller repeats the request.
func (s *LedgerGrpcServer) RecordPartnerEntries(ctx context.Context, req *pb.RecordPartnerEntriesRequest) (*pb.RecordPartnerEntriesResponse, error) {
	if len(req.Entries) > maxPartnerEntries {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d entries at once", maxPartnerEntries)
	}
	for _, e := range req.Entries {
		err := s.service.RecordPartnerEntry(ctx, domain.PartnerEntry{ReferenceID: e.ReferenceId, Environment: e.Environment, Partner: e.Partner,
			Currency: e.Currency, Amount: e.Amount, Debit: e.DebitGroup, Credit: e.CreditGroup})
		switch {
		case err == nil:
		case errors.Is(err, domain.ErrInvalidEntry):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		case errors.Is(err, domain.ErrDuplicatePosting):
			return nil, status.Error(codes.AlreadyExists, err.Error())
		default:
			log.Printf("Ledger partner entry %s failed: %v", e.ReferenceId, err)
			return nil, status.Error(codes.Internal, "entry not booked")
		}
	}
	return &pb.RecordPartnerEntriesResponse{}, nil
}

const maxPartnerEntries = 500

func (s *LedgerGrpcServer) GetPartnerBalance(ctx context.Context, req *pb.GetPartnerBalanceRequest) (*pb.GetPartnerBalanceResponse, error) {
	balance, err := s.service.PartnerBalance(ctx, req.Environment, req.Partner, req.Currency)
	if err != nil {
		log.Printf("Ledger balance of partner %s failed: %v", req.Partner, err)
		return nil, status.Error(codes.Internal, "balance not available")
	}
	return &pb.GetPartnerBalanceResponse{Balance: balance}, nil
}
