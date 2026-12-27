package interp

import (
	"sort"
	"strings"

	belayerr "github.com/belay-lang/belay/errors"
)

// This file implements the M36b scoped row view's runtime. A ScopeValue is
// produced only by `db.scoped(p)`; its filter inputs (owner/org) come from
// the principal, never from the request. An out-of-scope read is reported as
// LookupError.missing, identical to a missing row, so the scope is not an
// existence oracle. A write may report DbError.denied only after the same scope
// check has already established the row is visible.

// rowInt reads an Int field from a row.
func rowInt(row *RowValue, field string) (int64, bool) {
	if row == nil {
		return 0, false
	}
	v, ok := row.Fields[field].(IntValue)
	return int64(v), ok
}

// aggValueDomain is the runtime face of the value-domain split (consumer-
// feedback arc I3, design §4 — "each verb states its domain"): the extreme
// verbs (min/max, every spelling) fold the Ordered domain — Int, or String
// byte-lexicographically — while the arithmetic pair (sum/avg) folds Int only.
// It mirrors the checker's split of the same name; the error texts name the
// verb's own domain, never the family's.
func aggValueDomain(method string) string {
	switch strings.TrimSuffix(strings.TrimSuffix(method, "_for"), "_by") {
	case "min", "max":
		return "Int or String"
	}
	return "Int"
}

// resultErrDb builds `Result.err(DbError.<case>)`.
func resultErrDb(caseName string) Value {
	return EnumValue{
		Type: baseResultType,
		Case: "err",
		Payload: EnumValue{
			Type: "DbError",
			Case: caseName,
		},
	}
}

// dispatchScope evaluates a method call on a derived scope. The scope's write
// bit is the CSRF-relevant authority: a read scope cannot update or delete.
func (in *Interp) dispatchScope(sv ScopeValue, method string, args []Value, line, col int) (Value, *belayerr.Err) {
	v, err := in.dispatchScopeInner(sv, method, args, line, col)
	if err == nil {
		if serr := in.gym.takeStoreError(line, col); serr != nil {
			return nil, serr
		}
	}
	return v, err
}

