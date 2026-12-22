package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/facades"
	"github.com/goravel/mysql"
	"github.com/goravel/postgres"
)

// sql_query and describe_tables, for MCP tokens allowed to run SQL. A query
// must be one plain SELECT that names no secret column or table and calls
// only common functions; it runs in a read-only transaction that is always
// rolled back, with a time limit. Secrets in the result read [hidden];
// names, email addresses, phone numbers and IP addresses come back masked.

const (
	mcpSQLMax     = 4000
	mcpSQLText    = 1000
	mcpSQLTimeout = 5 * time.Second
	mcpHidden     = "[hidden]"
)

// mcpHiddenTables hold credentials or opaque state, never readable.
var mcpHiddenTables = []string{"sessions", "cache", "cache_locks"}

// mcpSecretColumns may not be named: their values grant access or carry
// what the other tools also leave out.
var mcpSecretColumns = []string{
	"token_hash", "revoke_token_hash", "totp_secret", "recovery_codes", "credential", "payload", "pay_code",
	"checkout_url", "qr_url",
}

// mcpFunctions are the functions a query may call (aggregates, windows,
// conditionals, text, numbers, dates, JSON); anything else (file access,
// running SQL from a string, sleeping, settings) is refused.
var mcpFunctions = strings.Fields(`count sum avg min max string_agg group_concat bool_and bool_or every
	row_number rank dense_rank ntile lag lead first_value last_value percent_rank cume_dist percentile_cont
	percentile_disc coalesce nullif ifnull iif if greatest least lower upper length char_length
	character_length octet_length substr substring trim ltrim rtrim replace concat concat_ws left right lpad
	rpad instr strpos split_part reverse initcap locate round floor ceil ceiling abs mod power sqrt sign trunc
	now current_timestamp current_date current_time localtime localtimestamp date time datetime julianday
	strftime unixepoch date_trunc date_part to_char to_date to_timestamp age date_format year month day
	dayofmonth dayofweek hour minute week quarter from_unixtime unix_timestamp timestampdiff datediff
	date_add date_sub curdate last_day str_to_date make_interval json_extract json_unquote json_value
	json_extract_path_text jsonb_extract_path_text json_array_length jsonb_array_length json_typeof
	jsonb_typeof json_length json_type typeof`)

// sqlItem is one entry of a SELECT list, as the rules need it.
type sqlItem struct {
	star   bool     // * or t.*
	bare   bool     // a plain column, unaliased
	alias  string   // the AS name, lowercased
	header string   // the column name it shows under, when it can be told
	words  []string // column names and string constants inside, lowercased
}

// sqlShape is what a dialect's parser tells the shared rules about a query.
type sqlShape struct {
	problem   string
	names     []string // every table, column, alias, CTE and function name
	functions []string
	relations map[string]bool // tables, CTEs and their aliases
	values    []string        // unqualified names used as values (whole rows, on Postgres)
	selects   [][]sqlItem     // every SELECT list
	unions    [][][]sqlItem   // the branches of each set operation, nil for VALUES
}

func (s *sqlShape) refuse(format string, args ...any) {
	if s.problem == "" {
		s.problem = fmt.Sprintf(format, args...)
	}
}

func (s *sqlShape) relation(name string) {
	if name == "" {
		return
	}
	name = strings.ToLower(name)
	s.relations[name] = true
	s.names = append(s.names, name)
}

func newShape() *sqlShape {
	return &sqlShape{relations: map[string]bool{}}
}

// McpSQLQuery runs args["sql"] and answers its columns and rows, masked.
func McpSQLQuery(args map[string]any) (any, error) {
	query := strings.TrimSpace(strings.TrimRight(argText(args, "sql"), "; \t\n"))
	if query == "" {
		return refuse("Give one SELECT query in `sql`.")
	}
	if len(query) > mcpSQLMax {
		return refuse("The query is longer than %d characters.", mcpSQLMax)
	}
	driver := facades.Orm().Query().Driver()
	if reason := checkSQL(query, driver); reason != "" {
		return refuse("%s", reason)
	}
	maxRows := argLimit(args, 100, 500)

	db, err := facades.Orm().DB()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), mcpSQLTimeout+time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	bounded, err := boundSQL(ctx, tx, query, driver)
	if err != nil {
		return nil, err
	}
	columns, rows, truncated, err := fetchSQL(ctx, tx, bounded, maxRows)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return refuse("The query ran past %d seconds.", int(mcpSQLTimeout.Seconds()))
	}
	if err != nil {
		return refuse("%s", maskFreeText(err.Error()))
	}

	return map[string]any{"columns": columns, "rows": rows, "row_count": len(rows), "truncated": truncated}, nil
}

