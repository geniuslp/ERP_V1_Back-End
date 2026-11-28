package handlers

import (
	"fmt"
	"math"

	"github.com/gofiber/fiber/v2"
)

// poCalcLine is the input of one PO line for the server-side totals (Create / Update / EditApproved).
type poCalcLine struct {
	Qty, UnitPrice, Discount float64
	DiscType                 string
	// Discount2: the line's second-round discount in % (ส่วนลด 2), taken from what is left after Discount
	// — stepped / sequential, e.g. 5% then 3% = 100,000 → 95,000 → 92,150 (7.85%, not 8%).
	Discount2 float64
	// Discount3: the third-round discount in % (ส่วนลดที่ 3), taken from what is left after Discount2.
	Discount3 float64
	WhtRate   *float64
}

// poLineCalc is the computed result of one PO line.
//   - discAmt: what is stored in purchase_order_line.line_discount — the line's own discount, plus its
//     Special Discount share when the PO's special discount is averaged into the lines.
//   - stepAmt: the line's second + third-round discounts (ส่วนลดที่ 2 + 3) in baht (step_disc_amt).
//   - specialAlloc: the line's equal share of the Special Discount (special_disc_alloc, averaged or not).
//     VAT / WHT / net are always computed after ALL discounts.
type poLineCalc struct {
	base, discAmt, stepAmt, specialAlloc, afterDisc, vatAmt, whtAmt, net float64
	discType                                                             string
}

// poSpecialDisc is the PO's Special Discount (ลดท้ายบิล), applied after both line discount rounds: a baht
// amount (or a % of what is left) off the total. Avg = spread it equally over every line (it then shows
// inside each line's discount); otherwise it is its own row under the table.
type poSpecialDisc struct {
	Type  string // pct | amt
	Value float64
	Avg   bool
}

type poTotals struct {
	total, discount, step, special, vat, wht, net float64
}

