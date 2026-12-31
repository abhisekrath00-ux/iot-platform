//go:build windows && hex_journal_native_acceptance

package claim

// Native acceptance for the dormant journal layer on real NTFS. These tests
// wire journalNativeFile to a temporary directory and prove on a real
// filesystem what the synthetic suite proves in memory: append/readback with
// the full record chain, restart-equivalent close/reopen readback, exclusive
// create collision, torn-tail and corruption refusal, and share-mode
// enforcement. They run only when HEX_JOURNAL_NATIVE_ACCEPTANCE=1, inside the
// manual-dispatch windows-native-acceptance job. Product storage stays
// disabled; nothing here wires the journal into any command.
//
// Honest status: a green run proves behavior on one hosted NTFS volume. NTFS
// namespace durability across power loss (G1) and storage-stack power-loss
// behavior (G3) remain unproven; ancestor reparse policy (G2) is probed in
// the prototype acceptance, not here.
import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func journalNativeDir(t *testing.T) string {
	t.Helper()
	if os.Getenv("HEX_JOURNAL_NATIVE_ACCEPTANCE") != "1" {
		t.Skip("native journal acceptance not requested")
	}
	return t.TempDir()
}

// Full sequence on real NTFS: create, append every record through the native
// appender, read back through the native reader, verify outcome and bytes.
func TestCandidateJournalNativeRoundTrip(t *testing.T) {
	for _, withPlan := range []bool{false, true} {
		dir := journalNativeDir(t)
		path := filepath.Join(dir, "attempt.hxj")
		if e := journalNativeCreate(path); e != nil {
			t.Fatalf("native create: %v", e)
		}
		fx := newJournalFixture(t, withPlan)
		steps := journalSteps(fx)
		f := journalNativeFile{path: path}
		h := journalEmptyHead()
		var e error
		for i, s := range steps {
			h, e = journalAppend(f, h, s.typ, s.payload)
			if e != nil {
				t.Fatalf("withPlan=%v native append %d: %v", withPlan, i, e)
			}
		}
		back, records, e := journalVerifyReadback(f)
		if e != nil {
			t.Fatalf("withPlan=%v native readback: %v", withPlan, e)
		}
		if back.state.Outcome != journalOutcomeVerified || back.nextSeq != uint64(len(steps)) {
			t.Fatalf("withPlan=%v outcome %v seq %d", withPlan, back.state.Outcome, back.nextSeq)
		}
		if back.chain != h.chain || back.total != h.total {
			t.Fatalf("withPlan=%v chain/total mismatch after native round trip", withPlan)
		}
		for i, rec := range records {
			if rec.Type != steps[i].typ || !bytes.Equal(rec.Payload, steps[i].payload) {
				t.Fatalf("withPlan=%v record %d mismatch", withPlan, i)
			}
		}
		// Exact byte count on disk matches the append-side accounting.
		info, e := os.Stat(path)
		if e != nil {
			t.Fatal(e)
		}
		if info.Size() != int64(h.total) {
			t.Fatalf("withPlan=%v file size %d want %d", withPlan, info.Size(), h.total)
		}
	}
}

// Restart equivalent: after every append, a fresh reader (all handles closed
// and reopened) sees exactly the expected prefix outcome.
func TestCandidateJournalNativePrefixes(t *testing.T) {
	dir := journalNativeDir(t)
	path := filepath.Join(dir, "attempt.hxj")
	if e := journalNativeCreate(path); e != nil {
		t.Fatal(e)
	}
	fx := newJournalFixture(t, true)
	steps := journalSteps(fx)
	want := []journalOutcome{
		journalOutcomeNone,
		journalOutcomeIncomplete,
		journalOutcomeIncomplete,
		journalOutcomeIncomplete,
		journalOutcomeIncomplete,
		journalOutcomeUncertain,
		journalOutcomeVerified,
		journalOutcomeVerified,
	}
	f := journalNativeFile{path: path}
	h := journalEmptyHead()
	for k := 0; k <= len(steps); k++ {
		back, _, e := journalVerifyReadback(f)
		if e != nil {
			t.Fatalf("prefix %d readback: %v", k, e)
		}
		if back.state.Outcome != want[k] {
			t.Fatalf("prefix %d outcome %v want %v", k, back.state.Outcome, want[k])
		}
		if k == len(steps) {
			break
		}
		h, e = journalAppend(f, h, steps[k].typ, steps[k].payload)
		if e != nil {
			t.Fatalf("append %d: %v", k, e)
		}
	}
}

// The exclusive create is the documented attempt-gate collision signal.
func TestCandidateJournalNativeExclusiveCreate(t *testing.T) {
	dir := journalNativeDir(t)
	path := filepath.Join(dir, "attempt.hxj")
	if e := journalNativeCreate(path); e != nil {
		t.Fatal(e)
	}
	if e := journalNativeCreate(path); e == nil {
		t.Fatal("native exclusive create replay allowed")
	}
	// The failed second create must not have disturbed the first journal.
	f := journalNativeFile{path: path}
	if back, _, e := journalVerifyReadback(f); e != nil || back.state.Outcome != journalOutcomeNone {
		t.Fatalf("journal changed after collision: %v %v", back.state.Outcome, e)
	}
}

