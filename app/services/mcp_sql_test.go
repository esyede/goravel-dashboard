package services

import (
	"reflect"
	"testing"

	"github.com/goravel/mysql"
	"github.com/goravel/postgres"
	"github.com/goravel/sqlite"
)

var sqlDrivers = []string{postgres.Name, mysql.Name, sqlite.Name}

func TestPlainReadsPass(t *testing.T) {
	for _, query := range []string{
		"SELECT id, email FROM users WHERE email LIKE '%@example.com' ORDER BY id LIMIT 5",
		"SELECT * FROM users",
		"SELECT u.*, t.name FROM users u JOIN teams t ON t.owner_id = u.id",
		"SELECT status, count(*), sum(amount) FROM invoices GROUP BY status HAVING count(*) > 1",
		"WITH paid AS (SELECT team_id, amount FROM invoices WHERE status = 'paid') SELECT team_id, sum(amount) FROM paid GROUP BY team_id",
		"SELECT id FROM teams WHERE id IN (SELECT team_id FROM team_user) UNION SELECT id FROM teams",
		"SELECT lower(name) AS name, coalesce(paid_at, due_at) FROM invoices",
		"SELECT t.name, count(*) FROM teams t JOIN users u ON u.id = t.owner_id WHERE u.name LIKE 'T%' GROUP BY t.name",
		"SELECT name FROM users UNION SELECT name FROM teams",
		"SELECT id, name FROM users UNION SELECT id, team_name FROM invoices",
	} {
		for _, driver := range sqlDrivers {
			if reason := checkSQL(query, driver); reason != "" {
				t.Errorf("%s on %s: %s", query, driver, reason)
			}
		}
	}
}

func TestWritesAndSideDoorsAreRefused(t *testing.T) {
	for _, query := range []string{
		"DELETE FROM users",
		"UPDATE users SET name = 'x'",
		"SELECT 1; DELETE FROM users",
		"WITH gone AS (DELETE FROM users RETURNING id) SELECT id FROM gone",
		"SELECT id FROM users FOR UPDATE",
		"SELECT id INTO OUTFILE '/tmp/x' FROM users",
		"SELECT * INTO copy FROM users",
		"SELECT pg_read_file('/etc/passwd')",
		"SELECT query_to_xml('select token_hash from api_tokens', true, true, '')",
		"SELECT table_to_xml('sessions', true, true, '')",
		"SELECT load_file('/etc/passwd')",
		"SELECT sleep(100)",
		"SELECT current_setting('server_version')",
		"SELECT * FROM generate_series(1, 10)",
		"SELECT * FROM public.users",
		"SELECT * FROM information_schema.columns",
	} {
		assertRefusedEverywhere(t, query)
	}
}

func TestSecretsCannotBeNamedRenamedOrReadWhole(t *testing.T) {
	for _, query := range []string{
		"SELECT token_hash FROM api_tokens",
		`SELECT "token_hash" AS x FROM api_tokens`,
		"SELECT substr(totp_secret, 1, 4) FROM users",
		"SELECT id FROM api_tokens WHERE token_hash LIKE 'a%'",
		"SELECT id AS token_hash FROM users",
		"SELECT * FROM sessions",
		"SELECT id FROM cache",
		"SELECT row_to_json(u) FROM users u",
		"SELECT to_json(u.*) FROM users u",
		"SELECT x.a FROM (SELECT * FROM users) AS x(a, b, c)",
		"WITH x(a, b) AS (SELECT id, name FROM users) SELECT a FROM x",
		"SELECT 1 AS id, 2 AS name UNION ALL SELECT * FROM users",
		"SELECT id FROM users WHERE id = @x",
		"SELECT upper(name) FROM users",
		"SELECT name AS who FROM users",
		"SELECT concat(name, '') AS label FROM teams",
		"WITH x AS (SELECT name AS n FROM users) SELECT n FROM x",
		"SELECT json_extract(properties, '$.customer_name') AS v FROM activity_logs",
		"SELECT id, 'x' AS label FROM users UNION SELECT id, name FROM teams",
	} {
		assertRefusedEverywhere(t, query)
	}
	if reason := checkSQL("SELECT u FROM users u", postgres.Name); reason == "" {
		t.Error("a whole row should be refused on Postgres")
	}
}

