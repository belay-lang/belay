package check_test

import (
	"strings"
	"testing"

	belayerr "github.com/belay-lang/belay/errors"
)

// The natural-key marker's checker face (record-surface arc I1,
// design-record-surface §4.1): `field: Type key` on a rows schema declares
// the table's natural key. The checker is the marker's authority — at most
// one key per schema, never on a Secret field (the key is the record's PUBLIC
// identity), and never outside a rows schema (on a `type` or `body` field it
// has no meaning). The metadata carries `KeyFields` composite-ready from day
// one, so a later composite key is a validation relaxation, never a plumbing
// change.

// keyedEntrySrc renders a minimal keyed-schema program around one schema
// body, so every case in this file checks the SAME shape: a rows schema, a
// role/scope pair, and one route-surface fn that exercises the schema's
// record constructor.
func keyedEntrySrc(schemaBody string) string {
	return schemaBody + `
role Student
scope Student(id: Int) for Student

fn work(p: Principal<Student>, db: DbRead) -> Int
{
  let s = Entry.scoped(p)
  let _ = s.count()
  0
}
`
}

// TestRowsKeySingleAccepted pins the positive face: exactly one `key` field
// on a rows schema checks clean — the marker changes no admission rule for
// the record constructor, and the checker emits no error for it.
func TestRowsKeySingleAccepted(t *testing.T) {
	res := checkSource(t, keyedEntrySrc(`rows Entry {
  path: String key
  title: String
}
`))
	if len(res.Errors) != 0 {
		t.Fatalf("single-key schema errors = %v, want none", res.Errors)
	}
}

// TestRowsKeyTwoKeysRefused pins the one-key rule: a second `key` field in
// one rows schema is E_ROW_KEY — a table's natural key is exactly one field
// today; the metadata is composite-ready, so a later composite key is a
// relaxation of THIS refusal, not a second marker. The diagnostic names the
// already-declared key, so an agent repairs without reading the source.
func TestRowsKeyTwoKeysRefused(t *testing.T) {
	res := checkSource(t, keyedEntrySrc(`rows Entry {
  path: String key
  title: String
  n: Int key
}
`))
	errs := errorsWithCode(res.Errors, belayerr.ERowKey)
	if len(errs) != 1 {
		t.Fatalf("E_ROW_KEY count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"`path`", "exactly one", "n"} {
		if !strings.Contains(joined, want) {
			t.Errorf("E_ROW_KEY diagnostic missing %q:\n%s", want, joined)
		}
	}
}

// TestRowsKeyOnSecretRefused pins the secrecy face: a `key` marker on a
// Secret<String> field is E_ROW_KEY — a secret key is a contradiction, the
// key is the record's public identity the belt reads. The hint names the
// repair (plain scalar key, the secret in its own Secret field).
func TestRowsKeyOnSecretRefused(t *testing.T) {
	res := checkSource(t, keyedEntrySrc(`rows Credentials {
  label: String
  password: Secret<String> key
}
`))
	errs := errorsWithCode(res.Errors, belayerr.ERowKey)
	if len(errs) != 1 {
		t.Fatalf("E_ROW_KEY count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"Secret<String>", "public identity"} {
		if !strings.Contains(joined, want) {
			t.Errorf("E_ROW_KEY diagnostic missing %q:\n%s", want, joined)
		}
	}
}

// TestRowsKeyOutsideRowsRefused pins the surface rule: the marker is a
// rows-schema surface. On a `type` field and on a `body` field it has no
// meaning — both are E_ROW_KEY naming the schema that carries the stray
// marker.
func TestRowsKeyOutsideRowsRefused(t *testing.T) {
	t.Run("type_field", func(t *testing.T) {
		res := checkSource(t, `type Holder {
  path: String key
}

role Student
scope Student(id: Int) for Student

fn work(p: Principal<Student>) -> Int
{
  0
}
`)
		errs := errorsWithCode(res.Errors, belayerr.ERowKey)
		if len(errs) != 1 {
			t.Fatalf("E_ROW_KEY count = %d, want 1; errors: %v", len(errs), res.Errors)
		}
		if !strings.Contains(errs[0].Msg, "Holder") || !strings.Contains(errs[0].Msg, "`path`") {
			t.Errorf("E_ROW_KEY message = %q, want the type schema and field named", errs[0].Msg)
		}
	})
	t.Run("body_field", func(t *testing.T) {
		res := checkSource(t, `body Claim {
  path: String key
  value: Int
}

role Student
scope Student(id: Int) for Student

route POST /work (p: Principal<Student>) body Claim -> Int
{
  0
}
`)
		errs := errorsWithCode(res.Errors, belayerr.ERowKey)
		if len(errs) != 1 {
			t.Fatalf("E_ROW_KEY count = %d, want 1; errors: %v", len(errs), res.Errors)
		}
		if !strings.Contains(errs[0].Msg, "Claim") || !strings.Contains(errs[0].Msg, "`path`") {
			t.Errorf("E_ROW_KEY message = %q, want the body schema and field named", errs[0].Msg)
		}
	})
}

// TestKeyedVerbsOnKeylessTableRefused pins the keyed verbs' keyless gate
// (record-surface arc I2, design-record-surface §4.3): `db.upsert_for`,
// `db.row_for_key`, and `db.delete_for_key` on a table that declares no
// `key` field are E_TYPE naming the verb and the schema — a keyless table
// has nothing to conflict on or select by, so the refusal is AT CHECK and
// there is no silent plain-insert fallback. The diagnostic's hint names the
// repair (mark the natural key), not a verb switch.
func TestKeyedVerbsOnKeylessTableRefused(t *testing.T) {
	keyless := `rows Entry {
  path: String
  n: Int
}

role Student
scope Student(id: Int) for Student
`
	for _, tc := range []struct {
		verb string
		ret  string
		call string
	}{
		{"upsert_for", "Result<Row, DbError>", `db.upsert_for(p, Entry(path: "/a", n: 1))`},
		{"row_for_key", "Result<Row, DbError>", `db.row_for_key(p, "/a")`},
		{"delete_for_key", "Result<Unit, DbError>", `db.delete_for_key(p, "/a")`},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			src := keyless + `
fn work(p: Principal<Student, Write>, db: DbRead) -> ` + tc.ret + `
{
  ` + tc.call + `
}
`
			res := checkSource(t, src)
			errs := errorsWithCode(res.Errors, belayerr.EType)
			if len(errs) != 1 {
				t.Fatalf("E_TYPE count = %d, want 1; errors: %v", len(errs), res.Errors)
			}
			joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
			for _, want := range []string{"`" + tc.verb + "`", "`Entry`", "no `key` field", "String key"} {
				if !strings.Contains(joined, want) {
					t.Errorf("keyless-refusal diagnostic missing %q:\n%s", want, joined)
				}
			}
		})
	}
}