// A torn or corrupted journal on real NTFS is refused, never repaired.
func TestCandidateJournalNativeTornAndCorrupt(t *testing.T) {
	dir := journalNativeDir(t)
	path := filepath.Join(dir, "attempt.hxj")
	if e := journalNativeCreate(path); e != nil {
		t.Fatal(e)
	}
	fx := newJournalFixture(t, false)
	steps := journalSteps(fx)
	f := journalNativeFile{path: path}
	h := journalEmptyHead()
	var e error
	for i, s := range steps {
		h, e = journalAppend(f, h, s.typ, s.payload)
		if e != nil {
			t.Fatalf("append %d: %v", i, e)
		}
	}
	full, e := os.ReadFile(path)
	if e != nil || len(full) != h.total {
		t.Fatalf("native read for fault setup: %v", e)
	}
	// Torn tail: truncate mid-record and at a mid-header cut.
	for _, cut := range []int{h.total - 3, h.total - len(steps[len(steps)-1].payload) - journalHeaderSize + 7} {
		torn := filepath.Join(dir, "torn.hxj")
		if e = os.WriteFile(torn, full[:cut], 0600); e != nil {
			t.Fatal(e)
		}
		if _, _, e = journalVerifyReadback(journalNativeFile{path: torn}); e == nil {
			t.Fatalf("torn cut %d accepted natively", cut)
		}
	}
	// Single-byte corruption anywhere must fail validation.
	for _, at := range []int{0, journalHeaderSize + 1, h.total / 2, h.total - 1} {
		mut := append([]byte(nil), full...)
		mut[at] ^= 0x01
		bad := filepath.Join(dir, "corrupt.hxj")
		if e = os.WriteFile(bad, mut, 0600); e != nil {
			t.Fatal(e)
		}
		if _, _, e = journalVerifyReadback(journalNativeFile{path: bad}); e == nil {
			t.Fatalf("bit flip at %d accepted natively", at)
		}
	}
}

// The native open shares reads only: while a read handle is open, a write
// open and a delete must fail, and the journal survives both attempts.
func TestCandidateJournalNativeSharing(t *testing.T) {
	dir := journalNativeDir(t)
	path := filepath.Join(dir, "attempt.hxj")
	if e := journalNativeCreate(path); e != nil {
		t.Fatal(e)
	}
	fx := newJournalFixture(t, false)
	f := journalNativeFile{path: path}
	h, e := journalAppend(f, journalEmptyHead(), journalRecGenesis, fx.genesis)
	if e != nil {
		t.Fatal(e)
	}
	handle, e := journalNativeOpen(path, windows.FILE_GENERIC_READ, windows.OPEN_EXISTING)
	if e != nil {
		t.Fatal(e)
	}
	if w, we := os.OpenFile(path, os.O_WRONLY, 0); we == nil {
		w.Close()
		windows.CloseHandle(handle)
		t.Fatal("write open allowed while native read handle held")
	}
	if re := os.Remove(path); re == nil {
		windows.CloseHandle(handle)
		t.Fatal("delete allowed while native read handle held")
	}
	if e = windows.CloseHandle(handle); e != nil {
		t.Fatal(e)
	}
	// After the handle closes, appends keep working and the chain is intact.
	if _, e = journalAppend(f, h, journalRecIdentityKey, fx.key); e != nil {
		t.Fatalf("append after sharing probe: %v", e)
	}
	back, _, e := journalVerifyReadback(f)
	if e != nil || !back.state.HasKey {
		t.Fatalf("journal damaged by sharing probe: %v", e)
	}
}

// The native layer enforces its own record bounds even when called directly.
func TestCandidateJournalNativeBounds(t *testing.T) {
	dir := journalNativeDir(t)
	path := filepath.Join(dir, "attempt.hxj")
	if e := journalNativeCreate(path); e != nil {
		t.Fatal(e)
	}
	f := journalNativeFile{path: path}
	if e := f.AppendJournalRecord(nil); e == nil {
		t.Fatal("empty record accepted natively")
	}
	if e := f.AppendJournalRecord(make([]byte, journalHeaderSize+journalMaxPayload+1)); e == nil {
		t.Fatal("oversize record accepted natively")
	}
	back, records, e := journalVerifyReadback(f)
	if e != nil || back.state.Outcome != journalOutcomeNone || len(records) != 0 {
		t.Fatalf("bounds probe mutated journal: %v", e)
	}
}

// Reparse refusal at the journal open: a symbolic link substituted for the
// journal file must be refused even though it points at a valid journal.
func TestCandidateJournalNativeReparseRefusal(t *testing.T) {
	dir := journalNativeDir(t)
	real := filepath.Join(dir, "real.hxj")
	if e := journalNativeCreate(real); e != nil {
		t.Fatal(e)
	}
	fx := newJournalFixture(t, false)
	if _, e := journalAppend(journalNativeFile{path: real}, journalEmptyHead(), journalRecGenesis, fx.genesis); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(dir, "linked.hxj")
	if e := os.Symlink(real, link); e != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", e)
	}
	if e := journalNativeCreate(link); e == nil {
		t.Fatal("create through symlink accepted")
	}
	f := journalNativeFile{path: link}
	if _, _, e := journalVerifyReadback(f); e == nil {
		t.Fatal("read through symlink accepted")
	}
	if e := f.AppendJournalRecord([]byte("probe")); e == nil {
		t.Fatal("append through symlink accepted")
	}
}
