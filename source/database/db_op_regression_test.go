package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuoteIdent_EscapesEmbeddedQuotes(t *testing.T) {
	assert.Equal(t, `"scripts"`, quoteIdent("scripts"))
	assert.Equal(t, `"my""table"`, quoteIdent(`my"table`))
	assert.Equal(t, "`my``table`", quoteMySQLIdent("my`table"))
}

func TestBuildQuery_DriverAware(t *testing.T) {
	cases := []struct {
		name   string
		driver string
		want   string
	}{
		{"postgres", "postgres", `SELECT "content", "updated_at" FROM "scripts" WHERE "name" = $1`},
		{"pgx", "pgx", `SELECT "content", "updated_at" FROM "scripts" WHERE "name" = $1`},
		{"pgx/v5", "pgx/v5", `SELECT "content", "updated_at" FROM "scripts" WHERE "name" = $1`},
		{"mysql", "mysql", "SELECT `content`, `updated_at` FROM `scripts` WHERE `name` = ?"},
		{"sqlite3", "sqlite3", `SELECT "content", "updated_at" FROM "scripts" WHERE "name" = ?`},
		{"default", "", `SELECT "content", "updated_at" FROM "scripts" WHERE "name" = ?`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, err := buildQuery(&configOptions{driver: tc.driver})
			require.NoError(t, err)
			assert.Equal(t, tc.want, q)
		})
	}
}
