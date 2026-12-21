-- PR lines opened from a Memo PD remember WHICH Memo PD item they took, so the PR page's
-- "Memo Reference > Production" list can hide a Memo PD once every item is on a live PR.
ALTER TABLE public.purchase_request_line
    ADD COLUMN IF NOT EXISTS memo_pd_item_id BIGINT REFERENCES public.memo_pd_item(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_prl_memo_pd_item
    ON public.purchase_request_line (memo_pd_item_id) WHERE memo_pd_item_id IS NOT NULL;

-- Best-effort backfill for PRs already opened from a Memo PD (their lines were copied by material code only):
-- link when, inside that PR / Memo PD, the material code identifies exactly one line on each side.
UPDATE public.purchase_request_line prl
   SET memo_pd_item_id = i.id
  FROM public.purchase_request pr
  JOIN public.memo_pd_item i ON i.memo_pd_id = pr.memo_pd_id
 WHERE prl.pr_id = pr.id
   AND pr.memo_pd_id IS NOT NULL
   AND prl.memo_pd_item_id IS NULL
   AND i.mat_code IS NOT NULL AND i.mat_code <> '' AND i.mat_code = prl.mat_code
   AND (SELECT count(*) FROM public.memo_pd_item x WHERE x.memo_pd_id = pr.memo_pd_id AND x.mat_code = prl.mat_code) = 1
   AND (SELECT count(*) FROM public.purchase_request_line y WHERE y.pr_id = pr.id AND y.mat_code = prl.mat_code) = 1;
