-- Wallets, coin top-ups (with their payment intents), daily grants, finished
-- broadcasts and the gifts sent in them. Double entry: every ledger
-- transaction sums to zero and nobody spends more than they hold.
BEGIN;
CREATE TEMP TABLE buyer ON COMMIT DROP AS
  SELECT u.id AS user_id, u.created_at, random() AS x FROM identity.user_profiles u
  WHERE u.status = 'ACTIVE' AND NOT EXISTS (SELECT 1 FROM commerce.wallet_accounts w WHERE w.owner_id = u.id) AND random() < :wallet_p;
INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose, created_at, updated_at)
  SELECT pg_temp.u7(created_at), 'USER', user_id, 'FLARE_CREDIT', 'SPENDABLE', created_at, created_at FROM buyer;
CREATE TEMP TABLE w ON COMMIT DROP AS
  SELECT w.id AS account_id, b.* FROM buyer b JOIN commerce.wallet_accounts w ON w.owner_id = b.user_id AND w.purpose = 'SPENDABLE';
CREATE UNIQUE INDEX ON w (user_id);
ANALYZE w;

-- Daily grants (100 coins), 1-6 days each.
CREATE TEMP TABLE g ON COMMIT DROP AS
  SELECT DISTINCT ON (user_id, d) pg_temp.u7(at) AS id, user_id, account_id, at, d
  FROM (SELECT w.user_id, w.account_id, x.at, x.at::date AS d FROM w, generate_series(1, 1 + abs(hashtext('g' || w.user_id::text)) % 6) n,
        LATERAL (SELECT now() - interval '60 days' * random() AS at WHERE n > 0) x WHERE x.at > w.created_at) s;
INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash, created_at)
  SELECT id, 'DAILY_GRANT', id, user_id, 'daily:' || d, sha256(id::text::bytea), at FROM g ON CONFLICT DO NOTHING;
INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
  SELECT pg_temp.u7(g.at), g.id, e.acc, 'FLARE_CREDIT', e.d, g.at
  FROM g JOIN commerce.ledger_transactions t ON t.id = g.id,
  LATERAL (VALUES ('01a2f000-0000-7000-8000-000000000001'::uuid, -100), (g.account_id, 100)) e(acc, d);

-- Top-ups: about 40% of wallet owners, 1-5 orders, 82% paid.
CREATE TEMP TABLE o ON COMMIT DROP AS
  SELECT pg_temp.u7(at) AS id, pg_temp.u7(at) AS tx_id, pg_temp.u7(at) AS intent_id, s.*,
         CASE WHEN x < 0.82 THEN 'PAID' WHEN x < 0.90 THEN 'FAILED' WHEN x < 0.96 THEN 'CANCELLED' ELSE 'EXPIRED' END AS state,
         CASE WHEN method = 'CARD' THEN (ARRAY['VISA','MASTERCARD','JCB'])[1 + floor(random() * 3)::int] END AS brand
  FROM (SELECT w.user_id, w.account_id, pg_temp.after(greatest(w.created_at, now() - interval '300 days')) AS at,
               (ARRAY[30,30,70,70,70,350,350,700,1400,3500])[1 + floor(random() * 10)::int] AS coins,
               CASE WHEN random() < 0.6 THEN 'PAYOS' ELSE 'CARD' END AS method, random() AS x, row_number() OVER () AS n
        FROM w, generate_series(1, 1 + abs(hashtext('o' || w.user_id::text)) % 5) WHERE w.x < 0.4) s;
INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash, created_at)
  SELECT tx_id, 'TOP_UP', id, user_id, 'topup:' || id, sha256(id::text::bytea), at FROM o WHERE state = 'PAID';
INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
  SELECT pg_temp.u7(o.at), o.tx_id, e.acc, 'FLARE_CREDIT', e.d, o.at
  FROM o, LATERAL (VALUES ('01a2f000-0000-7000-8000-000000000003'::uuid, -o.coins), (o.account_id, o.coins)) e(acc, d) WHERE o.state = 'PAID';
