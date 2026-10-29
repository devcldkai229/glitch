-- +goose Up
CREATE TABLE subscription.invoices (
    id               uuid PRIMARY KEY,
    subscriber_type  text NOT NULL,
    subscriber_id    uuid NOT NULL,
    subscription_id  uuid NOT NULL REFERENCES subscription.subscriptions (id),
    invoice_number   varchar(50) NOT NULL,
    status           text NOT NULL,
    period_start     timestamptz NOT NULL,
    period_end       timestamptz NOT NULL,
    subtotal_minor   bigint NOT NULL,
    tax_minor        bigint NOT NULL,
    total_minor      bigint NOT NULL,
    currency         char(3) NOT NULL,
    issued_at        timestamptz,
    due_at           timestamptz,
    paid_at          timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_invoices_subscriber_type CHECK (
        subscriber_type IN ('USER', 'COMMUNITY')
    ),
    CONSTRAINT chk_invoices_status CHECK (
        status IN ('DRAFT', 'ISSUED', 'PAID', 'VOID')
    ),
    CONSTRAINT chk_invoices_subtotal_minor CHECK (subtotal_minor >= 0),
    CONSTRAINT chk_invoices_tax_minor CHECK (tax_minor >= 0),
    CONSTRAINT chk_invoices_total_minor CHECK (total_minor >= 0),
    CONSTRAINT chk_invoices_total CHECK (total_minor = subtotal_minor + tax_minor)
);

CREATE UNIQUE INDEX uq_invoices_invoice_number ON subscription.invoices (invoice_number);

CREATE INDEX idx_invoices_subscriber_issued
    ON subscription.invoices (subscriber_id, issued_at DESC);

CREATE TABLE subscription.invoice_lines (
    id               uuid PRIMARY KEY,
    invoice_id       uuid NOT NULL REFERENCES subscription.invoices (id),
    feature_key      text,
    description      text,
    quantity         numeric(20, 6) NOT NULL,
    unit_price_minor bigint NOT NULL,
    amount_minor     bigint NOT NULL,
    source_usage_key text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1,
    CONSTRAINT uq_invoice_lines_invoice_source_usage UNIQUE (invoice_id, source_usage_key)
);

CREATE TABLE subscription.payment_simulator_events (
    id               uuid PRIMARY KEY,
    invoice_id       uuid NOT NULL REFERENCES subscription.invoices (id),
    event_key        uuid NOT NULL,
    simulated_status text NOT NULL,
    simulated_at     timestamptz NOT NULL,
    reason_code      text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_payment_simulator_events_event_key UNIQUE (event_key),
    CONSTRAINT chk_payment_simulator_events_status CHECK (
        simulated_status IN ('PENDING', 'SUCCEEDED', 'FAILED')
    )
);

CREATE INDEX idx_payment_simulator_events_invoice_id
    ON subscription.payment_simulator_events (invoice_id);

-- +goose Down
DROP TABLE IF EXISTS subscription.payment_simulator_events;
DROP TABLE IF EXISTS subscription.invoice_lines;
DROP TABLE IF EXISTS subscription.invoices;
