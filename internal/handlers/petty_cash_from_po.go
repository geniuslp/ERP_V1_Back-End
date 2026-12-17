package handlers

// pcNotFromPOSQL is true when the petty cash line `lineID` is not ticked "เบิกค่าใช้จ่ายจาก PO" (from_po, migration 115).
// A ticked line only reimburses the person who paid first; the PO carries the project cost.
func pcNotFromPOSQL(lineID string) string {
	return `NOT EXISTS (SELECT 1 FROM petty_cash_requisition_line fp WHERE fp.id = ` + lineID + ` AND fp.from_po)`
}
