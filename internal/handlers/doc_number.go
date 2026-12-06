package handlers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Save-time document numbering for PR / PO / Memo. The number is allocated inside the same
// transaction as the header INSERT via a monthly-reset counter row (UPSERT ... RETURNING). The
// counter row stays locked until commit, so concurrent creates serialize (no duplicates) and a
// rolled-back create gives its number back (no new gaps). Clients never send or reserve numbers.

// monthlyCounterTables is the whitelist of counter tables nextMonthlyNumber may touch; the table
// name is interpolated into SQL, so it must never come from caller input.
var monthlyCounterTables = map[string]bool{
	"pr_number_counter":             true,
	"po_number_counter":             true,
	"memo_number_counter":           true,
	"pc_number_counter":             true,
	"wo_number_counter":             true, // work order (WOYYYYMM-NNNN)
	"ret_number_counter":            true, // PO return (RTYYYYMM-NNNN): its own series, separate from por_number_counter
	"erp_issue_number_counter":      true, // ERP issue ticket (ISSYYYYMM-NNNN)
	"repair_request_number_counter": true, // ใบแจ้งซ่อม (RPYYYYMM-NNNN)
	"memo_pd_number_counter":        true, // Memo PD (PDYYYYMMNNNN)
}

var (
	bangkokLocOnce sync.Once
	bangkokLoc     *time.Location
)

// bangkokNow returns the current time in Asia/Bangkok (fixed +07:00 if tzdata is missing), so
// year_month and the YYMM/YYYYMM text never depend on the server's local timezone.
func bangkokNow() time.Time {
	bangkokLocOnce.Do(func() {
		loc, err := time.LoadLocation("Asia/Bangkok")
		if err != nil {
			loc = time.FixedZone("ICT", 7*60*60)
		}
		bangkokLoc = loc
	})
	return time.Now().In(bangkokLoc)
}

// nextMonthlyNumber increments the counter row for now's year_month (YYYYMM) on tx and returns the
// new sequence. Must be called on the document's own create transaction.
func nextMonthlyNumber(ctx context.Context, tx pgx.Tx, counterTable string, now time.Time) (int64, error) {
	if !monthlyCounterTables[counterTable] {
		return 0, fmt.Errorf("nextMonthlyNumber: counter table %q is not allowed", counterTable)
	}
	var seq int64
	err := tx.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s (year_month, last_seq) VALUES ($1, 1)
		ON CONFLICT (year_month) DO UPDATE SET last_seq = %s.last_seq + 1
		RETURNING last_seq`, counterTable, counterTable), now.Format("200601"),
	).Scan(&seq)
	return seq, err
}

// Formats (no hyphen after the prefix, migration 065 renamed the old rows): PRYYYYMM-NNNN, POYYYYMM-NNNN, MEMPJYYMM-NNNN.
func formatPRNo(now time.Time, seq int64) string {
	return fmt.Sprintf("PR%s-%04d", now.Format("200601"), seq)
}
func formatPONo(now time.Time, seq int64) string {
	return fmt.Sprintf("PO%s-%04d", now.Format("200601"), seq)
}
func formatMemoNo(now time.Time, seq int64) string {
	return fmt.Sprintf("MEMPJ%s-%04d", now.Format("0601"), seq) // MEMPJ + YYMM - NNNN (Memo Project; Memo PD is MEMPD)
}

// Work order: WOYYYYMM-NNNN. Pre-existing rows (WO-YYYY-NNNNNN) are left untouched.
func formatWONo(now time.Time, seq int64) string {
	return fmt.Sprintf("WO%s-%04d", now.Format("200601"), seq)
}

// Petty cash: PC-YYYYMM-NNNN. Pre-existing rows (PC-YYYY-NNNNNN) are left untouched.
func formatPCNo(now time.Time, seq int64) string {
	return fmt.Sprintf("PC-%s-%04d", now.Format("200601"), seq)
}

// PO return: RTYYYYMM-NNNN, from its own monthly ret_number_counter (not por_number_counter).
func formatRTNo(now time.Time, seq int64) string {
	return fmt.Sprintf("RT%s-%04d", now.Format("200601"), seq)
}

// icDocPrefixes is the whitelist for nextICDocNo: IC = PO receive, IS = project ISSUE, TF = project
// TRANSFER. Each prefix has its OWN monthly sequence in doc_number_counter (PK prefix, year_month), so
// the NNNN parts of IS, TF and IC are independent. PO return (RT) is NOT here: it has its own
// counter, see formatRTNo / ret_number_counter. The prefix is only a label — never parse it back to
// decide the document type; use the owning table / doc_type column.
var icDocPrefixes = map[string]bool{"IC": true, "IS": true, "TF": true}

// nextICDocNo allocates the next number from doc_number_counter (this prefix only) for the Bangkok month and returns
// "{PREFIX}YYYYMM-NNNN" (IC / IS / TF). Must run on the document's own create transaction, right before the
// header INSERT and after validation, so a failed save gives the number back.
func nextICDocNo(ctx context.Context, tx pgx.Tx, prefix string) (string, error) {
	if !icDocPrefixes[prefix] {
		return "", fmt.Errorf("nextICDocNo: prefix %q is not allowed", prefix)
	}
	now := bangkokNow()
	ym := now.Format("200601")
	var seq int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO doc_number_counter (prefix, year_month, last_seq) VALUES ($1, $2, 1)
		ON CONFLICT (prefix, year_month) DO UPDATE SET last_seq = doc_number_counter.last_seq + 1
		RETURNING last_seq`, prefix, ym,
	).Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%s-%04d", prefix, ym, seq), nil
}
