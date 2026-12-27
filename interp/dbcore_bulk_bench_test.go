package interp

// The V-3 measurement (verification-concerns.md V-3, owner ruling 2026-12-24:
// DO IT): the rebuild economics at the bulk surface. The instrument is the
// record-surface arc's chunked transaction — `db.insert_for(p, [r…])`, the
// collections form — driven through the REAL write path against the real
// audited go.sqlite child: the capability verb (the interp's bulk dispatch),
// the parent's measured 1 MiB chunking (chunkBulkRows), the MAC'd op stream,
// the per-call cross-frame transaction, and per-row sealed-at-rest encryption
// (the test seal key delivers the SEALED mode the dbcore tests pin). Nothing
// is stubbed.
//
// The corpus: 1,000 records × ~1 KiB of fields per call (the vault-scale
// rebuild's shape — thousands of records, prose-sized payloads). The benchmark
// reports ns/op for ONE bulk call (one batch of 1,000 records), from which the
// records/sec figure is read directly; `-benchtime=1x` is the fresh-empty-table
// batch, longer runs show the cost as the table grows (the child's id stamp is
// `COALESCE(MAX(id),0)+1` over the rowid, O(1), so growth is near-free). The
// frames-per-batch and per-frame byte figures are measured once from
// chunkBulkRows over the SAME corpus with the store's real wire scope — the
// chunking is the parent's, and this is its measurement.
//
// Run: `go test -run='^$' -bench='BenchmarkBulkInsertFor' -benchtime=10x ./interp`
// (the numbers recorded in verification-concerns.md's V-3 section name the
// exact invocation and the machine class — one machine's baseline, the
// regression-tracking reference, not a throughput claim).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/belay-lang/belay/internal/dbproto"
	"github.com/belay-lang/belay/syntax"
)

// bulkBenchRecords / bulkBenchPayloadBytes are the corpus shape: 1,000
// records, each carrying ~1 KiB of String fields.
const (
	bulkBenchRecords      = 1000
	bulkBenchPayloadBytes = 1024
)

// bulkBenchSchema is intentionally absent: the bench reuses the dbcore
// fixtures' declaredRowsSchemas() (the Students shape), which keeps the DDL
// and the seal paths identical to the pinned ones.

// belayDBBinTB is belayDBBinary for benchmarks (the shared sync.Once build).
func belayDBBinTB(tb testing.TB) string {
	belayDBOnce.Do(func() {
		root, err := testRepoRoot()
		if err != nil {
			belayDBErr = err
			return
		}
		dir, err := os.MkdirTemp("", "belay-db-")
		if err != nil {
			belayDBErr = err
			return
		}
		out := filepath.Join(dir, "belay-db")
		// The build runs from the repo root: test binaries execute with the
		// package directory as cwd, and the package path is root-relative.
		build := exec.Command("go", "build", "-o", out, "./cmd/belay-db")
		build.Dir = root
		if out2, err := build.CombinedOutput(); err != nil {
			belayDBErr = err
			tb.Logf("go build output: %s", out2)
			return
		}
		belayDBBin = out
	})
	if belayDBErr != nil {
		tb.Fatalf("build belay-db: %v", belayDBErr)
	}
	return belayDBBin
}

// capOfTB is capOf for benchmarks.
func capOfTB(tb testing.TB, g *Gym, typeName string) Capability {
	tb.Helper()
	cv, ok := g.CapabilityFor(&syntax.Type{Kind: syntax.TypeName, Name: typeName}, "cap").(CapValue)
	if !ok || cv.Cap == nil {
		tb.Fatalf("capability %s: no handle", typeName)
	}
	return cv.Cap
}

// bulkBenchGym installs the persistent sealed SQLite foreign over a fresh
// file — the dbcore sqliteGym path, TB-generic.
func bulkBenchGym(tb testing.TB, dbPath string) *Gym {
	tb.Helper()
	g := NewGym(1, nil)
	g.SetProgram(&Program{RowsSchemas: declaredRowsSchemas()})
	h := &Harness{
		Binaries: map[string]string{"go.sqlite": belayDBBinTB(tb)},
		Timeout:  120 * time.Second,
	}
	g.SetForeignHarness(h)
	decl := &syntax.ForeignDecl{Name: "go.sqlite", Trusted: true}
	if err := g.SetDBForeign(decl, dbPath, "", DBSeal{Key: testSealKeyEnv}); err != nil {
		tb.Fatalf("SetDBForeign: %v", err)
	}
	return g
}

