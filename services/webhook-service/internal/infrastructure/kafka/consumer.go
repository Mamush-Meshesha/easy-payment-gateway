package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"payment-gateway/webhook-service/internal/domain"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"crypto/tls"
	"github.com/segmentio/kafka-go/sasl/scram"
	"os"
)

type PaymentEventConsumer struct {
	reader *kafka.Reader
	repo   domain.WebhookRepository
}

func NewPaymentEventConsumer(brokers []string, topic string, groupID string, repo domain.WebhookRepository) *PaymentEventConsumer {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		Topic:    topic,
		GroupID:  groupID,
		MaxBytes: 10e6,

		Dialer: getKafkaDialerConsumer(),
	})

	return &PaymentEventConsumer{
		reader: r,
		repo:   repo,
	}
}

func (c *PaymentEventConsumer) Start(ctx context.Context) {
	log.Printf("Starting PaymentEventConsumer on topic: %s", c.reader.Config().Topic)
	for {
		select {
		case <-ctx.Done():
			c.reader.Close()
			return
		default:
			m, err := c.reader.ReadMessage(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Printf("Error reading message: %v", err)
				time.Sleep(1 * time.Second)
				continue
			}

			delivery, err := NewDelivery(m.Key, m.Value, time.Now())
			if err != nil {
				log.Printf("Dropped a payment event that cannot be delivered: %v", err)
				continue
			}
			c.store(ctx, delivery)
		}
	}
}

const storeRetryEvery = 2 * time.Second

// store saves the delivery. The message is already committed, so it is tried
// until it works: moving on would lose the merchant's webhook.
func (c *PaymentEventConsumer) store(ctx context.Context, d *domain.Delivery) {
	for {
		_, err := c.repo.IdempotentInsertDelivery(ctx, d) // false: already stored
		if err == nil || ctx.Err() != nil {
			return
		}
		log.Printf("Failed to insert delivery %s, will retry: %v", d.ID, err)
		select {
		case <-ctx.Done():
		case <-time.After(storeRetryEvery):
		}
	}
}

// NewDelivery builds the webhook for one message of payment-service. The message
// key is the event's ID; a repeated message gives the same delivery.
func NewDelivery(key, value []byte, now time.Time) (*domain.Delivery, error) {
	var event domain.PaymentStatusChangedEvent
	if err := json.Unmarshal(value, &event); err != nil {
		return nil, err
	}
	if event.EventType == "" {
		event.EventType = domain.EventStatusChanged
	}
	var paymentID uuid.UUID
	var err error
	if event.QuoteID == "" { // every other event is about a payment
		if paymentID, err = uuid.Parse(event.PaymentID); err != nil {
			return nil, fmt.Errorf("%s: payment id: %w", event.EventType, err)
		}
	}
	merchantID, err := uuid.Parse(event.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("%s: merchant id: %w", event.EventType, err)
	}
	eventID, err := uuid.Parse(string(key))
	if err != nil {
		eventID = uuid.NewSHA1(uuid.NameSpaceOID, value)
	}
	env := event.Environment
	if env == "" {
		env = "LIVE"
	}
	d := &domain.Delivery{
		ID: eventID, Environment: env, EventType: event.EventType, EventVersion: 1, PaymentID: paymentID, MerchantID: merchantID,
		URL:    "", // will be fetched by dispatcher
		Status: domain.StatePending, CreatedAt: now, UpdatedAt: now,
	}
	return d, d.SetPayload(domain.CanonicalDeliveryEnvelope{
		EventID: eventID.String(), EventType: event.EventType, EventVersion: 1,
		PaymentID: event.PaymentID, QuoteID: event.QuoteID, MerchantReference: event.MerchantReference, Status: event.NewStatus,
		Amount: event.Amount, Currency: event.Currency, OccurredAt: event.Timestamp,
		SettlementCurrency: event.SettlementCurrency, SettlementAmount: event.SettlementAmount, FxRate: event.FxRate,
		SettlementStatus: event.SettlementStatus, MerchantAmount: event.MerchantAmount,
	})
}

func getKafkaDialerConsumer() *kafka.Dialer {
	username := os.Getenv("KAFKA_SASL_USERNAME")
	password := os.Getenv("KAFKA_SASL_PASSWORD")
	if username != "" && password != "" {
		mechanism, _ := scram.Mechanism(scramAlgorithm(), username, password)
		return &kafka.Dialer{
			Timeout:       10 * time.Second,
			DualStack:     true,
			SASLMechanism: mechanism,
			TLS:           &tls.Config{MinVersion: tls.VersionTLS12},
		}
	}
	return nil
}
