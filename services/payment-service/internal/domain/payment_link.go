package domain

import (
	"time"

	"github.com/google/uuid"
)

type PaymentLinkType string

const (
	LinkTypeSingleUse PaymentLinkType = "SINGLE_USE"
	LinkTypeMultiUse  PaymentLinkType = "MULTI_USE"
)

type PaymentLinkStatus string

const (
	LinkStatusActive    PaymentLinkStatus = "ACTIVE"
	LinkStatusInactive  PaymentLinkStatus = "INACTIVE"
	LinkStatusCompleted PaymentLinkStatus = "COMPLETED"
)

type PaymentLink struct {
	ID          uuid.UUID         `json:"id" gorm:"type:uuid;primary_key"`
	MerchantID  uuid.UUID         `json:"merchantId" gorm:"type:uuid;index;not null"`
	Slug        string            `json:"slug" gorm:"type:varchar(64);uniqueIndex;not null"`
	Title       string            `json:"title" gorm:"type:varchar(255);not null"`
	Description string            `json:"description" gorm:"type:text"`
	Amount      int64             `json:"amount" gorm:"not null;default:0"` // minor units; 0 = open amount
	Currency    string            `json:"currency" gorm:"type:varchar(3);not null;default:'ETB'"`
	LinkType    PaymentLinkType   `json:"linkType" gorm:"type:varchar(20);not null;default:'MULTI_USE'"`
	Status      PaymentLinkStatus `json:"status" gorm:"type:varchar(20);not null;default:'ACTIVE'"`
	ExpiresAt   *time.Time        `json:"expiresAt"`
	RedirectURL string            `json:"redirectUrl" gorm:"type:text"`
	QRCodeData  string            `json:"qrCodeData" gorm:"type:text"`
	Metadata    string            `json:"metadata" gorm:"type:text"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

type CreatePaymentLinkRequest struct {
	Title          string          `json:"title" binding:"required"`
	Description    string          `json:"description"`
	Amount         int64           `json:"amount"` // 0 allows customer to type amount
	Currency       string          `json:"currency" binding:"required,currency"`
	LinkType       PaymentLinkType `json:"linkType"`
	ExpiresInHours int             `json:"expiresInHours"`
	RedirectURL    string          `json:"redirectUrl"`
}

type PaymentLinkRepository interface {
	CreateLink(link *PaymentLink) error
	GetLinkBySlug(slug string) (*PaymentLink, error)
	GetLinkByID(id uuid.UUID) (*PaymentLink, error)
	ListLinks(merchantID uuid.UUID, limit, offset int) ([]PaymentLink, error)
	UpdateLinkStatus(id uuid.UUID, status PaymentLinkStatus) error
}