INSERT INTO commerce.topup_orders (id, user_id, package_code, coins, amount_vnd, method, state, idempotency_key, request_hash, card_brand,
    card_last4, ledger_transaction_id, paid_at, created_at, updated_at, payment_intent_id)
  SELECT id, user_id, 'coin-' || coins, coins, coins * 380, method, state, 'seed:' || id, sha256(id::text::bytea), brand,
         CASE WHEN method = 'CARD' THEN '4242' END, CASE WHEN state = 'PAID' THEN tx_id END, CASE WHEN state = 'PAID' THEN at END, at, at, intent_id
  FROM o;
INSERT INTO payment.payment_intents (id, owner, owner_ref, payer_id, amount_minor, method, description, state, card_brand, card_last4,
    failure_code, purpose, created_at, updated_at)
  SELECT intent_id, 'commerce', id::text, user_id, coins * 380, method, 'GLITCH COIN ' || coins,
         CASE state WHEN 'PAID' THEN 'SUCCEEDED' ELSE state END, brand, CASE WHEN method = 'CARD' THEN '4242' END,
         CASE WHEN state = 'FAILED' THEN (ARRAY['card_declined','insufficient_funds'])[1 + floor(random() * 2)::int] END, 'TOPUP', at, at
  FROM o;
INSERT INTO payment.intent_transitions (intent_id, from_state, to_state, source, created_at)
  SELECT intent_id, NULL, 'PENDING', 'api', at FROM o
  UNION ALL
  SELECT intent_id, 'PENDING', CASE state WHEN 'PAID' THEN 'SUCCEEDED' ELSE state END,
         CASE WHEN method = 'PAYOS' THEN 'webhook' ELSE 'api' END, at + interval '40 seconds' FROM o;

-- Subscriptions: cards saved in the Payment vault, one intent per payment attempt.
INSERT INTO payment.payment_methods (id, holder_type, holder_id, kind, brand, last4, exp_month, exp_year, holder_name, fingerprint,
    charge_behavior, is_default, status, created_at, updated_at)
  SELECT id, subscriber_type, subscriber_id, 'CARD', CASE WHEN brand IN ('VISA','MASTERCARD','AMEX','JCB','NAPAS') THEN brand ELSE 'UNKNOWN' END,
         last4, exp_month, exp_year, holder_name, fingerprint, charge_behavior, is_default, status, created_at, updated_at
  FROM subscription.payment_methods
ON CONFLICT DO NOTHING;
INSERT INTO payment.payment_intents (id, owner, owner_ref, payer_id, amount_minor, method, description, state, card_brand, card_last4,
    failure_code, purpose, payment_method_id, created_at, updated_at)
  SELECT pg_temp.u7(a.created_at), 'subscription', a.id::text, a.actor_user_id, greatest(1000, a.amount_minor * 250), 'CARD', 'GLITCH subscription',
         CASE a.status WHEN 'SUCCEEDED' THEN 'SUCCEEDED' ELSE 'FAILED' END, v.brand, v.last4, a.failure_code, 'SUBSCRIPTION', v.id, a.created_at, a.updated_at
  FROM subscription.payment_attempts a JOIN payment.payment_methods v ON v.id = a.payment_method_id
  WHERE a.status IN ('SUCCEEDED', 'FAILED') AND a.actor_user_id IS NOT NULL
ON CONFLICT DO NOTHING;

-- Finished live broadcasts of owners and active people (synthetic = true).
CREATE TEMP TABLE b ON COMMIT DROP AS
  SELECT pg_temp.u7(at) AS id, s.* FROM (
    SELECT u.id AS host, pg_temp.after(greatest(u.created_at, now() - interval '120 days')) AS at,
           (ARRAY['Tám chuyện tối muộn','Chơi game cùng nhau','Vẽ live nghe nhạc','Hỏi đáp cuối tuần','Nấu ăn cùng mình','Học cùng nhau 2 tiếng',
                  'Review đồ mới','Cover guitar','Late night chat','Build with me','Chill & code','Đọc sách chung','Phản ứng trailer mới',
                  'Leo rank tới sáng','Kể chuyện ma'])[1 + floor(random() * 15)::int] || ' #' || (1 + floor(random() * 60)::int) AS title,
           interval '20 minutes' + interval '160 minutes' * random() AS len, floor(5 + 800 * power(random(), 3))::int AS peak
    FROM identity.user_profiles u, generate_series(1, 1 + abs(hashtext('b' || u.id::text)) % 3) WHERE u.status = 'ACTIVE' AND u.profile_visibility = 'PUBLIC' AND random() < :host_p) s;
