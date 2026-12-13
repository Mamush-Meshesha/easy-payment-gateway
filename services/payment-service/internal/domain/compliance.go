package domain

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	pii "payment-gateway/go-pii"
)

// PayerDetails are what the law may ask about a payer. They go to
// compliance-service and are not stored here.
type PayerDetails struct {
	Name      string `json:"name" binding:"max=200"`
	BirthDate string `json:"birthDate" binding:"max=10"` // YYYY-MM-DD
	Address   string `json:"address" binding:"max=300"`
	IDNumber  string `json:"idNumber" binding:"max=50"`
}

// ComplianceAnswer says what happens to a payment before it is collected.
type ComplianceAnswer struct {
	Action  string // one of the Compliance* constants
	Code    string
	Message string   // safe to show to the merchant and the payer
	Missing []string // payer details to ask for
}

const (
	ComplianceAllow  = "ALLOW"
	ComplianceReview = "REVIEW"
	ComplianceRefuse = "REFUSE"
)

// ComplianceClient asks compliance-service.
type ComplianceClient interface {
	// CheckPayment answers for one payment. reviewReason is set when a risk rule
	// wants a person to look at it.
	CheckPayment(ctx context.Context, p *Payment, payer PayerDetails, reviewReason string) (*ComplianceAnswer, error)
	// CheckLimit answers before a payment is made.
	CheckLimit(ctx context.Context, req LimitRequest) (*LimitAnswer, error)
}

type LimitRequest struct {
	Environment      string
	MerchantID       uuid.UUID
	MerchantAmount   int64
	MerchantCurrency string
	// Cross-border only: what the payer pays, and from where.
	PayerCountry string
	Amount       int64
	Currency     string
}

type LimitAnswer struct {
	Refused      string   // why the merchant may not take the amount; "" when it may
	PayerDetails []string // what the payment must say about its payer
}

// Payer details, as compliance-service names them.
const (
	DetailName      = "payer.name"
	DetailBirthDate = "payer.birthDate"
	CodeDetails     = "payer_details_required"
	CodeResidency   = "data_residency" // the payer's data would have to stay in its country
)

// ComplianceRefusal is a refusal the merchant or the payer can act on.
type ComplianceRefusal struct {
	Code    string
	Message string
	Missing []string
}

func (e *ComplianceRefusal) Error() string { return e.Message }

const CodeLimitExceeded = "limit_exceeded"

// Msisdn is a payer's phone number. It is encrypted in the database. For a payer
// whose country keeps such data on its soil it is only a reference; Number reads it there.
type Msisdn string

var msisdnBox *pii.Box

// ProtectMsisdns sets the key of stored phone numbers. Without it none can be
// stored or read.
func ProtectMsisdns(box *pii.Box) { msisdnBox = box }

var errNoMsisdnKey = errors.New("phone numbers cannot be stored or read: no encryption key")

// KeepMsisdn makes the number ready to be stored with a payment.
func KeepMsisdn(ctx context.Context, country, number string) (Msisdn, error) {
	if number == "" || !KeptElsewhere(country) {
		return Msisdn(number), nil // encrypted when it is stored
	}
	ref, err := msisdnBox.Keep(ctx, country, number)
	return Msisdn(ref), err
}

// KeptElsewhere says whether personal data of the country's payers stays there.
func KeptElsewhere(country string) bool { return msisdnBox != nil && msisdnBox.Elsewhere(country) }

// ForgetMsisdnsElsewhere deletes the numbers that were last used before then in
// the countries that keep them.
func ForgetMsisdnsElsewhere(ctx context.Context, before time.Time) error {
	if msisdnBox == nil {
		return nil
	}
	var all []error
	for _, c := range msisdnBox.Countries() {
		all = append(all, msisdnBox.Forget(ctx, c, before))
	}
	return errors.Join(all...)
}

// Number is the phone number itself.
func (m Msisdn) Number(ctx context.Context) (string, error) {
	if !pii.Reference(string(m)) {
		return string(m), nil
	}
	if msisdnBox == nil {
		return "", errNoMsisdnKey
	}
	return msisdnBox.Read(ctx, string(m))
}

func (Msisdn) GormDataType() string { return "string" }

func (m Msisdn) Value() (driver.Value, error) {
	if m == "" {
		return "", nil
	}
	if pii.Reference(string(m)) {
		return string(m), nil
	}
	if msisdnBox == nil {
		return nil, errNoMsisdnKey
	}
	return msisdnBox.Seal(string(m))
}

func (m *Msisdn) Scan(v any) error {
	var s string
	switch v := v.(type) {
	case nil:
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("phone number: unexpected %T", v)
	}
	if !pii.Sealed(s) { // empty, a reference, or stored before numbers were encrypted
		*m = Msisdn(s)
		return nil
	}
	if msisdnBox == nil {
		return errNoMsisdnKey
	}
	plain, err := msisdnBox.Open(s)
	*m = Msisdn(plain)
	return err
}