// McpDescribeTables lists every readable table with its columns, and which
// come back hidden or masked.
func McpDescribeTables(map[string]any) (any, error) {
	tables, err := facades.Schema().GetTables()
	if err != nil {
		return nil, err
	}
	described := map[string][]string{}
	for _, table := range tables {
		if slices.Contains(mcpHiddenTables, table.Name) {
			continue
		}
		columns, err := facades.Schema().GetColumns(table.Name)
		if err != nil {
			return nil, err
		}
		list := []string{}
		for _, column := range columns {
			key := strings.ToLower(column.Name)
			note := ""
			switch {
			case isSecretKey(key):
				note = " (hidden)"
			case isPersonalKey(key):
				note = " (masked)"
			}
			list = append(list, column.Name+" "+strings.ToLower(column.TypeName)+note)
		}
		described[table.Name] = list
	}

	return map[string]any{"tables": described}, nil
}

// boundSQL adds the server's own time limit where one can ride along with
// the query; Postgres takes it for the transaction.
func boundSQL(ctx context.Context, tx *sql.Tx, query, driver string) (string, error) {
	switch driver {
	case postgres.Name:
		_, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", mcpSQLTimeout.Milliseconds()))
		return query, err
	case mysql.Name:
		var version string
		if err := tx.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
			return "", err
		}
		if strings.Contains(strings.ToLower(version), "mariadb") {
			return fmt.Sprintf("SET STATEMENT max_statement_time=%d FOR %s", int(mcpSQLTimeout.Seconds()), query), nil
		}
		if len(query) >= 6 && strings.EqualFold(query[:6], "select") {
			return fmt.Sprintf("SELECT /*+ MAX_EXECUTION_TIME(%d) */%s", mcpSQLTimeout.Milliseconds(), query[6:]), nil
		}
	}

	return query, nil
}

func fetchSQL(ctx context.Context, tx *sql.Tx, query string, maxRows int) ([]string, [][]any, bool, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, false, err
	}
	defer func() { _ = rows.Close() }()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, false, err
	}
	columns := make([]string, len(types))
	for i, column := range types {
		columns[i] = column.Name()
	}
	result := [][]any{}
	for rows.Next() {
		if len(result) == maxRows {
			return columns, result, true, nil
		}
		raw := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range raw {
			pointers[i] = &raw[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, nil, false, err
		}
		row := make([]any, len(columns))
		for i, value := range raw {
			row[i] = maskValue(strings.ToLower(columns[i]), cellValue(value, types[i].DatabaseTypeName()))
		}
		result = append(result, row)
	}

	return columns, result, false, rows.Err()
}

// cellValue turns a driver value into JSON's, whatever its database type.
func cellValue(value any, kind string) any {
	switch v := value.(type) {
	case nil, bool, string, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return v
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano)
	case []byte:
		kind = strings.ToUpper(kind)
		if strings.Contains(kind, "INT") {
			if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
				return n
			}
		}
		if strings.Contains(kind, "DECIMAL") || strings.Contains(kind, "FLOAT") || strings.Contains(kind, "DOUBLE") {
			if f, err := strconv.ParseFloat(string(v), 64); err == nil {
				return f
			}
		}
		if utf8.Valid(v) {
			return string(v)
		}
		return fmt.Sprintf("<%d bytes>", len(v))
	}

	return fmt.Sprint(value)
}

// checkSQL is why query may not run, or "" when it may.
func checkSQL(query, driver string) string {
	var shape *sqlShape
	switch driver {
	case postgres.Name:
		shape = postgresShape(query)
	case mysql.Name:
		shape = mysqlShape(query)
	default:
		shape = sqliteShape(query)
	}
	if shape.problem != "" {
		return shape.problem
	}
	for _, name := range shape.names {
		if reason := checkSQLName(name); reason != "" {
			return reason
		}
	}
	for _, name := range shape.functions {
		if !slices.Contains(mcpFunctions, name) {
			return fmt.Sprintf("The function `%s` is not allowed.", name)
		}
	}
	for _, name := range shape.values {
		if shape.relations[name] {
			return fmt.Sprintf("`%s` names a table: select its columns instead.", name)
		}
	}
	for _, list := range shape.selects {
		for _, item := range list {
			if item.star || item.bare || isPersonalKey(item.alias) {
				continue
			}
			if exposesPerson(item.words) {
				return "A selected expression shows a name, phone number, email or IP address under another column " +
					"name: alias it as one (such as `AS name` or `AS email`) so it stays masked."
			}
		}
	}
	for _, branches := range shape.unions {
		var headers []string
		for i, branch := range branches {
			for index, item := range branch {
				if item.star {
					return "UNION, INTERSECT and EXCEPT need their columns listed, not *."
				}
				if i == 0 {
					headers = append(headers, item.header)
					continue
				}
				named := index < len(headers) && isPersonalKey(headers[index])
				if !named && exposesPerson(item.words) {
					return "A name, phone number, email or IP address would show under a column of the first SELECT that is not " +
						"masked: put it under the same name there."
				}
			}
		}
	}

	return ""
}

