package services

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/pingcap/tidb/pkg/parser"
	"github.com/pingcap/tidb/pkg/parser/ast"
	tidbmysql "github.com/pingcap/tidb/pkg/parser/mysql"
	"github.com/pingcap/tidb/pkg/parser/test_driver"
	sqlite "github.com/rqlite/sql"
	pgquery "github.com/wasilibs/go-pgquery"
)

// Each database's own parser reads the query into a sqlShape, so that the
// rules in mcp_sql.go are written once.

const (
	sqlUnreadable = "The query could not be read: %v"
	sqlOneSelect  = "Send exactly one SELECT statement."
	sqlStar       = "* may only stand alone in a SELECT list."
	sqlQualified  = "Use the table's own name, not a schema-qualified one."
	sqlVariables  = "Variables and placeholders are not allowed."
	sqlAliasCols  = "Name columns inside the SELECT, not in the alias."
)

// --- PostgreSQL: libpg_query's JSON parse tree ---

func postgresShape(query string) *sqlShape {
	shape := newShape()
	tree, err := pgquery.ParseToJSON(query)
	if err != nil {
		shape.refuse(sqlUnreadable, err)
		return shape
	}
	var parsed struct {
		Stmts []struct {
			Stmt map[string]any `json:"stmt"`
		} `json:"stmts"`
	}
	if err := json.Unmarshal([]byte(tree), &parsed); err != nil || len(parsed.Stmts) != 1 {
		shape.refuse(sqlOneSelect)
		return shape
	}
	stmt, ok := parsed.Stmts[0].Stmt["SelectStmt"].(map[string]any)
	if !ok {
		shape.refuse(sqlOneSelect)
		return shape
	}
	pgSelect(shape, stmt)

	return shape
}

func pgSelect(shape *sqlShape, stmt map[string]any) {
	if stmt["intoClause"] != nil {
		shape.refuse("SELECT INTO is not allowed.")
	}
	if stmt["lockingClause"] != nil {
		shape.refuse("Locking clauses are not allowed.")
	}
	if op, _ := stmt["op"].(string); op != "" && op != "SETOP_NONE" {
		shape.unions = append(shape.unions, pgBranches(stmt))
	} else if targets, ok := stmt["targetList"].([]any); ok {
		shape.selects = append(shape.selects, pgItems(targets))
	}
	pgFields(shape, stmt)
}

func pgBranches(stmt map[string]any) [][]sqlItem {
	if op, _ := stmt["op"].(string); op != "" && op != "SETOP_NONE" {
		left, _ := stmt["larg"].(map[string]any)
		right, _ := stmt["rarg"].(map[string]any)
		return append(pgBranches(left), pgBranches(right)...)
	}
	targets, ok := stmt["targetList"].([]any)
	if !ok {
		return [][]sqlItem{nil}
	}

	return [][]sqlItem{pgItems(targets)}
}

func pgItems(targets []any) []sqlItem {
	items := []sqlItem{}
	for _, target := range targets {
		res, _ := pgObject(target, "ResTarget")
		alias, _ := res["name"].(string)
		item := sqlItem{alias: strings.ToLower(alias), header: strings.ToLower(alias), words: pgWords(res["val"], nil)}
		if fields, ok := pgColumnRef(res["val"]); ok {
			last, _ := pgObject(fields[len(fields)-1], "String")
			_, star := pgObject(fields[len(fields)-1], "A_Star")
			item.star = star
			if name, _ := last["sval"].(string); !star && alias == "" {
				item.bare, item.header = true, strings.ToLower(name)
			}
		}
		items = append(items, item)
	}

	return items
}

// pgWords are the column names and string constants under node.
func pgWords(node any, words []string) []string {
	switch v := node.(type) {
	case []any:
		for _, child := range v {
			words = pgWords(child, words)
		}
	case map[string]any:
		if fields, ok := pgColumnRef(v); ok {
			for _, field := range fields {
				if s, ok := pgObject(field, "String"); ok {
					name, _ := s["sval"].(string)
					words = append(words, strings.ToLower(name))
				}
			}
			return words
		}
		if constant, ok := v["A_Const"].(map[string]any); ok {
			if sval, ok := constant["sval"].(map[string]any); ok {
				text, _ := sval["sval"].(string)
				words = append(words, strings.ToLower(text))
			}
			return words
		}
		for _, child := range v {
			words = pgWords(child, words)
		}
	}

	return words
}

func pgFields(shape *sqlShape, node map[string]any) {
	for key, value := range node {
		pgNode(shape, key, value)
	}
}

