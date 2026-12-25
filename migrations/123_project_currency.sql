-- 123: currency of the project's contract value (budget_amount) and cost value (cost_amount). Display only: no conversion,
-- the tier / remaining figures still treat the numbers as they are. Idempotent.
ALTER TABLE public.project ADD COLUMN IF NOT EXISTS budget_currency VARCHAR(3) NOT NULL DEFAULT 'THB' CHECK (budget_currency IN ('THB','USD'));
ALTER TABLE public.project ADD COLUMN IF NOT EXISTS cost_currency   VARCHAR(3) NOT NULL DEFAULT 'THB' CHECK (cost_currency IN ('THB','USD'));
