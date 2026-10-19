package billing

import (
	"time"

	"github.com/google/uuid"
)

// Invoice is a simulated billing document for a subscription period.
type Invoice struct {
	ID             uuid.UUID
	SubscriberType SubscriberType
	SubscriberID   uuid.UUID
	SubscriptionID uuid.UUID
	InvoiceNumber  string
	Status         InvoiceStatus
	PeriodStart    time.Time
	PeriodEnd      time.Time
	SubtotalMinor  int64
	TaxMinor       int64
	TotalMinor     int64
	Currency       string
	IssuedAt       *time.Time
	DueAt          *time.Time
	PaidAt         *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}

// Line is a single charge line on an invoice.
type Line struct {
	ID             uuid.UUID
	InvoiceID      uuid.UUID
	FeatureKey     *string
	Description    *string
	Quantity       float64
	UnitPriceMinor int64
	AmountMinor    int64
	SourceUsageKey *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}

// PaymentSimulatorEvent is an append-only simulated payment webhook fact.
type PaymentSimulatorEvent struct {
	ID              uuid.UUID
	InvoiceID       uuid.UUID
	EventKey        uuid.UUID
	SimulatedStatus SimulatedPaymentStatus
	SimulatedAt     time.Time
	ReasonCode      *string
	CreatedAt       time.Time
}