func pgWalk(shape *sqlShape, node any) {
	switch v := node.(type) {
	case []any:
		for _, child := range v {
			pgWalk(shape, child)
		}
	case map[string]any:
		pgFields(shape, v)
	}
}

func pgNode(shape *sqlShape, key string, value any) {
	m, _ := value.(map[string]any)
	if strings.HasSuffix(key, "Stmt") && key != "SelectStmt" {
		shape.refuse("Only SELECT runs here.")
		return
	}
	switch key {
	case "SelectStmt", "larg", "rarg":
		if m != nil {
			pgSelect(shape, m)
		}
		return
	case "TypeName", "typeName":
		return
	case "String":
		name, _ := m["sval"].(string)
		shape.names = append(shape.names, strings.ToLower(name))
		return
	case "RangeVar":
		if m["schemaname"] != nil || m["catalogname"] != nil {
			shape.refuse(sqlQualified)
		}
		name, _ := m["relname"].(string)
		shape.relation(name)
	case "alias":
		name, _ := m["aliasname"].(string)
		shape.relation(name)
		if m["colnames"] != nil {
			shape.refuse(sqlAliasCols)
		}
	case "CommonTableExpr":
		name, _ := m["ctename"].(string)
		shape.relation(name)
		if m["aliascolnames"] != nil {
			shape.refuse("Name a CTE's columns inside its SELECT, not after its name.")
		}
	case "RangeFunction", "RangeTableFunc", "JsonTable":
		shape.refuse("Table functions are not allowed.")
		return
	case "FuncCall":
		names, _ := m["funcname"].([]any)
		if len(names) != 1 {
			shape.refuse("Schema-qualified functions are not allowed.")
			return
		}
		s, _ := pgObject(names[0], "String")
		name, _ := s["sval"].(string)
		name = strings.ToLower(name)
		shape.functions = append(shape.functions, name)
		if star, _ := m["agg_star"].(bool); star && name != "count" {
			shape.refuse("`%s` takes columns, not *.", name)
		}
	case "ColumnRef":
		fields, _ := m["fields"].([]any)
		for _, field := range fields {
			if _, star := pgObject(field, "A_Star"); star {
				shape.refuse(sqlStar)
			}
		}
		if len(fields) == 1 {
			if s, ok := pgObject(fields[0], "String"); ok {
				name, _ := s["sval"].(string)
				shape.values = append(shape.values, strings.ToLower(name))
			}
		}
	case "ResTarget":
		if alias, _ := m["name"].(string); alias != "" {
			shape.names = append(shape.names, strings.ToLower(alias))
		}
		if fields, ok := pgColumnRef(m["val"]); ok {
			if _, star := pgObject(fields[len(fields)-1], "A_Star"); star {
				pgWalk(shape, fields[:len(fields)-1])
				return
			}
		}
	case "ParamRef":
		shape.refuse(sqlVariables)
		return
	case "A_Star":
		shape.refuse(sqlStar)
		return
	}
	pgWalk(shape, value)
}

func pgObject(node any, kind string) (map[string]any, bool) {
	m, _ := node.(map[string]any)
	inner, ok := m[kind].(map[string]any)

	return inner, ok
}

func pgColumnRef(node any) ([]any, bool) {
	ref, ok := pgObject(node, "ColumnRef")
	if !ok {
		return nil, false
	}
	fields, _ := ref["fields"].([]any)

	return fields, len(fields) > 0
}

// --- MySQL and MariaDB: the TiDB parser ---

func mysqlShape(query string) *sqlShape {
	shape := newShape()
	// The parser and the server read /*! */ and /*M! */ differently, so what
	// was checked is not what would run. (Inside a string it is refused too.)
	if strings.Contains(query, "/*") {
		shape.refuse("Comments are not allowed.")
		return shape
	}
	p := parser.New()
	// Under ANSI_QUOTES "x" is a name; read it as one either way...
	p.SetSQLMode(tidbmysql.ModeANSIQuotes)
	stmts, _, err := p.Parse(query, "", "")
	if err != nil {
		shape.refuse(sqlUnreadable, err)
		return shape
	}
	if len(stmts) != 1 {
		shape.refuse(sqlOneSelect)
		return shape
	}
	switch stmts[0].(type) {
	case *ast.SelectStmt, *ast.SetOprStmt:
		stmts[0].Accept(&mysqlVisitor{shape: shape})
	default:
		shape.refuse(sqlOneSelect)
	}

	return shape
}

type mysqlVisitor struct{ shape *sqlShape }

