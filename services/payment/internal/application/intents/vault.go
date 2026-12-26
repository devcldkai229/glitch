package intents

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/domain/card"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Card form errors (each names the field the form highlights).
var (
	ErrCardNumber = errors.New("intents: invalid card number")
	ErrCardExpiry = errors.New("intents: card expired or invalid expiry")
	ErrCardCVC    = errors.New("intents: invalid security code")
	ErrCardHolder = errors.New("intents: invalid holder name")
	ErrNoVault    = errors.New("intents: card vault not configured")
)

// Holders whose cards the vault keeps.
var holderTypes = map[string]bool{"USER": true, "COMMUNITY": true}

// AddMethodInput is the card form an owner passes through once (the number
// and CVC are used here and never stored or logged).
type AddMethodInput struct {
	HolderType string
	HolderID   uuid.UUID
	Card       card.Input
}

func (s *Service) vault() error {
	if s.Vault == nil || len(s.FingerprintKey) < 16 {
		return ErrNoVault
	}
	return nil
}

// AddMethod validates and saves a card for a holder (GL-ADR-059). Saving
// the same card again returns the saved one (created=false): a retried
// request never fails as a duplicate.
func (s *Service) AddMethod(ctx context.Context, in AddMethodInput) (ports.PaymentMethod, bool, error) {
	if err := s.vault(); err != nil {
		return ports.PaymentMethod{}, false, err
	}
	if !holderTypes[in.HolderType] || in.HolderID == uuid.Nil {
		return ports.PaymentMethod{}, false, fmt.Errorf("%w: holder_type and holder_id are required", ErrInvalid)
	}
	c, err := card.Check(in.Card, s.FingerprintKey, s.now())
	switch {
	case errors.Is(err, card.ErrNumber):
		return ports.PaymentMethod{}, false, ErrCardNumber
	case errors.Is(err, card.ErrExpiry):
		return ports.PaymentMethod{}, false, ErrCardExpiry
	case errors.Is(err, card.ErrCVC):
		return ports.PaymentMethod{}, false, ErrCardCVC
	case errors.Is(err, card.ErrHolder):
		return ports.PaymentMethod{}, false, ErrCardHolder
	case err != nil:
		return ports.PaymentMethod{}, false, err
	}
	m, created, err := s.Vault.AddMethod(ctx, ports.PaymentMethod{
		ID: uuid.Must(uuid.NewV7()), HolderType: in.HolderType, HolderID: in.HolderID,
		Brand: string(c.Brand), Last4: c.Last4, ExpMonth: c.ExpMonth, ExpYear: c.ExpYear, Holder: c.Holder,
		Fingerprint: c.Fingerprint, ChargeBehavior: string(c.Behavior), CreatedAt: s.now(),
	})
	if errors.Is(err, ports.ErrConflict) {
		return ports.PaymentMethod{}, false, ErrConflict
	}
	return m, created, err
}

// ListMethods lists a holder's saved cards.
func (s *Service) ListMethods(ctx context.Context, holderType string, holderID uuid.UUID) ([]ports.PaymentMethod, error) {
	if err := s.vault(); err != nil {
		return nil, err
	}
	if !holderTypes[holderType] || holderID == uuid.Nil {
		return nil, fmt.Errorf("%w: holder_type and holder_id are required", ErrInvalid)
	}
	return s.Vault.ListMethods(ctx, holderType, holderID)
}

// GetMethod reads one ACTIVE card (the owner checks it is its holder's).
func (s *Service) GetMethod(ctx context.Context, id uuid.UUID) (ports.PaymentMethod, error) {
	if err := s.vault(); err != nil {
		return ports.PaymentMethod{}, err
	}
	m, err := s.Vault.GetMethod(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return m, ErrNotFound
	}
	return m, err
}

// RemoveMethod removes a card.
func (s *Service) RemoveMethod(ctx context.Context, id uuid.UUID) error {
	if err := s.vault(); err != nil {
		return err
	}
	if err := s.Vault.RemoveMethod(ctx, id, s.now()); errors.Is(err, ports.ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// SetDefaultMethod picks the card used for renewals.
func (s *Service) SetDefaultMethod(ctx context.Context, id uuid.UUID) error {
	if err := s.vault(); err != nil {
		return err
	}
	if err := s.Vault.SetDefaultMethod(ctx, id, s.now()); errors.Is(err, ports.ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// EraseHolder removes every saved card of a holder (account erasure).
func (s *Service) EraseHolder(ctx context.Context, holderType string, holderID uuid.UUID) (int64, error) {
	if err := s.vault(); err != nil {
		return 0, err
	}
	if !holderTypes[holderType] || holderID == uuid.Nil {
		return 0, fmt.Errorf("%w: holder_type and holder_id are required", ErrInvalid)
	}
	return s.Vault.EraseHolder(ctx, holderType, holderID, s.now())
}