INSERT INTO broadcast.broadcasts (id, host_user_id, origin_type, title, audience, discoverable, state, generation, stream_key, started_at, live_at,
    ended_at, end_reason, peak_viewers, synthetic, created_at, updated_at)
  SELECT id, host, 'PERSONAL', title, 'PUBLIC', true, 'ENDED', 1, 'seed' || replace(id::text, '-', ''), at, at + interval '10 seconds',
         at + len, 'HOST_ENDED', peak, true, at, at + len FROM b;

-- Gifts: a wallet's spend, in order, never passes what it was credited.
CREATE TEMP TABLE bal ON COMMIT DROP AS
  SELECT w.account_id, w.user_id, sum(e.delta_units) AS coins, max(e.created_at) AS last_at, row_number() OVER () AS n
  FROM w JOIN commerce.ledger_entries e ON e.account_id = w.account_id GROUP BY 1, 2;
CREATE TEMP TABLE cat ON COMMIT DROP AS
  SELECT *, row_number() OVER (ORDER BY price_units) AS k, count(*) OVER () AS total FROM commerce.gift_definitions
  WHERE state = 'ACTIVE' AND name NOT LIKE 'E2E%';
CREATE TEMP TABLE bn ON COMMIT DROP AS SELECT *, row_number() OVER (ORDER BY at) AS k, count(*) OVER () AS total FROM b;
CREATE TEMP TABLE gs ON COMMIT DROP AS
  SELECT *, pg_temp.u7(at) AS id, pg_temp.u7(at) AS tx_id FROM (
    SELECT s.*, sum(total_units) OVER (PARTITION BY account_id ORDER BY at, r) AS running FROM (
      SELECT bal.account_id, bal.user_id, bal.coins, bn.id AS broadcast_id, bn.host, c.id AS gift_id, c.price_revision, c.price_units,
             c.effect_item_id, c.effect_revision, q.qty, c.price_units * q.qty AS total_units,
             greatest(bal.last_at + interval '5 minutes', now() - interval '20 days' * random()) AS at, random() AS r
      FROM (SELECT bal.*, 1 + floor(random() * bt.n)::int AS bk, 1 + floor(power(random(), 2) * ct.n)::int AS ck
            FROM bal CROSS JOIN LATERAL generate_series(1, 1 + abs(hashtext('s' || bal.user_id::text)) % 5), (SELECT count(*) n FROM b) bt, (SELECT count(*) n FROM cat) ct) bal
      JOIN bn ON bn.k = bal.bk JOIN cat c ON c.k = bal.ck, LATERAL (SELECT (ARRAY[1,1,1,2,3,5])[1 + floor(random() * 6)::int] AS qty WHERE bal.ck > 0) q
      WHERE bn.host <> bal.user_id) s) t
  WHERE running <= coins AND at < now();
INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash, created_at)
  SELECT tx_id, 'GIFT_SEND', id, user_id, 'seed-gift:' || id, sha256(id::text::bytea), at FROM gs;
INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
  SELECT pg_temp.u7(gs.at), gs.tx_id, e.acc, 'FLARE_CREDIT', e.d, gs.at
  FROM gs, LATERAL (VALUES (gs.account_id, -gs.total_units), ('01a2f000-0000-7000-8000-000000000002'::uuid, gs.total_units)) e(acc, d);
INSERT INTO commerce.gift_sends (id, sender_id, recipient_id, broadcast_id, generation, gift_id, price_revision, quantity, unit_price, total_units,
    ledger_transaction_id, created_at, updated_at, effect_item_id, effect_revision)
  SELECT id, user_id, host, broadcast_id, 1, gift_id, price_revision, qty, price_units, total_units, tx_id, at, at, effect_item_id, effect_revision FROM gs;
UPDATE commerce.wallet_accounts a SET balance_cache = s.v, updated_at = now(), version = version + 1
  FROM (SELECT e.account_id, sum(e.delta_units) AS v FROM commerce.ledger_entries e JOIN w ON w.account_id = e.account_id GROUP BY 1) s
  WHERE a.id = s.account_id;
COMMIT;