func (v *mysqlVisitor) Enter(node ast.Node) (ast.Node, bool) {
	shape := v.shape
	switch n := node.(type) {
	case *ast.SelectStmt:
		if n.SelectIntoOpt != nil {
			shape.refuse("SELECT INTO is not allowed.")
		}
		if n.LockInfo != nil && n.LockInfo.LockType != ast.SelectLockNone {
			shape.refuse("Locking clauses are not allowed.")
		}
		if n.Kind == ast.SelectStmtKindTable {
			shape.refuse(sqlOneSelect)
		}
		if n.Fields != nil {
			shape.selects = append(shape.selects, mysqlItems(n))
			for _, field := range n.Fields.Fields {
				shape.names = append(shape.names, field.AsName.L)
			}
		}
	case *ast.SetOprStmt:
		if n.SelectList != nil {
			shape.unions = append(shape.unions, mysqlBranches(n.SelectList.Selects))
		}
	case *ast.TableName:
		if n.Schema.L != "" {
			shape.refuse(sqlQualified)
		}
		shape.relation(n.Name.O)
	case *ast.TableSource:
		shape.relation(n.AsName.O)
	case *ast.CommonTableExpression:
		shape.relation(n.Name.O)
		if len(n.ColNameList) > 0 {
			shape.refuse("Name a CTE's columns inside its SELECT, not after its name.")
		}
	case *ast.WildCardField:
		if n.Schema.L != "" {
			shape.refuse(sqlQualified)
		}
		shape.names = append(shape.names, n.Table.L)
	case *ast.ColumnNameExpr:
		if n.Name.Schema.L != "" {
			shape.refuse(sqlQualified)
		}
		shape.names = append(shape.names, n.Name.Table.L, n.Name.Name.L)
		if n.Name.Table.L == "" {
			shape.values = append(shape.values, n.Name.Name.L)
		}
	case *ast.FuncCallExpr:
		if n.Schema.L != "" {
			shape.refuse("Schema-qualified functions are not allowed.")
		}
		shape.functions = append(shape.functions, n.FnName.L)
	case *ast.AggregateFuncExpr:
		shape.functions = append(shape.functions, strings.ToLower(n.F))
	case *ast.WindowFuncExpr:
		shape.functions = append(shape.functions, strings.ToLower(n.Name))
	case *ast.VariableExpr, *test_driver.ParamMarkerExpr:
		shape.refuse(sqlVariables)
	}

	return node, false
}

func (v *mysqlVisitor) Leave(node ast.Node) (ast.Node, bool) {
	return node, true
}

func mysqlBranches(selects []ast.Node) [][]sqlItem {
	branches := [][]sqlItem{}
	for _, node := range selects {
		switch n := node.(type) {
		case *ast.SelectStmt:
			if n.Kind == ast.SelectStmtKindValues || n.Fields == nil {
				branches = append(branches, nil)
			} else {
				branches = append(branches, mysqlItems(n))
			}
		case *ast.SetOprSelectList:
			branches = append(branches, mysqlBranches(n.Selects)...)
		default:
			branches = append(branches, nil)
		}
	}

	return branches
}

func mysqlItems(stmt *ast.SelectStmt) []sqlItem {
	items := []sqlItem{}
	for _, field := range stmt.Fields.Fields {
		item := sqlItem{star: field.WildCard != nil, alias: field.AsName.L, header: field.AsName.L}
		if field.Expr != nil {
			words := &mysqlWords{}
			field.Expr.Accept(words)
			item.words = words.words
			if column, ok := field.Expr.(*ast.ColumnNameExpr); ok && field.AsName.L == "" {
				item.bare, item.header = true, column.Name.Name.L
			}
		}
		items = append(items, item)
	}

	return items
}

type mysqlWords struct{ words []string }

func (w *mysqlWords) Enter(node ast.Node) (ast.Node, bool) {
	switch n := node.(type) {
	case *ast.ColumnNameExpr:
		w.words = append(w.words, n.Name.Name.L)
	case *test_driver.ValueExpr:
		if text, ok := n.GetValue().(string); ok {
			w.words = append(w.words, strings.ToLower(text))
		}
	}

	return node, false
}

func (w *mysqlWords) Leave(node ast.Node) (ast.Node, bool) {
	return node, true
}

// --- SQLite: rqlite's parser ---