// TestKeyedVerbsOnKeyedTableCheckClean is the positive control for the same
// gate: the three keyed verbs over a keyed schema check clean, and the key
// argument type-checks against the declared key field's type (an Int key
// refuses a String argument — the argument is the key field's type, never a
// loose string).
func TestKeyedVerbsOnKeyedTableCheckClean(t *testing.T) {
	keyed := `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn work(p: Principal<Student, Write>, db: DbRead) -> Result<Unit, DbError>
{
  let a = db.upsert_for(p, Entry(path: "/a", n: 1))
  let b = db.row_for_key(p, "/a")
  let _ = a
  let _ = b
  db.delete_for_key(p, "/b")
}
`
	if res := checkSource(t, keyed); len(res.Errors) != 0 {
		t.Fatalf("keyed verbs errors = %v, want none", res.Errors)
	}

	// The key argument is the key field's type: an Int key field refuses a
	// String argument.
	intKey := `rows Counters {
  slot: Int key
  hits: Int
}

role Student
scope Student(id: Int) for Student

fn work(p: Principal<Student>, db: DbRead) -> Result<Row, DbError>
{
  db.row_for_key(p, "one")
}
`
	res := checkSource(t, intKey)
	errs := errorsWithCode(res.Errors, belayerr.EType)
	if len(errs) != 1 {
		t.Fatalf("E_TYPE count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"String", "Int", "key field"} {
		if !strings.Contains(joined, want) {
			t.Errorf("key-argument diagnostic missing %q:\n%s", want, joined)
		}
	}
}

// keyedBulkSrc renders the keyed-schema program the bulk pins check around:
// the same keyed schema every other pin in this file uses, plus a keyless
// second table for the per-record refusal.
func keyedBulkSrc(schemaExtra string) string {
	return `rows Entry {
  path: String key
  n: Int
}

` + schemaExtra + `role Student
scope Student(id: Int) for Student

`
}

// TestKeyedBulkFormsCheckClean pins the collections form's checker face
// (consumer-feedback arc I1, design-consumer-feedback §2 — R12): a list
// literal is admitted where the record was admitted — bulk is a FORM of the
// same keyed verb, not a family member. The return annotations ARE the
// result-type pins: the bulk upsert returns the stamped rows as a list
// (`Result<List<Row>, DbError>`) and the bulk delete stays
// `Result<Unit, DbError>` all-or-nothing (ruling 2: no count surface), while
// the SINGLE forms are unchanged beside them (`Result<Row, DbError>` /
// `Result<Unit, DbError>`). A mismatch is the standard flow boundary, E_TYPE.
func TestKeyedBulkFormsCheckClean(t *testing.T) {
	for _, tc := range []struct {
		name string
		ret  string
		call string
	}{
		{"bulk_upsert_list", "Result<List<Row>, DbError>", `db.upsert_for(p, [Entry(path: "/a", n: 1), Entry(path: "/b", n: 2)])`},
		{"bulk_delete_list", "Result<Unit, DbError>", `db.delete_for_key(p, ["/a", "/b"])`},
		{"single_upsert", "Result<Row, DbError>", `db.upsert_for(p, Entry(path: "/c", n: 3))`},
		{"single_delete", "Result<Unit, DbError>", `db.delete_for_key(p, "/c")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := keyedBulkSrc("") + `
fn work(p: Principal<Student, Write>, db: DbRead) -> ` + tc.ret + `
{
  ` + tc.call + `
}
`
			if res := checkSource(t, src); len(res.Errors) != 0 {
				t.Fatalf("%s errors = %v, want none", tc.name, res.Errors)
			}
		})
	}
}

// TestKeyedBulkPerRecordKeylessRefused pins the per-record keyless gate on
// the bulk form (design-consumer-feedback §2): every element of the list
// resolves its own schema and carries its own keyed gate — a record whose
// schema declares no `key` field refuses AT CHECK (E_TYPE naming the verb
// and THAT record's schema), so a list cannot smuggle a keyless table past
// the gate one element at a time. The diagnostic is the single form's
// KeyedVerbNeedsKey text, emitted per record.
func TestKeyedBulkPerRecordKeylessRefused(t *testing.T) {
	src := keyedBulkSrc(`rows Notes {
  title: String
}

`) + `
fn work(p: Principal<Student, Write>, db: DbRead) -> Result<List<Row>, DbError>
{
  db.upsert_for(p, [Entry(path: "/a", n: 1), Notes(title: "hi")])
}
`
	res := checkSource(t, src)
	errs := errorsWithCode(res.Errors, belayerr.EType)
	if len(errs) != 1 {
		t.Fatalf("E_TYPE count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"`upsert_for`", "`Notes`", "no `key` field"} {
		if !strings.Contains(joined, want) {
			t.Errorf("per-record keyless diagnostic missing %q:\n%s", want, joined)
		}
	}
}

// TestKeyedBulkDeleteElementTypeRefused pins the per-element key-type
// boundary on the bulk delete: each list element is checked against the
// declared key field's type exactly as the single form's argument is, so a
// mistyped element refuses with the standard flow boundary (E_TYPE naming
// both types) — the whole call is a form, the element check is unchanged.
func TestKeyedBulkDeleteElementTypeRefused(t *testing.T) {
	src := keyedBulkSrc("") + `
fn work(p: Principal<Student, Write>, db: DbRead) -> Result<Unit, DbError>
{
  db.delete_for_key(p, [1, "one"])
}
`
	res := checkSource(t, src)
	errs := errorsWithCode(res.Errors, belayerr.EType)
	if len(errs) != 1 {
		t.Fatalf("E_TYPE count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"String", "Int", "key field"} {
		if !strings.Contains(joined, want) {
			t.Errorf("element-type diagnostic missing %q:\n%s", want, joined)
		}
	}
}

// TestRowForKeyListRefused pins the read's surface: `row_for_key` stays
// SINGLE per the design (its list form is not a named need — a keyed read of
// one key is one row), so a list argument against the key field's declared
// type refuses with the standard flow boundary (E_TYPE naming both types),
// exactly as any other mistyped key argument would.
func TestRowForKeyListRefused(t *testing.T) {
	src := keyedBulkSrc("") + `
fn work(p: Principal<Student>, db: DbRead) -> Result<Row, DbError>
{
  db.row_for_key(p, ["/a"])
}
`
	res := checkSource(t, src)
	errs := errorsWithCode(res.Errors, belayerr.EType)
	if len(errs) != 1 {
		t.Fatalf("E_TYPE count = %d, want 1; errors: %v", len(errs), res.Errors)
	}
	joined := errs[0].Msg + "\n" + strings.Join(errs[0].Hints, "\n")
	for _, want := range []string{"List<...>", "String", "collection literal"} {
		if !strings.Contains(joined, want) {
			t.Errorf("row_for_key list diagnostic missing %q:\n%s", want, joined)
		}
	}
}
