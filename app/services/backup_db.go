package services

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/postgres"

	"goravel/app/models"
	"goravel/app/support"
)

// The database part of a backup, through the Goravel schema and query
// builder only, so an archive taken on one database restores onto any other
// Goravel supports. Each table is database/<table>.jsonl: a header line
// {"columns": [...]} and one JSON array per row, read with a cursor and
// written straight into the zip (no dump file, no table held in memory).
// Values travel in one neutral form per column kind (times as RFC 3339 UTC,
// bytes as base64), decided by the column types Goravel maps to Go types.

const dumpFolder = "database/"

// restoreParams caps the placeholders of one INSERT (SQLite's limit is the
// lowest); restoreBatch caps its rows.
const (
	restoreParams = 30000
	restoreBatch  = 500
)

type columnKind int

const (
	kindText columnKind = iota
	kindBool
	kindInt
	kindFloat
	kindDecimal
	kindTime
	kindBinary
)

type dumpHeader struct {
	Columns []string `json:"columns"`
}

type goTypePattern struct {
	pattern *regexp.Regexp
	kind    columnKind
}

var goTypePatterns = sync.OnceValue(func() []goTypePattern {
	patterns := []goTypePattern{}
	for _, goType := range facades.Schema().GoTypes() {
		pattern, err := regexp.Compile(goType.Pattern)
		if err != nil {
			continue
		}
		kind := kindText
		switch {
		case goType.Type == "bool":
			kind = kindBool
		case strings.HasPrefix(goType.Type, "int"), strings.HasPrefix(goType.Type, "uint"):
			kind = kindInt
		case strings.HasPrefix(goType.Type, "float"):
			kind = kindFloat
		case strings.HasSuffix(goType.Type, "DateTime"), goType.Type == "time.Time":
			kind = kindTime
		case goType.Type == "[]byte":
			kind = kindBinary
		}
		patterns = append(patterns, goTypePattern{pattern: pattern, kind: kind})
	}

	return patterns
})

func kindOf(column driver.Column) columnKind {
	for _, name := range []string{column.Type, column.TypeName} {
		for _, candidate := range goTypePatterns() {
			if !candidate.pattern.MatchString(name) {
				continue
			}
			// Exact numbers stay strings: a float would round money.
			lower := strings.ToLower(name)
			if candidate.kind == kindFloat && (strings.Contains(lower, "dec") || strings.Contains(lower, "numeric") || strings.Contains(lower, "money")) {
				return kindDecimal
			}
			return candidate.kind
		}
	}

	return kindText
}

// dumpTables is every table of the default connection but the migrations
// log (a restore runs the migrations of the code it runs on) and the
// running instance's own state: queued and failed jobs (a restore would
// send old mails again), and cache, lock and session tables of the
// database drivers. A restore leaves those tables alone.
func dumpTables() ([]string, error) {
	tables, err := facades.Schema().GetTables()
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	config := facades.Config()
	skip := map[string]bool{
		config.GetString("database.migrations.table", "migrations"): true,
		config.GetString("queue.failed.table", "failed_jobs"):       true,
		"jobs": true, "failed_jobs": true, "cache": true, "cache_locks": true, "sessions": true, "locks": true, "backup_health": true,
	}
	names := []string{}
	for _, table := range tables {
		if !skip[table.Name] && !strings.HasPrefix(table.Name, "sqlite_") {
			names = append(names, table.Name)
		}
	}
	sort.Strings(names)

	return names, nil
}

// dumpSnapshot writes every table into archive and lists the uploads the
// rows refer to, all from one view of the database: a child row is never
// dumped without its parent, and the upload list matches the dump. MySQL's
// default REPEATABLE READ and SQLite's transactions already give that view;
// PostgreSQL needs asking for it.
var restoredCredentials = map[string]bool{
	"auth_tokens": true, "admin_auth_tokens": true, "api_tokens": true, "admin_mcp_tokens": true,
}

func dumpSnapshot(archive *zip.Writer) (map[string]int64, []string, error) {
	tables, err := dumpTables()
	if err != nil {
		return nil, nil, err
	}
	// Cancelling releases a cursor's goroutine if a write fails midway.
	ctx, cancel := context.WithCancel(context.Background())
	tx, err := facades.DB().WithContext(ctx).BeginTransaction()
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("backup snapshot: %w", err)
	}
	// Read only: nothing to keep, and a rollback cannot fail a finished dump.
	defer func() {
		cancel()
		_ = tx.Rollback()
	}()
	if facades.Orm().Query().Driver() == postgres.Name {
		if err := tx.Statement("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ"); err != nil {
			return nil, nil, fmt.Errorf("backup snapshot: %w", err)
		}
	}
	counts := map[string]int64{}
	for _, table := range tables {
		if restoredCredentials[table] {
			continue
		}
		count, err := dumpTable(tx, archive, table)
		if err != nil {
			return nil, nil, fmt.Errorf("dump %s: %w", table, err)
		}
		counts[table] = count
	}
	keys, err := backupUploadKeys(tx)
	if err != nil {
		return nil, nil, err
	}

	return counts, keys, nil
}