func sqliteShape(query string) *sqlShape {
	shape := newShape()
	p := sqlite.NewParser(strings.NewReader(query))
	stmt, err := p.ParseStatement()
	if err != nil {
		shape.refuse(sqlUnreadable, err)
		return shape
	}
	if _, err := p.ParseStatement(); !errors.Is(err, io.EOF) {
		shape.refuse(sqlOneSelect)
		return shape
	}
	selectStmt, ok := stmt.(*sqlite.SelectStatement)
	if !ok {
		shape.refuse(sqlOneSelect)
		return shape
	}
	visitor := &sqliteVisitor{shape: shape, tails: map[*sqlite.SelectStatement]bool{}}
	if _, err := sqlite.Walk(visitor, selectStmt); err != nil {
		shape.refuse(sqlUnreadable, err)
	}

	return shape
}

type sqliteVisitor struct {
	shape *sqlShape
	tails map[*sqlite.SelectStatement]bool // later branches of a compound, already counted
}

func (v *sqliteVisitor) Visit(node sqlite.Node) (sqlite.Visitor, sqlite.Node, error) {
	shape := v.shape
	switch n := node.(type) {
	case *sqlite.SelectStatement:
		if len(n.Columns) > 0 {
			shape.selects = append(shape.selects, sqliteItems(n.Columns))
		}
		if n.Compound != nil && !v.tails[n] {
			branches := [][]sqlItem{}
			for branch := n; branch != nil; branch = branch.Compound {
				v.tails[branch] = true
				if len(branch.ValueLists) > 0 {
					branches = append(branches, nil)
				} else {
					branches = append(branches, sqliteItems(branch.Columns))
				}
			}
			shape.unions = append(shape.unions, branches)
		}
	case *sqlite.QualifiedTableName:
		if n.Schema != nil {
			shape.refuse(sqlQualified)
		}
		shape.relation(sqlite.IdentName(n.Name))
		shape.relation(sqlite.IdentName(n.Alias))
	case *sqlite.QualifiedTableFunctionName:
		shape.refuse("Table functions are not allowed.")
	case *sqlite.ParenSource:
		shape.relation(sqlite.IdentName(n.Alias))
	case *sqlite.CTE:
		shape.relation(sqlite.IdentName(n.TableName))
		if len(n.Columns) > 0 {
			shape.refuse("Name a CTE's columns inside its SELECT, not after its name.")
		}
	case *sqlite.Call:
		if n.Schema != nil {
			shape.refuse("Schema-qualified functions are not allowed.")
		}
		name := strings.ToLower(sqlite.IdentName(n.Name))
		shape.functions = append(shape.functions, name)
		if n.Star.IsValid() && name != "count" {
			shape.refuse("`%s` takes columns, not *.", name)
		}
	case *sqlite.Ident:
		shape.names = append(shape.names, strings.ToLower(n.Name))
	case *sqlite.QualifiedRef:
		if n.Schema != nil {
			shape.refuse(sqlQualified)
		}
		shape.names = append(shape.names, strings.ToLower(sqlite.IdentName(n.Table)), strings.ToLower(sqlite.IdentName(n.Column)))
	case *sqlite.BindExpr:
		shape.refuse(sqlVariables)
	}

	return v, node, nil
}

func (v *sqliteVisitor) VisitEnd(node sqlite.Node) (sqlite.Node, error) {
	return node, nil
}

func sqliteItems(columns []*sqlite.ResultColumn) []sqlItem {
	items := []sqlItem{}
	for _, column := range columns {
		alias := strings.ToLower(sqlite.IdentName(column.Alias))
		item := sqlItem{star: column.Star.IsValid(), alias: alias, header: alias}
		switch expr := column.Expr.(type) {
		case *sqlite.QualifiedRef:
			item.star = item.star || expr.Star.IsValid()
			if !item.star && alias == "" {
				item.bare, item.header = true, strings.ToLower(sqlite.IdentName(expr.Column))
			}
		case *sqlite.Ident:
			if alias == "" {
				item.bare, item.header = true, strings.ToLower(expr.Name)
			}
		}
		if column.Expr != nil {
			words := &sqliteWords{}
			_, _ = sqlite.Walk(words, column.Expr)
			item.words = words.words
		}
		items = append(items, item)
	}

	return items
}

type sqliteWords struct{ words []string }

func (w *sqliteWords) Visit(node sqlite.Node) (sqlite.Visitor, sqlite.Node, error) {
	switch n := node.(type) {
	case *sqlite.Ident:
		w.words = append(w.words, strings.ToLower(n.Name))
	case *sqlite.QualifiedRef:
		w.words = append(w.words, strings.ToLower(sqlite.IdentName(n.Column)))
	case *sqlite.StringLit:
		w.words = append(w.words, strings.ToLower(n.Value))
	}

	return w, node, nil
}

func (w *sqliteWords) VisitEnd(node sqlite.Node) (sqlite.Node, error) {
	return node, nil
}
