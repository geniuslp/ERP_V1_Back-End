package handlers

import (
	"testing"

	"erp-api/internal/models"
)

func TestFindUnitMismatches(t *testing.T) {
	master := map[string]string{"035": "ตร.ม.", "034": "ตัว"}
	reqs := []models.CreateMaterialRequest{
		{UnitCode: "035", UnitName: "ตร.ม."}, // same as master
		{UnitCode: "035", UnitName: "เล่ม"},  // contradicts master
		{UnitCode: "052", UnitName: "รีม"},   // new code, first name wins
		{UnitCode: "052", UnitName: "ด้าม"},  // same new code, different name
		{UnitCode: "034", UnitName: " ตัว "}, // whitespace ignored
		{UnitCode: "034", UnitName: ""},      // empty name not checked
	}
	bad := findUnitMismatches(master, reqs)
	if len(bad) != 2 || bad[0].Index != 1 || bad[0].MasterName != "ตร.ม." || bad[1].Index != 3 || bad[1].MasterName != "รีม" {
		t.Fatalf("unexpected mismatches: %+v", bad)
	}
}