func (in *Interp) dispatchScopeInner(sv ScopeValue, method string, args []Value, line, col int) (Value, *belayerr.Err) {
	g := in.gym
	switch method {
	case "rows":
		if err := wantArgs("DbScope", method, args, 0, line, col); err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		rows := g.db.RowsFor(table, sv, g.nowMillis())
		out := make(ListValue, len(rows))
		for i, r := range rows {
			out[i] = r
		}
		return out, nil
	case "rows_since":
		// R2: the scoped range query. `t` is an epoch-millis lower bound; the
		// scope's predicate (owner/org/expiry) is unchanged, so a Student sees
		// only its own rows created at/after t.
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		since, err := argInt("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		rows := g.db.RowsSince(table, sv, g.nowMillis(), since)
		out := make(ListValue, len(rows))
		for i, r := range rows {
			out[i] = r
		}
		return out, nil
	case "count":
		if err := wantArgs("DbScope", method, args, 0, line, col); err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		return IntValue(g.db.CountFor(table, sv, g.nowMillis())), nil
	case "sum", "avg", "min", "max":
		// IT-3: the aggregate family beside count. The scope does the proving:
		// the row set is exactly rows()'s set, so the anti-oracle carries over
		// unchanged. Empty-set semantics are decided, not inherited (Q4):
		// sum is 0, avg/min/max are Result.err(LookupError.empty). A non-Int
		// field is a fail-closed E_RUNTIME, never a silently skipped row.
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		field, err := aggFieldArg("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		value, status := g.db.AggregateFor(table, sv, g.nowMillis(), method, field)
		return aggValue(method, value, status, field, line, col)
	case "count_by", "sum_by", "avg_by", "min_by", "max_by":
		// The fused grouped family (IT-3 phase 2): fold each group of the
		// scoped set and return `Map<String, Int>` keyed by the group field's
		// value. The grouping happens in Go after the scoped fetch, so the
		// field name never touches SQL and the row set is exactly rows()'s
		// set. Keys are sorted lexicographically for determinism (the gym
		// thesis); an empty set is an empty map, and a bad group/value field
		// is a fail-closed E_RUNTIME, never a silently skipped row.
		op := strings.TrimSuffix(method, "_by")
		want := 1
		if op != "count" {
			want = 2
		}
		if err := wantArgs("DbScope", method, args, want, line, col); err != nil {
			return nil, err
		}
		group, err := aggFieldArg("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		valueField := ""
		if want == 2 {
			valueField, err = aggFieldArg("DbScope", method, args, 1, line, col)
			if err != nil {
				return nil, err
			}
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		rows := g.db.RowsFor(table, sv, g.nowMillis())
		groups, bad, status := groupScopedRows(rows, op, group, valueField)
		return groupValue(method, groups, bad, status, line, col)
	case "row":
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		id, err := argInt("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		row, ok := g.db.RowFor(table, sv, g.nowMillis(), id)
		if !ok {
			return resultErr("missing"), nil
		}
		return resultOK(row), nil
	case "update":
		if err := wantArgs("DbScope", method, args, 2, line, col); err != nil {
			return nil, err
		}
		id, err := argInt("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		row, ok := args[1].(*RowValue)
		if !ok {
			return nil, argTypeErr("DbScope", method, 1, args[1], "Row", line, col)
		}
		table, terr := in.gym.dbTableFor(tableBound(sv, row), line, col)
		if terr != nil {
			return nil, terr
		}
		updated, ok := g.db.UpdateFor(table, sv, g.nowMillis(), id, row)
		if !ok {
			return resultErrDb("denied"), nil
		}
		return resultOK(updated), nil
	case "insert":
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		row, ok := args[0].(*RowValue)
		if !ok {
			return nil, argTypeErr("DbScope", method, 0, args[0], "Row", line, col)
		}
		table, terr := in.gym.dbTableFor(tableBound(sv, row), line, col)
		if terr != nil {
			return nil, terr
		}
		inserted, ok := g.db.InsertFor(table, sv, g.nowMillis(), row)
		if !ok {
			return resultErrDb("denied"), nil
		}
		return resultOK(inserted), nil
	case "delete":
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		id, err := argInt("DbScope", method, args, 0, line, col)
		if err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		if !g.db.DeleteFor(table, sv, g.nowMillis(), id) {
			return resultErrDb("denied"), nil
		}
		return resultOK(UnitValue{}), nil
	case "row_for_key", "delete_for_key":
		// The keyed family on the table-scoped handle (record-surface §14,
		// R13 — the scoped keyed deletes). The handle's Table binding names
		// the table, so the bare-key ambiguity question (N declared schemas,
		// no table tag on a key) never arises — dbTableFor validates the
		// bound table directly; a checker-bypassed table-unbound scope falls
		// back to the ordinary declare-first/ambiguity resolution. The key
		// field comes from the declared schema the table resolves to; a
		// keyless table is refused loudly (the belt behind the checker's
		// check-time refusal). The write bit is enforced at the store seam
		// exactly as delete's is (a read scope's delete answers denied).
		if err := wantArgs("DbScope", method, args, 1, line, col); err != nil {
			return nil, err
		}
		table, terr := in.gym.dbTableFor(sv, line, col)
		if terr != nil {
			return nil, terr
		}
		keyField, kerr := keyedKeyField(g, table, method, line, col)
		if kerr != nil {
			return nil, kerr
		}
		// The keyed delete's collections form on the handle (§14 R13): a
		// List argument — runtime-built included — rides the bulk keyed
		// path, ONE call chunked across the child's frames by measured
		// size, all-or-nothing, the result Unit with no count. A key that
		// is absent or out-of-scope denies the WHOLE call (the single
		// form's answer — the scope stays no-existence-oracle). The
		// tombstone consumer's bounded per-key loop becomes ONE call.
		if method == "delete_for_key" {
			if list, ok := args[0].(ListValue); ok {
				keys := make([]*RowValue, 0, len(list))
				for _, el := range list {
					keys = append(keys, &RowValue{Fields: map[string]Value{keyField: el}})
				}
				if !g.db.BulkDeleteForKey(table, sv, g.nowMillis(), keys) {
					return resultErrDb("denied"), nil
				}
				return resultOK(UnitValue{}), nil
			}
		}
		key := &RowValue{Fields: map[string]Value{keyField: args[0]}}
		if method == "row_for_key" {
			row, ok := g.db.RowForKey(table, sv, g.nowMillis(), key)
			if !ok {
				return resultErrDb("denied"), nil
			}
			return resultOK(row), nil
		}
		if !g.db.DeleteForKey(table, sv, g.nowMillis(), key) {
			return resultErrDb("denied"), nil
		}
		return resultOK(UnitValue{}), nil
	case "narrow":
		if err := wantArgs("DbScope", method, args, 0, line, col); err != nil {
			return nil, err
		}
		sv.Write = false
		return sv, nil
	}
	return nil, belayerr.Runtime(line, col,
		"`DbScope` has no method `"+method+"`",
		"available: rows, row(id), count, sum(field), avg(field), min(field), max(field), count_by(group), sum_by(group, field), avg_by(group, field), min_by(group, field), max_by(group, field), insert(row), update(id, row), delete(id), narrow, row_for_key(key), delete_for_key(key | List<key>)")
}

// keyedKeyField resolves the declared natural-key field of the table a keyed
// verb resolved to, refusing loudly when the table declares none (the belt
// behind the checker's keyless refusal — the runtime never answers a keyed
// verb with a guessed key). Shared by the bare capability verbs' keyed case
// and the scoped handle's, so both surfaces refuse with the same text.
func keyedKeyField(g *Gym, table, method string, line, col int) (string, *belayerr.Err) {
	schema := g.rowsSchemaForTable(table)
	if schema != nil && len(schema.KeyFields) > 0 {
		return schema.KeyFields[0], nil
	}
	return "", belayerr.Runtime(line, col,
		"`"+method+"` addresses table `"+table+"`, which declares no `key` field", []string{
			"mark the natural key: `rows " + schemaNameFor(table, schema) + " { path: String key, ... }`",
			"the keyed verbs conflict on the table's natural key; a keyless table refuses them",
			"the record-surface arc (design-record-surface §4.3): never a silent plain insert",
		}...)
}

// tableBound merges a row literal's table tag into a scope selector
// (storage-generalization I3): a row built through `Notes(...)` carries its
// declared table, and the verb addresses exactly that table — validated
// declared by the gym's dbTableFor. A hand-built row carries no tag, so the
// scope's own binding is left in place and the resolution falls back to the
// ordinary rule (the bound table, or the single declared schema).
func tableBound(sv ScopeValue, row *RowValue) ScopeValue {
	if row != nil && row.Table != "" {
		sel := sv
		sel.Table = strings.ToLower(row.Table)
		return sel
	}
	return sv
}

// aggFieldArg reads the atom field selector of an aggregate verb. `sum(.amount)`
// names a row field with an atom literal, consistent with the contract-arg
// discipline (symbols or literals only). The leading dot is the language's atom
// spelling; the row's field table is keyed without it.
func aggFieldArg(kind, method string, args []Value, idx, line, col int) (string, *belayerr.Err) {
	if idx >= len(args) {
		return "", belayerr.Runtime(line, col,
			"`"+method+"` requires a field selector",
			"signature: `"+method+"(field: Atom)`, e.g. `s."+method+"(.amount)`")
	}
	a, ok := args[idx].(AtomValue)
	if !ok {
		return "", belayerr.Runtime(line, col,
			"`"+method+"` expects an atom field selector, got "+TypeName(args[idx]), []string{
				"write the field as an atom: `s." + method + "(.amount)`",
				"a field selector names a row column; it is not a String expression",
			}...)
	}
	field := strings.TrimPrefix(string(a), ".")
	if field == "" {
		return "", belayerr.Runtime(line, col,
			"`"+method+"` needs a non-empty field selector",
			"write the field as an atom: `s."+method+"(.amount)`")
	}
	return field, nil
}

// aggValue maps a scoped fold to the verb's value. sum(empty) is 0; avg/min/max
// on an empty scope are Result.err(LookupError.empty). A bad field stops the run
// (E_RUNTIME): skipping a non-conforming row would turn a type error into a
// wrong number (Q5's runtime face; the compile-time E_AGG_FIELD is the later
// phase). The domain text names the verb's own domain (consumer-feedback arc
// I3): the extreme pair folds Int or String, the arithmetic pair stays Int.
// The fold's value rides through: an IntValue for the Int fold, a StringValue
// for the String extreme.
func aggValue(method string, value Value, status AggStatus, field string, line, col int) (Value, *belayerr.Err) {
	switch status {
	case AggBadField:
		domain := "an Int"
		if aggValueDomain(method) != "Int" {
			domain = "an Int or String"
		}
		return nil, belayerr.Runtime(line, col,
			"`"+method+"` requires "+domain+" field `."+field+"` on every in-scope row", []string{
				"a present value is outside the verb's own domain on at least one row in the scope (an absent nullable field's omitted key is skipped)",
				"the verb's value domain: " + aggValueDomain(method) + " (a mixed Int/String set refuses the same way)",
				"aggregates never skip a non-conforming row: that would be a wrong number",
				"declare a row schema for a compile-time field check (a later phase), or select a field in the domain",
			}...)
	case AggEmpty:
		if method == "sum" || method == "sum_for" {
			return IntValue(0), nil
		}
		return resultErr("empty"), nil
	}
	if method == "sum" || method == "sum_for" {
		return value, nil
	}
	return resultOK(value), nil
}

// groupKeyString renders a row field value as a group key. v1 supports the
// String and Atom shapes (the row fields' existing value shapes); an AtomValue
// keeps its leading dot, its canonical string form. Any other shape is not a
// key, so the caller fails closed rather than stringifying an Int or a record.
func groupKeyString(v Value) (string, bool) {
	switch x := v.(type) {
	case StringValue:
		return string(x), true
	case AtomValue:
		return string(x), true
	}
	return "", false
}

// groupScopedRows groups rows by groupField and folds aggField per group. It
// is the shared in-memory grouped fold: every backend's RowsFor result goes
// through it, so the row set is exactly the scoped set. op is one of count,
// sum, avg, min, max, and each verb states its own domain (consumer-feedback
// arc I3, design §4): count counts rows, sum/avg fold Int only, min/max fold
// the Ordered domain — Int, or String byte-lexicographically (the shared
// keyCompare order `List.min`/`List.max` use). The returned bad field is empty
// on success; an empty row set returns an empty map and AggEmpty. A
// missing/unsupported group field or a value outside the verb's domain is
// AggBadField with the offending field name — the fold never skips a
// non-conforming PRESENT value, because skipping would turn a type error into
// a wrong number (or a wrong extreme). A MIXED Int/String value set is the
// same refusal: the fold's mode is the first folded value's shape, and a later
// value of the other shape stops the run. A row whose aggField is ABSENT (the
// record-surface arc I4 §3.6 skip: a nullable field's omitted key is not a
// value) is skipped entirely for the non-count ops — counts included, so a
// group is only formed from rows that carry the field; a count op needs no
// field at all, so it never skips. `avg` truncates toward zero per group
// (Q6), after the group's total and count are known, so it never divides by
// zero. Ties keep the first-seen extreme (the comparison is strict), so the
// result is byte-identical to List.min/List.max over the same values.
func groupScopedRows(rows []*RowValue, op, groupField, aggField string) (map[string]Value, string, AggStatus) {
	groups := make(map[string]Value)
	if len(rows) == 0 {
		return groups, "", AggEmpty
	}
	counts := make(map[string]int64)
	// The value fold. The arithmetic pair and the Int-mode extreme fold into
	// nums; the String-mode extreme folds into strs. The mode is the FIRST
	// folded value's shape.
	nums := make(map[string]int64)
	strs := make(map[string]string)
	strMode := false
	intFolded := 0
	for _, row := range rows {
		if row == nil {
			return nil, groupField, AggBadField
		}
		gv, ok := row.Fields[groupField]
		if !ok {
			return nil, groupField, AggBadField
		}
		key, ok := groupKeyString(gv)
		if !ok {
			return nil, groupField, AggBadField
		}
		if op == "count" {
			counts[key]++
			continue
		}
		v, present := row.Fields[aggField]
		if !present {
			// The skip-absent (record-surface arc I4 §3.6): the key's
			// omission is the field's absence, not a type error — the row
			// contributes nothing, its group slot included.
			continue
		}
		switch x := v.(type) {
		case IntValue:
			if strMode {
				// The mixed-type refusal: the field's present values are
				// Int and String in one set — no Ordered order exists.
				return nil, aggField, AggBadField
			}
			n := int64(x)
			counts[key]++
			cur, seen := nums[key]
			switch op {
			case "sum", "avg":
				nums[key] = int64(uint64(cur) + uint64(n))
			case "min", "max":
				if !seen || (op == "min" && n < cur) || (op == "max" && n > cur) {
					nums[key] = n
				}
			}
			intFolded++
		case StringValue:
			if op != "min" && op != "max" {
				// The arithmetic pair stays Int-only: summing strings is
				// meaningless.
				return nil, aggField, AggBadField
			}
			if !strMode && intFolded > 0 {
				// The mixed-type refusal, from the other side.
				return nil, aggField, AggBadField
			}
			strMode = true
			counts[key]++
			s := string(x)
			cur, seen := strs[key]
			if !seen || (op == "min" && strings.Compare(s, cur) < 0) || (op == "max" && strings.Compare(s, cur) > 0) {
				strs[key] = s
			}
		default:
			return nil, aggField, AggBadField
		}
	}
	if op == "count" {
		for key, n := range counts {
			groups[key] = IntValue(n)
		}
		return groups, "", AggValue
	}
	if strMode {
		for key, s := range strs {
			groups[key] = StringValue(s)
		}
	} else {
		if op == "avg" {
			for key, total := range nums {
				nums[key] = total / counts[key]
			}
		}
		for key, n := range nums {
			groups[key] = IntValue(n)
		}
	}
	return groups, "", AggValue
}

// groupValue maps a grouped fold to the verb's `Map<String, V>`. Keys are
// sorted lexicographically so the insertion-ordered map is deterministic
// across runs and platforms. Each verb's value type is its own domain face:
// count/sum/avg carry Int, a String min/max carries the String extreme. An
// empty set is an empty map (never a sentinel). A bad field stops the run
// (E_RUNTIME) and names the verb, the field, and the verb's own domain; the
// runtime never silently drops a row or a group.
func groupValue(method string, groups map[string]Value, badField string, status AggStatus, line, col int) (Value, *belayerr.Err) {
	if status == AggBadField {
		domain := "an Int value field"
		if aggValueDomain(method) != "Int" {
			domain = "an Int or String value field (the Ordered domain)"
		}
		return nil, belayerr.Runtime(line, col,
			"`"+method+"` needs a String/Atom group field and "+domain+"; `."+badField+"` is missing or has the wrong type", []string{
				"the group field's value must be a String or an Atom: it becomes the map key",
				"the folded value field must be inside the verb's own domain on every in-scope row: " + aggValueDomain(method),
				"a mixed Int/String value set refuses the same way: no Ordered order exists across the shapes",
				"aggregates never skip a non-conforming row: that would be a wrong number",
				"declare a `rows` schema for a compile-time field check, or select declared fields",
			}...)
	}
	if status == AggEmpty {
		return MapValue{}, nil
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make(MapValue, 0, len(keys))
	for _, key := range keys {
		out = append(out, MapEntryValue{Key: StringValue(key), Value: groups[key]})
	}
	return out, nil
}