func assertRefusedEverywhere(t *testing.T, query string) {
	t.Helper()
	for _, driver := range sqlDrivers {
		if checkSQL(query, driver) == "" {
			t.Errorf("%s should be refused on %s", query, driver)
		}
	}
}

func TestResultsHideSecretsAndMaskPeople(t *testing.T) {
	cases := []struct {
		key  string
		in   any
		want any
	}{
		{"token_hash", "abc", mcpHidden},
		{"totp_secret", nil, nil},
		{"email", "taylor@example.com", "t***@example.com"},
		{"x", "mail taylor@example.com now", "mail t***@example.com now"},
		{"name", "Taylor Otwell", "T*** O***"},
		{"plan_name", "Pro", "Pro"},
		{"ip", "203.0.113.7", "203.0.113.x"},
		{"anything", "203.0.113.7", "203.0.113.x"},
		{"contact", "081234567890", "0812******90"},
		{
			"properties", `{"customer_name":"Budi","customer_phone":"+628123456789","signature":"s","amount":5}`,
			map[string]any{"customer_name": "B***", "customer_phone": "+628*******89", "signature": mcpHidden, "amount": float64(5)},
		},
	}
	for _, c := range cases {
		if got := maskValue(c.key, c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("maskValue(%q, %v) = %v, want %v", c.key, c.in, got, c.want)
		}
	}
}

func TestEachDatabaseOwnReadsPass(t *testing.T) {
	cases := map[string][]string{
		postgres.Name: {
			"SELECT date_trunc('month', created_at) AS month, count(*) FROM invoices GROUP BY 1 ORDER BY 1",
			"SELECT id, properties->>'plan' AS plan, created_at::date FROM activity_logs WHERE created_at > now() - interval '7 days'",
			"SELECT team_id, amount, rank() OVER (PARTITION BY team_id ORDER BY amount DESC) FROM invoices",
		},
		mysql.Name: {
			"SELECT date_format(created_at, '%Y-%m') AS month, count(*) FROM invoices GROUP BY month",
			"SELECT id, json_unquote(json_extract(properties, '$.plan')) AS plan FROM activity_logs WHERE created_at > now() - INTERVAL 7 DAY",
			"SELECT team_id, amount, rank() OVER (PARTITION BY team_id ORDER BY amount DESC) FROM invoices",
		},
		sqlite.Name: {
			"SELECT strftime('%Y-%m', created_at) AS month, count(*) FROM invoices GROUP BY month",
			"SELECT id, json_extract(properties, '$.plan') AS plan_code FROM activity_logs WHERE created_at > datetime('now', '-7 days')",
			"SELECT team_id, amount, rank() OVER (PARTITION BY team_id ORDER BY amount DESC) FROM invoices",
			"SELECT CASE WHEN status = 'paid' THEN 1 ELSE 0 END AS paid FROM invoices",
		},
	}
	for driver, queries := range cases {
		for _, query := range queries {
			if reason := checkSQL(query, driver); reason != "" {
				t.Errorf("%s on %s: %s", query, driver, reason)
			}
		}
	}
}

func TestMysqlCommentsAndHiddenContactsAreRefused(t *testing.T) {
	for _, query := range []string{
		"SELECT id /*M! , token_hash */ FROM api_tokens",
		"SELECT id /*!99999 , token_hash */ FROM api_tokens",
	} {
		if checkSQL(query, mysql.Name) == "" {
			t.Errorf("%s should be refused", query)
		}
	}
	for _, query := range []string{
		"SELECT replace(email, '@', ' ') AS x FROM users",
		"SELECT replace(ip, '.', ' ') AS x FROM user_devices",
	} {
		assertRefusedEverywhere(t, query)
	}
	for _, key := range []string{"email", "ip"} {
		if got := maskValue(key, "taylor example 203"); got == "taylor example 203" {
			t.Errorf("%s not masked", key)
		}
	}
}
