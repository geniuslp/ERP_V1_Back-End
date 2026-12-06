-- 093: Memo PD approval (page 3.2): who / when it was approved, the reject reason, and the page path of the menu.
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS approved_by    BIGINT REFERENCES public.users(id);
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS approved_at    TIMESTAMP;
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS reject_reason  VARCHAR(500);

UPDATE public.menus SET menu_path = '/memo-pd/approval', updated_at = now()
WHERE menu_code = 'MENU_MEMO_PD_APPROVAL' AND menu_path IS DISTINCT FROM '/memo-pd/approval';