// calcPOLines computes every line and the PO totals. discount = sum of line_discount (so it includes the
// special share when averaged); step = the ส่วนลด 2 total; special = the whole Special Discount
// amount; net = total - line discounts - step - special + VAT - WHT either way.
func calcPOLines(lines []poCalcLine, useDiscount, useVAT, useWHT bool, sp poSpecialDisc) ([]poLineCalc, poTotals, error) {
	calcs := make([]poLineCalc, len(lines))
	var t poTotals
	var afterSteps float64
	for i, l := range lines {
		lc := poLineCalc{base: l.Qty * l.UnitPrice, discType: l.DiscType}
		if lc.discType == "" {
			lc.discType = "pct"
		}
		if useDiscount && l.Discount != 0 {
			if lc.discType == "amt" {
				lc.discAmt = l.Discount
			} else {
				lc.discAmt = lc.base * l.Discount / 100
			}
		}
		// ส่วนลดที่ 2 / 3 have their own checkboxes on the form (they send 0 when off), so they are not gated
		// by use_discount. Sequential: 3 is taken from what is left after 2 (5% then 3% = 7.85%, not 8%).
		for n, p := range []float64{l.Discount2, l.Discount3} {
			if p == 0 {
				continue
			}
			if p < 0 || p > 100 {
				return nil, t, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: ส่วนลดที่ %d ต้องอยู่ระหว่าง 0–100%%", i, n+2))
			}
			lc.stepAmt += round2((lc.base - lc.discAmt - lc.stepAmt) * p / 100)
		}
		calcs[i] = lc
		afterSteps += lc.base - lc.discAmt - lc.stepAmt
	}

	// Special Discount on what is left after the line + stepped discounts, split equally per line
	// (rounded to satang; the last line takes the rounding remainder).
	if sp.Value < 0 {
		return nil, t, fiber.NewError(fiber.StatusBadRequest, "Special Discount ต้องไม่ติดลบ")
	}
	if sp.Value > 0 && len(lines) > 0 {
		special := sp.Value
		if sp.Type == "pct" {
			if sp.Value > 100 {
				return nil, t, fiber.NewError(fiber.StatusBadRequest, "Special Discount (%) ต้องไม่เกิน 100")
			}
			special = afterSteps * sp.Value / 100
		}
		special = round2(special)
		if special > round2(afterSteps) {
			return nil, t, fiber.NewError(fiber.StatusBadRequest, "Special Discount มากกว่ายอดหลังหักส่วนลด")
		}
		share := round2(special / float64(len(lines)))
		for i := range calcs {
			a := share
			if i == len(calcs)-1 {
				a = round2(special - share*float64(len(lines)-1))
			}
			if sp.Avg && calcs[i].base-calcs[i].discAmt-calcs[i].stepAmt-a < -0.005 {
				return nil, t, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
					"Special Discount ที่เฉลี่ยลงรายการที่ %d (%.2f บาท) มากกว่ามูลค่าคงเหลือของรายการนั้น", i+1, a))
			}
			calcs[i].specialAlloc = a
		}
		t.special = special
	}

	for i, l := range lines {
		lc := &calcs[i]
		// Not averaged: the Special Discount comes off the bill total only — the lines stay as they are
		// (their VAT / WHT / net do not include it). Averaged: each line takes its equal share inside its
		// own discount, and its VAT / WHT / net are after that share.
		alloc := lc.specialAlloc
		if sp.Avg {
			lc.discAmt += alloc
		} else {
			lc.specialAlloc = 0
		}
		lc.afterDisc = lc.base - lc.discAmt - lc.stepAmt
		if useVAT {
			lc.vatAmt = lc.afterDisc * 0.07
		}
		if useWHT && l.WhtRate != nil {
			lc.whtAmt = lc.afterDisc * (*l.WhtRate) / 100
			// The bill's WHT is still on the amount after the special discount.
			if !sp.Avg {
				t.wht += (lc.afterDisc - alloc) * (*l.WhtRate) / 100
			}
		}
		lc.net = lc.afterDisc + lc.vatAmt - lc.whtAmt
		t.total += lc.base
		t.discount += lc.discAmt
		t.step += lc.stepAmt
		if sp.Avg {
			t.wht += lc.whtAmt
		}
	}
	t.step = round2(t.step)
	// Net before VAT = total - line discounts - step - special (special is already inside discount when averaged).
	beforeVAT := t.total - t.discount - t.step
	if !sp.Avg {
		beforeVAT -= t.special
	}
	if useVAT {
		t.vat = beforeVAT * 0.07
	}
	t.net = beforeVAT + t.vat - t.wht
	return calcs, t, nil
}

// specialDiscFromReq normalises the request's Special Discount fields.
func specialDiscFromReq(typ *string, value *float64, avg *bool) poSpecialDisc {
	sp := poSpecialDisc{Type: "amt"}
	if typ != nil && *typ == "pct" {
		sp.Type = "pct"
	}
	if value != nil {
		sp.Value = *value
	}
	sp.Avg = avg != nil && *avg
	return sp
}

// avgSpecial is the part of discount_amount that is the averaged Special Discount (0 when not averaged).
func avgSpecial(amount float64, avg bool) float64 {
	if avg {
		return amount
	}
	return 0
}

// applyManualVAT replaces the calculated header VAT with the amount typed by the user (vat_amount_manual) and
// moves net by the difference. nil, or VAT not used, = keep the calculated VAT; the returned value is what to
// store in purchase_order.vat_amount_manual (nil = calculated). Per-line VAT is left as calculated.
func applyManualVAT(t *poTotals, useVAT bool, manual *float64) (*float64, error) {
	if !useVAT || manual == nil {
		return nil, nil
	}
	m := *manual
	if math.IsNaN(m) || math.IsInf(m, 0) || m < 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "ยอด VAT ต้องไม่ติดลบ")
	}
	m = math.Round(m*100) / 100
	t.net += m - t.vat
	t.vat = m
	return &m, nil
}
