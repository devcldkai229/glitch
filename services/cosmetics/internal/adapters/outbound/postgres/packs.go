package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// PackOffer implements ports.Store (GL-ADR-057).
func (s *Store) PackOffer(ctx context.Context, slug string, userID uuid.UUID) (ports.PackOffer, error) {
	var o ports.PackOffer
	var price *int64
	var currency string
	err := s.Pool.QueryRow(ctx, `
		SELECT d.slug, d.name_en, d.name_vi, d.status, d.price_minor, coalesce(d.currency, ''),
		       (SELECT count(*) FROM cosmetics.decorated_set_slots ds WHERE ds.set_id = d.id),
		       (SELECT count(*) FROM cosmetics.decorated_set_slots ds
		          JOIN cosmetics.inventory v ON v.item_id = ds.item_id AND v.user_id = $2 WHERE ds.set_id = d.id)
		FROM cosmetics.decorated_sets d WHERE d.slug = $1`, slug, userID).
		Scan(&o.Slug, &o.NameEN, &o.NameVI, &o.Status, &price, &currency, &o.Items, &o.Owned)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ports.ErrNotFound
	}
	if err != nil {
		return o, err
	}
	if price != nil {
		o.Price = &domain.Price{AmountMinor: *price, Currency: currency}
		o.Coins = o.Price.Coins()
	}
	return o, nil
}

// GrantPack implements ports.Store: one transaction, the pack row locked
// (FOR SHARE) so it cannot be unpublished half way; every item granted once
// per order (grant_key), inventory derived in the same transaction.
func (s *Store) GrantPack(ctx context.Context, slug string, userID, orderID uuid.UUID) (int, error) {
	granted := 0
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var setID uuid.UUID
		var status string
		var price *int64
		err := tx.QueryRow(ctx, `SELECT id, status, price_minor FROM cosmetics.decorated_sets WHERE slug = $1 FOR SHARE`, slug).
			Scan(&setID, &status, &price)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		// A grant already made for this order stands even if the pack was
		// retired since (the buyer paid for it); a new order needs it on sale.
		var done int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM cosmetics.grants WHERE grant_key LIKE $1`, "order:"+orderID.String()+":%").Scan(&done); err != nil {
			return err
		}
		if done == 0 && (status != "PUBLISHED" || price == nil || *price <= 0) {
			return ports.ErrInvalid
		}
		rows, err := tx.Query(ctx, `SELECT item_id FROM cosmetics.decorated_set_slots WHERE set_id = $1 ORDER BY slot_key`, setID)
		if err != nil {
			return err
		}
		items, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, item := range items {
			tag, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.grants (id, user_id, item_id, source_type, grant_key)
				VALUES ($1, $2, $3, 'ORDER', $4) ON CONFLICT (grant_key) DO NOTHING`,
				newID(), userID, item, "order:"+orderID.String()+":"+item.String())
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.inventory (user_id, item_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, item); err != nil {
				return err
			}
			granted++
		}
		if granted > 0 {
			diff, _ := json.Marshal(map[string]any{"pack": slug, "order_id": orderID, "items": granted})
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.audit (id, user_id, action, aggregate_id, diff) VALUES ($1, $2, 'grant.order', $3, $4)`,
				newID(), userID, setID, diff); err != nil {
				return err
			}
		}
		return nil
	})
	return granted, err
}