func checkSQLName(name string) string {
	word := strings.ToLower(name)
	if strings.HasPrefix(word, "@") {
		return "Variables and placeholders are not allowed."
	}
	if slices.Contains(mcpHiddenTables, word) {
		return fmt.Sprintf("The table `%s` is not available.", name)
	}
	secret := slices.Contains(mcpSecretColumns, word) || strings.HasSuffix(word, "_hash")
	for _, part := range []string{"password", "secret", "private_key", "api_key"} {
		secret = secret || strings.Contains(word, part)
	}
	if secret {
		return fmt.Sprintf("The column `%s` holds secrets and is not available.", name)
	}
	if strings.HasPrefix(word, "pg_") || word == "information_schema" || word == "mysql" || word == "performance_schema" {
		return fmt.Sprintf("`%s` is not available; use describe_tables for the schema.", name)
	}

	return ""
}

// exposesPerson: the words read a name, phone, email or IP column, or such a key of a
// JSON column.
func exposesPerson(words []string) bool {
	for _, word := range words {
		parts := strings.FieldsFunc(word, func(r rune) bool { return !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
		for _, part := range parts {
			if isPersonalKey(part) {
				return true
			}
		}
	}

	return false
}

func isSecretKey(key string) bool {
	if slices.Contains(mcpSecretColumns, key) || strings.HasSuffix(key, "_hash") {
		return true
	}
	for _, part := range []string{"password", "secret", "token", "api_key", "apikey", "private_key", "signature", "credential"} {
		if strings.Contains(key, part) {
			return true
		}
	}

	return false
}

func isPersonalKey(key string) bool {
	return isNameKey(key) || isPhoneKey(key) || isEmailKey(key) || isIPKey(key)
}

func isEmailKey(key string) bool {
	return key == "email" || key == "recipient" || strings.HasSuffix(key, "_email")
}

func isNameKey(key string) bool {
	return key == "name" || strings.HasSuffix(key, "_name") &&
		!slices.Contains([]string{"plan_name", "payment_name", "group_name", "table_name", "column_name"}, key)
}

func isPhoneKey(key string) bool {
	return strings.Contains(key, "phone") || strings.Contains(key, "msisdn") || key == "mobile"
}

func isIPKey(key string) bool {
	return key == "ip" || key == "ip_address" || strings.HasSuffix(key, "_ip")
}

var (
	mcpEmail = regexp.MustCompile(`([A-Za-z0-9])[A-Za-z0-9._%+-]*@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)
	mcpPhone = regexp.MustCompile(`^(?:\+?62|0)8[0-9]{7,12}$`)
)

// maskValue is value as key may show it: secrets hidden, personal data
// masked, JSON masked key by key.
func maskValue(key string, value any) any {
	if isSecretKey(key) {
		if value == nil {
			return nil
		}
		return mcpHidden
	}
	switch v := value.(type) {
	case string:
		return maskText(key, v)
	case []any:
		for i, item := range v {
			v[i] = maskValue(key, item)
		}
		return v
	case map[string]any:
		for child, item := range v {
			v[child] = maskValue(strings.ToLower(child), item)
		}
		return v
	}

	return value
}

func maskText(key, text string) any {
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			return maskValue(key, parsed)
		}
	}
	trimmed := strings.TrimSpace(text)
	var masked string
	switch {
	case isNameKey(key):
		masked = maskName(text)
	case isPhoneKey(key) || mcpPhone.MatchString(trimmed):
		masked = maskPhone(trimmed)
	case net.ParseIP(trimmed) != nil:
		masked = MaskIP(trimmed)
	case isIPKey(key), isEmailKey(key) && mcpEmail.FindString(trimmed) != trimmed:
		// An expression changed its shape: nothing here to tell apart.
		masked = maskName(text)
	default:
		masked = maskFreeText(text)
	}

	return cutText(masked)
}

func maskName(text string) string {
	words := strings.Fields(text)
	for i, word := range words {
		first, _ := utf8.DecodeRuneInString(word)
		words[i] = string(first) + "***"
	}

	return strings.Join(words, " ")
}

func maskPhone(text string) string {
	runes := []rune(text)
	if len(runes) <= 6 {
		return strings.Repeat("*", len(runes))
	}

	return string(runes[:4]) + strings.Repeat("*", len(runes)-6) + string(runes[len(runes)-2:])
}

func maskFreeText(text string) string {
	return mcpEmail.ReplaceAllString(text, "$1***@$2")
}

func cutText(text string) string {
	if len(text) <= mcpSQLText {
		return text
	}
	end := mcpSQLText
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end] + "…"
}
