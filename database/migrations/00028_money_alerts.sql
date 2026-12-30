-- +goose Up
CREATE TABLE jarvis_budgets (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 paise bigint NOT NULL CHECK(paise BETWEEN 1 AND 999999999)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON jarvis_budgets TO agentos_api;

ALTER TABLE jarvis_expenses ADD COLUMN category text GENERATED ALWAYS AS (
 CASE
 WHEN label ~* '\m(food|lunch|dinner|breakfast|tea|coffee|restaurant|snacks?|groceries|grocery|swiggy|zomato)\M' THEN 'food'
 WHEN label ~* '\m(transport|travel|train|metro|taxi|bus|uber|ola|cab|fuel|petrol|flight)\M' THEN 'transport'
 WHEN label ~* '\m(rent|bills?|electricity|recharge|wifi|internet|utilities)\M' THEN 'bills'
 WHEN label ~* '\m(health|medical|hospital|doctor|medicines?|gym|pharmacy)\M' THEN 'health'
 WHEN label ~* '\m(education|books?|course|college|tuition)\M' THEN 'education'
 WHEN label ~* '\m(entertainment|movies?|netflix|spotify|games?)\M' THEN 'entertainment'
 WHEN label ~* '\m(shopping|amazon|flipkart|shoes|clothes)\M' THEN 'shopping'
 ELSE 'other' END
) STORED;

CREATE TABLE jarvis_price_watches (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 product text NOT NULL CHECK(length(product) BETWEEN 2 AND 80),
 next_check timestamptz NOT NULL DEFAULT now(),
 amazon text NOT NULL DEFAULT '', flipkart text NOT NULL DEFAULT '',
 amazon_price int NOT NULL DEFAULT 0, flipkart_price int NOT NULL DEFAULT 0,
 notice text NOT NULL DEFAULT '',
 UNIQUE(user_id,product)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON jarvis_price_watches TO agentos_api;
-- +goose Down
DROP TABLE jarvis_price_watches;
ALTER TABLE jarvis_expenses DROP COLUMN category;
DROP TABLE jarvis_budgets;