// bulkBenchWriter binds the demo student's write-scoped principal (the seed
// helper's shape, TB-generic).
func bulkBenchWriter(tb testing.TB, g *Gym) PrincipalValue {
	tb.Helper()
	v := g.bind("student@demo.belay", deviceSecretForEmail("student@demo.belay"))
	e, ok := v.(EnumValue)
	if !ok || e.Case != "ok" {
		tb.Fatalf("bind = %v, want ok", v)
	}
	p, ok := e.Payload.(PrincipalValue)
	if !ok {
		tb.Fatalf("bind payload = %T, want PrincipalValue", e.Payload)
	}
	p.Write = true
	// The v2 scope claim must carry a live expiry (the seed helper's note):
	// ten minutes is live for any sane bench run.
	p.ExpiresAt = time.Now().Add(10 * time.Minute).UnixMilli()
	return p
}

// bulkBenchRows builds the corpus: n records, each with a ~1 KiB `name`
// String (a per-record suffix keeps the values distinct, so the child's
// MAX(id)+1 and the sealing both do real per-record work), the `.bulk` Atom
// tag, and the record's ordinal as the Int value.
func bulkBenchRows(n int) ListValue {
	out := make(ListValue, n)
	for i := 0; i < n; i++ {
		name := strings.Repeat("r", bulkBenchPayloadBytes-16) + strings.Repeat("x", 8) + itoaBench(i)
		out[i] = &RowValue{
			Table: "Students",
			Fields: map[string]Value{
				"name":  StringValue(name),
				"tag":   AtomValue(".bulk"),
				"value": IntValue(int64(i)),
			},
		}
	}
	return out
}

// itoaBench is a tiny ordinals-only formatter (no strconv import dance for
// one call site).
func itoaBench(i int) string {
	if i == 0 {
		return "0"
	}
	var digits []byte
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}

// bulkBenchFrames measures the parent's chunking over the SAME corpus with
// the store's REAL wire scope: the frames one 1,000-record call emits and
// their byte sizes. This is the numbers' frames-per-batch and transaction
// shape (the child holds ONE transaction across every frame of the call and
// commits on the Final frame — the transaction size is the whole call).
func bulkBenchFrames(tb testing.TB, g *Gym, sv ScopeValue, rows ListValue) (int, int) {
	tb.Helper()
	fs, ok := g.db.(*dbForeignStore)
	if !ok {
		tb.Fatalf("store = %T, want *dbForeignStore", g.db)
	}
	fields := make([]map[string]dbproto.Value, len(rows))
	for i, el := range rows {
		f, err := rowToWire(el.(*RowValue))
		if err != nil {
			tb.Fatalf("rowToWire: %v", err)
		}
		fields[i] = f
	}
	scope, ok := fs.scopeWire(studentsTable, sv, g.nowMillis())
	if !ok {
		tb.Fatal("scopeWire refused the bench writer")
	}
	chunks, err := chunkBulkRows(dbproto.OpInsertFor, studentsTable, "bench-batch", scope, fields)
	if err != nil {
		tb.Fatalf("chunkBulkRows: %v", err)
	}
	total := 0
	for _, chunk := range chunks {
		req := dbproto.Request{Op: dbproto.OpInsertFor, Table: studentsTable, Scope: scope, Batch: "bench-batch", Final: true, Rows: chunk}
		frame, err := dbproto.FrameRequest(req)
		if err != nil {
			tb.Fatalf("FrameRequest: %v", err)
		}
		total += len(frame)
	}
	return len(chunks), total
}

// BenchmarkBulkInsertFor1KiBBatch is the V-3 instrument: one bulk call of
// 1,000 records × ~1 KiB, driven through the real write path (the capability
// verb, the parent's chunking, the child's cross-frame transaction, sealed
// rows). b.N calls; `-benchtime=1x` is the fresh-table batch, `-benchtime=10x`
// the recorded configuration (10 batches = 10,000 records total).
func BenchmarkBulkInsertFor1KiBBatch(b *testing.B) {
	g := bulkBenchGym(b, filepath.Join(b.TempDir(), "bench.sqlite"))
	p := bulkBenchWriter(b, g)
	sv := g.scopeFromPrincipal(p)
	rows := bulkBenchRows(bulkBenchRecords)
	db := capOfTB(b, g, "DbCapability")

	// The chunking report (b.Log surfaces it under -v): frames per batch and
	// the total wire bytes one call emits.
	frames, frameBytes := bulkBenchFrames(b, g, sv, rows)
	b.Logf("chunking: %d frames, %d wire bytes for %d records × ~%d B fields",
		frames, frameBytes, bulkBenchRecords, bulkBenchPayloadBytes)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := db.Call(nil, "insert_for", []Value{p, rows}, 1, 1)
		if err != nil {
			b.Fatalf("insert_for: %v", err)
		}
		e, ok := v.(EnumValue)
		if !ok || e.Case != "ok" {
			b.Fatalf("insert_for = %v, want ok", v)
		}
	}
}
