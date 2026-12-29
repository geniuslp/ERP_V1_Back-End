-- 128: supplier currency is picked from BH / USD or typed freely, so the old CHECK ('BH','US' only) goes away.
-- 'US' rows become 'USD', the code the screen offers. Idempotent. Run after 127.

BEGIN;

ALTER TABLE public.supplier DROP CONSTRAINT IF EXISTS supplier_currency_check;

UPDATE public.supplier SET currency = 'USD' WHERE currency = 'US';

COMMIT;