func dumpTable(tx contractsdb.Tx, archive *zip.Writer, table string) (int64, error) {
	columns, err := facades.Schema().GetColumns(table)
	if err != nil {
		return 0, err
	}
	header := dumpHeader{}
	kinds := make([]columnKind, len(columns))
	for i, column := range columns {
		header.Columns = append(header.Columns, column.Name)
		kinds[i] = kindOf(column)
	}
	entry, err := archive.Create(dumpFolder + table + ".jsonl")
	if err != nil {
		return 0, err
	}
	encoder := json.NewEncoder(entry)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(header); err != nil {
		return 0, err
	}

	count := int64(0)
	values := make([]any, len(columns))
	for row := range tx.Table(table).Cursor() {
		record := map[string]any{}
		if err := row.Scan(&record); err != nil {
			return count, err
		}
		for i, column := range columns {
			values[i] = dumpValue(kinds[i], record[column.Name])
		}
		if err := encoder.Encode(values); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

var timeLayouts = []string{
	time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999", "2006-01-02",
}

func parseTime(value string) (time.Time, bool) {
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

// dumpValue turns what a driver scanned into the neutral form of kind.
func dumpValue(kind columnKind, value any) any {
	if value == nil {
		return nil
	}
	if raw, ok := value.([]byte); ok {
		if kind == kindBinary {
			return base64.StdEncoding.EncodeToString(raw)
		}
		value = string(raw)
	}
	switch kind {
	case kindBool:
		switch typed := value.(type) {
		case bool:
			return typed
		case int64:
			return typed != 0
		case string:
			parsed, err := strconv.ParseBool(typed)
			return err == nil && parsed
		}
	case kindInt, kindFloat:
		if typed, ok := value.(string); ok {
			return json.Number(typed)
		}
	case kindDecimal:
		return fmt.Sprint(value)
	case kindTime:
		switch typed := value.(type) {
		case time.Time:
			return typed.UTC().Format(time.RFC3339Nano)
		case string:
			if parsed, ok := parseTime(typed); ok {
				return parsed.UTC().Format(time.RFC3339Nano)
			}
			return typed
		}
	case kindBinary:
		if typed, ok := value.(string); ok {
			return base64.StdEncoding.EncodeToString([]byte(typed))
		}
	case kindText:
		if typed, ok := value.(time.Time); ok {
			return typed.UTC().Format(time.RFC3339Nano)
		}
	}

	return value
}

// restoreValue turns a neutral value into what the target column takes.
func restoreValue(kind columnKind, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	text := fmt.Sprint(value)
	switch kind {
	case kindBool:
		if typed, ok := value.(bool); ok {
			return typed, nil
		}
		return strconv.ParseBool(text)
	case kindInt:
		if typed, ok := value.(bool); ok {
			return map[bool]int64{true: 1, false: 0}[typed], nil
		}
		return strconv.ParseInt(text, 10, 64)
	case kindFloat:
		return strconv.ParseFloat(text, 64)
	case kindTime:
		if parsed, ok := parseTime(text); ok {
			return parsed.UTC(), nil
		}
		return nil, fmt.Errorf("not a time: %q", text)
	case kindBinary:
		return base64.StdEncoding.DecodeString(text)
	}

	return text, nil
}

// restoreOrder sorts tables so every table comes after the tables its
// foreign keys point to (self references aside).
func restoreOrder(tables []string) ([]string, error) {
	present := map[string]bool{}
	for _, table := range tables {
		present[table] = true
	}
	parents := map[string][]string{}
	for _, table := range tables {
		keys, err := facades.Schema().GetForeignKeys(table)
		if err != nil {
			return nil, fmt.Errorf("foreign keys of %s: %w", table, err)
		}
		for _, key := range keys {
			if key.ForeignTable != table && present[key.ForeignTable] {
				parents[table] = append(parents[table], key.ForeignTable)
			}
		}
	}

	ordered := []string{}
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(table string) error
	visit = func(table string) error {
		switch state[table] {
		case 1:
			return fmt.Errorf("foreign keys loop through table %s", table)
		case 2:
			return nil
		}
		state[table] = 1
		for _, parent := range parents[table] {
			if err := visit(parent); err != nil {
				return err
			}
		}
		state[table] = 2
		ordered = append(ordered, table)
		return nil
	}
	for _, table := range tables {
		if err := visit(table); err != nil {
			return nil, err
		}
	}

	return ordered, nil
}

// restoreDatabase replaces every table's rows with the archive's, in one
// transaction: a failure leaves the database as it was. Columns the archive
// lacks get their defaults; columns the schema lacks are dropped.
func restoreDatabase(archive *zip.Reader) (map[string]int64, error) {
	tables, err := dumpTables()
	if err != nil {
		return nil, err
	}
	ordered, err := restoreOrder(tables)
	if err != nil {
		return nil, err
	}
	entries := map[string]*zip.File{}
	for _, file := range archive.File {
		if strings.HasPrefix(file.Name, dumpFolder) && strings.HasSuffix(file.Name, ".jsonl") {
			entries[strings.TrimSuffix(strings.TrimPrefix(file.Name, dumpFolder), ".jsonl")] = file
		}
	}

	counts := map[string]int64{}
	// The ORM, not the query builder, writes the rows: it quotes column
	// names (settings.group) for each database.
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		for i := len(ordered) - 1; i >= 0; i-- {
			if _, err := tx.Table(ordered[i]).Where("1 = 1").Delete(); err != nil {
				return fmt.Errorf("empty %s: %w", ordered[i], err)
			}
		}
		for _, table := range ordered {
			entry := entries[table]
			if entry == nil || restoredCredentials[table] {
				continue
			}
			count, err := restoreTable(tx, table, entry)
			if err != nil {
				return fmt.Errorf("restore %s: %w", table, err)
			}
			counts[table] = count
		}
		if err := resetSequences(tx, ordered); err != nil {
			return err
		}
		if _, err := tx.Where("key", RestoreSessionEpoch).Delete(&models.Setting{}); err != nil {
			return err
		}
		epoch, _, err := support.GenerateToken()
		if err != nil {
			return err
		}
		return tx.Create(&models.Setting{Key: RestoreSessionEpoch, Group: "security", Value: models.JSON(strconv.Quote(epoch))})
	})

	return counts, err
}

func restoreTable(tx orm.Query, table string, entry *zip.File) (int64, error) {
	columns, err := facades.Schema().GetColumns(table)
	if err != nil {
		return 0, err
	}
	kinds := map[string]columnKind{}
	for _, column := range columns {
		kinds[column.Name] = kindOf(column)
	}
	reader, err := entry.Open()
	if err != nil {
		return 0, err
	}
	defer reader.Close()
	decoder := json.NewDecoder(bufio.NewReader(reader))
	decoder.UseNumber()
	var header dumpHeader
	if err := decoder.Decode(&header); err != nil {
		return 0, fmt.Errorf("header: %w", err)
	}
	keep := 0
	for _, name := range header.Columns {
		if _, ok := kinds[name]; ok {
			keep++
		}
	}
	batchSize := max(1, min(restoreBatch, restoreParams/max(1, keep)))

	count := int64(0)
	batch := make([]map[string]any, 0, batchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := tx.Table(table).Create(&batch); err != nil {
			return err
		}
		batch = batch[:0]
		return nil
	}
	for {
		var values []any
		if err := decoder.Decode(&values); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return count, fmt.Errorf("row %d: %w", count+1, err)
		}
		row := map[string]any{}
		for i, name := range header.Columns {
			kind, ok := kinds[name]
			if !ok || i >= len(values) {
				continue
			}
			value, err := restoreValue(kind, values[i])
			if err != nil {
				return count, fmt.Errorf("row %d, %s: %w", count+1, name, err)
			}
			row[name] = value
		}
		batch = append(batch, row)
		count++
		if len(batch) == batchSize {
			if err := flush(); err != nil {
				return count, err
			}
		}
	}

	return count, flush()
}

// resetSequences moves Postgres sequences past the restored ids (rows went
// in with their ids, which a sequence does not see). A sequence never goes
// back below where it was: an id handed out after the backup could be
// handed out again, and a session still holding it would sign in to the
// new account. Other databases follow the highest id on their own.
func resetSequences(tx orm.Query, tables []string) error {
	if facades.Orm().Query().Driver() != postgres.Name {
		return nil
	}
	for _, table := range tables {
		columns, err := facades.Schema().GetColumns(table)
		if err != nil {
			return err
		}
		for _, column := range columns {
			if !column.Autoincrement {
				continue
			}
			quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
			name := `"` + strings.ReplaceAll(column.Name, `"`, `""`) + `"`
			if _, err := tx.Exec(fmt.Sprintf(
				"SELECT setval(pg_get_serial_sequence(?, ?), GREATEST(COALESCE(MAX(%s), 0) + 1, nextval(pg_get_serial_sequence(?, ?))), false) FROM %s",
				name, quoted,
			), quoted, column.Name, quoted, column.Name); err != nil {
				return fmt.Errorf("sequence of %s.%s: %w", table, column.Name, err)
			}
		}
	}

	return nil
}
