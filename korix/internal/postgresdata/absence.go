package postgresdata

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/dataseed"
	"strings"
)

// VerifyAbsentIdentities proves planned synthetic primary keys do not already
// exist. It does not mutate or replace the independent original-row oracle.
func VerifyAbsentIdentities(c context.Context, p dataseed.Prepared, x Exec) (bool, error) {
	if x == nil {
		return false, errors.New("fixed executor required")
	}
	if e := checked(p); e != nil {
		return false, e
	}
	var sql strings.Builder
	sql.WriteString("BEGIN READ ONLY; SET LOCAL statement_timeout='3000ms'; SET LOCAL standard_conforming_strings=on;\n")
	n := 0
	for _, t := range p.Fixture.Tables {
		for _, row := range t.Rows {
			parts := []string{}
			for i, col := range t.Columns {
				if col.PrimaryKey {
					parts = append(parts, ident(col.Name)+" IS NOT DISTINCT FROM "+literal(row[i]))
				}
			}
			if len(parts) == 0 {
				return false, errors.New("primary key required")
			}
			fmt.Fprintf(&sql, "SELECT count(*) FROM public.%s WHERE %s;\n", ident(t.Name), strings.Join(parts, " AND "))
			n++
		}
	}
	sql.WriteString("COMMIT;")
	out, e := x(c, sql.String())
	if e != nil || len(out) > 4096 {
		return false, errors.New("fresh identity absence unobservable")
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != n || n < 1 {
		return false, errors.New("fresh absence evidence malformed")
	}
	absent := true
	for _, v := range lines {
		if v == "1" {
			absent = false
		} else if v != "0" {
			return false, errors.New("fresh absence count invalid")
		}
	}
	return absent, nil
}
