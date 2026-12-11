package handlers

import (
	"context"
	"testing"
)

// Picked warehouses limit anyone to those warehouse projects; no pick = every warehouse. Rolled back.
func TestSiteUserWarehouseScope(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	var mine, other, mineWH, otherWH, plain string
	var uid int64
	if err := tx.QueryRow(ctx, `
		SELECT a.project_code, a.warehouse_code, b.project_code, b.warehouse_code
		  FROM project a JOIN project b ON b.warehouse_code <> a.warehouse_code
		 WHERE a.warehouse_code <> '' AND b.warehouse_code <> '' LIMIT 1`).Scan(&mine, &mineWH, &other, &otherWH); err != nil {
		t.Skip("needs two warehouse projects: ", err)
	}
	if err := tx.QueryRow(ctx, `SELECT project_code FROM project WHERE COALESCE(warehouse_code,'') = '' LIMIT 1`).Scan(&plain); err != nil {
		t.Skip("needs a project without a warehouse: ", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO users (username, password_hash, full_name, email, dept_code)
		VALUES ('zz_site_wh', 'x', 'ZZ', 'zz_site_wh@example.test', 'SC') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}

	sees := func(project string, want bool) {
		t.Helper()
		var got bool
		if err := tx.QueryRow(ctx, `SELECT COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false)`,
			uid, project).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("sees %s = %v, want %v", project, got, want)
		}
	}

	pick := func() {
		exec(`INSERT INTO user_warehouse (user_id, warehouse_code) VALUES ($1, $2)`, uid, mineWH)
	}

	// nothing picked: everything
	sees(mine, true)
	sees(other, true)
	sees(plain, true)

	// picked: only that warehouse, other projects untouched
	pick()
	sees(mine, true)
	sees(other, false)
	sees(plain, true)

	// Supply Chain Project also limits ordinary projects to the listed ones
	exec(`UPDATE users SET is_sc_project = true WHERE id = $1`, uid)
	sees(mine, true)
	sees(other, false)
	sees(plain, false)
	exec(`INSERT INTO project_related_person (project_id, user_id) SELECT id, $1 FROM project WHERE project_code IN ($2, $3)`,
		uid, other, plain)
	sees(plain, true)
	sees(other, false) // listed, but not one of the picked warehouses

	// Finance sees every warehouse even with a pick (and the Supply Chain Project tick off)
	exec(`UPDATE users SET is_sc_project = false, dept_code = 'FN' WHERE id = $1`, uid)
	sees(other, true)
	exec(`UPDATE users SET dept_code = 'SC' WHERE id = $1`, uid)
	sees(other, false)
	exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE role_code = 'ROLE_S_FINANCE'`, uid)
	sees(other, true)
	exec(`DELETE FROM user_roles WHERE user_id = $1`, uid)

	exec(`DELETE FROM user_warehouse WHERE user_id = $1`, uid)
	sees(other, true)
}
