package claim

// Synthetic journal suite. Proves record logic, chain integrity, the state
// machine and torn-tail refusal against an in-memory sink. These tests are
// the Tier 1 fault-injection mirror of the Linux store fault checkpoints:
// crash after directory, after key, after intent, after plan, after started,
// before request, after verified response and after saved response map to
// journal prefixes; partial writes map to injected short writes and the
// exhaustive truncation scan. Native Windows durability, ACL, reparse and
// power-loss behavior are NOT proven here (gaps G1-G3); this suite proves
// logic only.
import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
)

type memoryJournal struct {
	bytes      []byte
	shortWrite int  // >=0: next append stores only this many bytes, then errors
	flushFails bool // next append stores all bytes but reports a flush failure
	appends    int
}

func (m *memoryJournal) AppendJournalRecord(record []byte) error {
	if m.shortWrite >= 0 {
		n := m.shortWrite
		m.shortWrite = -1
		m.bytes = append(m.bytes, record[:n]...)
		return fmt.Errorf("injected write failure")
	}
	m.bytes = append(m.bytes, record...)
	m.appends++
	if m.flushFails {
		m.flushFails = false
		return fmt.Errorf("injected flush failure")
	}
	return nil
}

func (m *memoryJournal) ReadJournal() ([]byte, error) { return m.bytes, nil }

type journalStep struct {
	typ     uint16
	payload []byte
}

type journalFixture struct {
	genesis  []byte
	key      []byte
	intent   []byte
	plan     []byte
	started  []byte
	response []byte
	manifest []byte
}

func newJournalFixture(t *testing.T, withPlan bool) journalFixture {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	der, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		t.Fatal(e)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	csrDER, e := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "serial-1"}}, key)
	if e != nil {
		t.Fatal(e)
	}
	csrPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER}))
	idSum := sha256.Sum256([]byte("attempt-id-fixture"))
	attempt := hex.EncodeToString(idSum[:])
	pinSum := sha256.Sum256([]byte("pin"))
	pin := hex.EncodeToString(pinSum[:])
	rootsSum := sha256.Sum256([]byte("roots"))
	roots := hex.EncodeToString(rootsSum[:])
	genesis, e := journalGenesisHead(attempt, "https://server.example", "serial-1", "tenant-1", pin, roots, "2026-11-30T00:00:00Z")
	if e != nil {
		t.Fatal(e)
	}
	intent, e := json.Marshal(candidateIntent{ID: attempt, Server: "https://server.example", Serial: "serial-1", CSR: csrPEM, Tenant: "tenant-1", ResponsePin: pin, DeviceRoots: roots})
	if e != nil {
		t.Fatal(e)
	}
	fx := journalFixture{genesis: genesis, key: keyPEM, intent: intent, started: JournalStartedUncertain, response: []byte(`{"manifest":"signed-bytes"}`), manifest: []byte(`{"prepared":true}`)}
	if withPlan {
		intentSum := sha256.Sum256(intent)
		plan, e := json.Marshal(candidateInstallPlan{Version: 3, Attempt: attempt, IntentSHA256: hex.EncodeToString(intentSum[:]), Phase: "prepared"})
		if e != nil {
			t.Fatal(e)
		}
		fx.plan = plan
		fx.started = JournalStartedInstall
	}
	return fx
}

func journalSteps(fx journalFixture) []journalStep {
	steps := []journalStep{
		{journalRecGenesis, fx.genesis},
		{journalRecIdentityKey, fx.key},
		{journalRecIntent, fx.intent},
	}
	if fx.plan != nil {
		steps = append(steps, journalStep{journalRecInstallPlan, fx.plan})
	}
	steps = append(steps,
		journalStep{journalRecStarted, fx.started},
		journalStep{journalRecResponse, fx.response},
		journalStep{journalRecPreparedManifest, fx.manifest},
	)
	return steps
}

func journalBuild(t *testing.T, m *memoryJournal, steps []journalStep, count int) {
	t.Helper()
	h := journalEmptyHead()
	var e error
	for i := 0; i < count && i < len(steps); i++ {
		h, e = journalAppend(m, h, steps[i].typ, steps[i].payload)
		if e != nil {
			t.Fatalf("append %d: %v", i, e)
		}
	}
}

func TestCandidateJournalRoundTrip(t *testing.T) {
	for _, withPlan := range []bool{false, true} {
		fx := newJournalFixture(t, withPlan)
		m := &memoryJournal{shortWrite: -1}
		steps := journalSteps(fx)
		journalBuild(t, m, steps, len(steps))
		h, records, e := journalVerifyReadback(m)
		if e != nil {
			t.Fatal(e)
		}
		if h.state.Outcome != journalOutcomeVerified || !h.state.HasResponse || !h.state.HasManifest {
			t.Fatalf("withPlan=%v outcome %v", withPlan, h.state.Outcome)
		}
		if len(records) != len(steps) {
			t.Fatalf("records %d want %d", len(records), len(steps))
		}
		for i, rec := range records {
			if rec.Type != steps[i].typ || !bytes.Equal(rec.Payload, steps[i].payload) {
				t.Fatalf("record %d payload mismatch", i)
			}
		}
		if !bytes.Equal(h.state.Started, fx.started) {
			t.Fatal("started payload mismatch")
		}
	}
}

// Crash-at-checkpoint mirror: every legal prefix lands in its exact outcome.
func TestCandidateJournalOutcomesByPrefix(t *testing.T) {
	fx := newJournalFixture(t, true)
	steps := journalSteps(fx)
	// genesis, key, intent, plan, started, response, manifest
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
	for k := 0; k <= len(steps); k++ {
		m := &memoryJournal{shortWrite: -1}
		journalBuild(t, m, steps, k)
		h, _, e := journalVerifyReadback(m)
		if e != nil {
			t.Fatalf("prefix %d: %v", k, e)
		}
		if h.state.Outcome != want[k] {
			t.Fatalf("prefix %d outcome %v want %v", k, h.state.Outcome, want[k])
		}
	}
}

// Exhaustive torn-tail scan: every truncation point either parses as the
// exact prefix outcome (cut on a record boundary) or errors. A torn journal
// is never accepted as a later state, and verified is never reachable from
// torn bytes.
func TestCandidateJournalTruncationScan(t *testing.T) {
	fx := newJournalFixture(t, false)
	m := &memoryJournal{shortWrite: -1}
	steps := journalSteps(fx)
	journalBuild(t, m, steps, len(steps))
	full := append([]byte(nil), m.bytes...)
	boundaries := map[int]journalOutcome{0: journalOutcomeNone}
	off := 0
	prefixOutcome := []journalOutcome{journalOutcomeNone, journalOutcomeIncomplete, journalOutcomeIncomplete, journalOutcomeIncomplete, journalOutcomeUncertain, journalOutcomeVerified, journalOutcomeVerified}
	for i, s := range steps {
		off += journalHeaderSize + len(s.payload)
		boundaries[off] = prefixOutcome[i+1]
	}
	for cut := 0; cut <= len(full); cut++ {
		h, _, e := journalParse(full[:cut])
		if want, ok := boundaries[cut]; ok {
			if e != nil {
				t.Fatalf("boundary cut %d: %v", cut, e)
			}
			if h.state.Outcome != want {
				t.Fatalf("boundary cut %d outcome %v want %v", cut, h.state.Outcome, want)
			}
			continue
		}
		if e == nil {
			t.Fatalf("torn cut %d accepted with outcome %v", cut, h.state.Outcome)
		}
	}
}

// Any single-byte corruption anywhere must fail validation.
func TestCandidateJournalBitFlip(t *testing.T) {
	fx := newJournalFixture(t, false)
	m := &memoryJournal{shortWrite: -1}
	journalBuild(t, m, journalSteps(fx), 4) // genesis, key, intent, started
	full := append([]byte(nil), m.bytes...)
	for i := 0; i < len(full); i++ {
		mut := append([]byte(nil), full...)
		mut[i] ^= 0x01
		if h, _, e := journalParse(mut); e == nil {
			t.Fatalf("bit flip at %d accepted with outcome %v", i, h.state.Outcome)
		}
	}
}

func TestCandidateJournalOrderViolations(t *testing.T) {
	fx := newJournalFixture(t, true)
	cases := []struct {
		name  string
		steps []journalStep
	}{
		{"genesis twice", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecGenesis, fx.genesis}}},
		{"key before genesis", []journalStep{{journalRecIdentityKey, fx.key}}},
		{"response before started", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}, {journalRecResponse, fx.response}}},
		{"started twice", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}, {journalRecStarted, JournalStartedUncertain}, {journalRecStarted, JournalStartedUncertain}}},
		{"plan after started", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}, {journalRecStarted, JournalStartedUncertain}, {journalRecInstallPlan, fx.plan}}},
		{"manifest before response", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}, {journalRecStarted, JournalStartedUncertain}, {journalRecPreparedManifest, fx.manifest}}},
		{"install start without plan", []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}, {journalRecStarted, JournalStartedInstall}}},
		{"unknown type", []journalStep{{journalRecGenesis, fx.genesis}, {uint16(99), []byte("x")}}},
	}
	for _, c := range cases {
		m := &memoryJournal{shortWrite: -1}
		h := journalEmptyHead()
		var e error
		for i, s := range c.steps {
			h, e = journalAppend(m, h, s.typ, s.payload)
			if e != nil {
				if i != len(c.steps)-1 {
					t.Fatalf("%s: early step %d failed: %v", c.name, i, e)
				}
			}
		}
		if e == nil {
			t.Fatalf("%s: accepted", c.name)
		}
	}
}

func TestCandidateJournalStartedExactness(t *testing.T) {
	fx := newJournalFixture(t, false)
	prefix := []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}, {journalRecIntent, fx.intent}}
	for _, bad := range [][]byte{[]byte("uncertain"), []byte("UNCERTAIN\n"), []byte("uncertain \n"), []byte("uncertain\n\n"), []byte("x")} {
		m := &memoryJournal{shortWrite: -1}
		h := journalEmptyHead()
		var e error
		for _, s := range prefix {
			h, e = journalAppend(m, h, s.typ, s.payload)
			if e != nil {
				t.Fatal(e)
			}
		}
		if _, e = journalAppend(m, h, journalRecStarted, bad); e == nil {
			t.Fatalf("bad started payload %q accepted", bad)
		}
	}
}

func TestCandidateJournalBounds(t *testing.T) {
	fx := newJournalFixture(t, false)
	m := &memoryJournal{shortWrite: -1}
	h := journalEmptyHead()
	var e error
	if h, e = journalAppend(m, h, journalRecGenesis, fx.genesis); e != nil {
		t.Fatal(e)
	}
	if _, e = journalAppend(m, h, journalRecIdentityKey, make([]byte, journalMaxPayload+1)); e == nil {
		t.Fatal("oversize payload accepted")
	}
	// Total bound: drive the head total near the 512 KiB bound (the head is
	// the append-side accounting), then a max-size response must refuse.
	big := make([]byte, journalMaxPayload)
	h2 := h
	var e2 error
	h2, e2 = journalAppend(m, h2, journalRecIdentityKey, fx.key)
	if e2 != nil {
		t.Fatal(e2)
	}
	h2, e2 = journalAppend(m, h2, journalRecIntent, fx.intent)
	if e2 != nil {
		t.Fatal(e2)
	}
	h2, e2 = journalAppend(m, h2, journalRecStarted, fx.started)
	if e2 != nil {
		t.Fatal(e2)
	}
	h2.total = journalMaxTotal - journalHeaderSize - len(big) + 1
	if _, e2 = journalAppend(m, h2, journalRecResponse, big); e2 == nil {
		t.Fatal("journal total bound not enforced")
	}
}

func TestCandidateJournalFaultInjection(t *testing.T) {
	fx := newJournalFixture(t, false)
	steps := journalSteps(fx)
	// Short write on the response record: append reports failure, the torn
	// bytes are preserved, and parse refuses rather than truncating (D3).
	m := &memoryJournal{shortWrite: -1}
	h := journalEmptyHead()
	var e error
	for _, s := range steps[:4] {
		h, e = journalAppend(m, h, s.typ, s.payload)
		if e != nil {
			t.Fatal(e)
		}
	}
	m.shortWrite = 17
	if _, e = journalAppend(m, h, journalRecResponse, fx.response); e == nil {
		t.Fatal("short write not reported")
	}
	if _, _, e = journalParse(m.bytes); e == nil {
		t.Fatal("torn journal accepted after short write")
	}
	// Flush failure after a full write: caller sees an error, the content is
	// nonetheless present and parses as verified. This is the documented
	// recover-first case: never trust the write result, re-read and recover.
	m2 := &memoryJournal{shortWrite: -1}
	h2 := journalEmptyHead()
	for _, s := range steps[:4] {
		h2, e = journalAppend(m2, h2, s.typ, s.payload)
		if e != nil {
			t.Fatal(e)
		}
	}
	m2.flushFails = true
	if _, e = journalAppend(m2, h2, journalRecResponse, fx.response); e == nil {
		t.Fatal("flush failure not reported")
	}
	h3, _, e := journalVerifyReadback(m2)
	if e != nil {
		t.Fatal(e)
	}
	if h3.state.Outcome != journalOutcomeVerified {
		t.Fatalf("readback after flush failure: %v", h3.state.Outcome)
	}
}

func TestCandidateJournalGenesisAndIntentMismatch(t *testing.T) {
	fx := newJournalFixture(t, false)
	var wrong candidateIntent
	if e := json.Unmarshal(fx.intent, &wrong); e != nil {
		t.Fatal(e)
	}
	wrong.Serial = "serial-2"
	badIntent, e := json.Marshal(wrong)
	if e != nil {
		t.Fatal(e)
	}
	m := &memoryJournal{shortWrite: -1}
	h := journalEmptyHead()
	for _, s := range []journalStep{{journalRecGenesis, fx.genesis}, {journalRecIdentityKey, fx.key}} {
		h, e = journalAppend(m, h, s.typ, s.payload)
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e = journalAppend(m, h, journalRecIntent, badIntent); e == nil {
		t.Fatal("intent differing from genesis accepted")
	}
	// Rollback check: a shorter valid journal cannot masquerade as a later
	// state; parsing the genesis+key+intent prefix classifies incomplete.
	m2 := &memoryJournal{shortWrite: -1}
	journalBuild(t, m2, journalSteps(fx), 3)
	h2, _, e := journalVerifyReadback(m2)
	if e != nil {
		t.Fatal(e)
	}
	if h2.state.Outcome != journalOutcomeIncomplete {
		t.Fatalf("prefix rollback outcome %v", h2.state.Outcome)
	}
}

func TestCandidateJournalBadGenesis(t *testing.T) {
	for _, mutate := range []func(g *journalGenesis){
		func(g *journalGenesis) { g.Version = 2 },
		func(g *journalGenesis) { g.Attempt = "zz" + g.Attempt[2:] },
		func(g *journalGenesis) { g.Serial = "" },
		func(g *journalGenesis) { g.ResponsePin = strings.Repeat("00", 31) },
	} {
		g := journalGenesis{1, strings.Repeat("ab", 32), "https://server.example", "serial-1", "tenant-1", strings.Repeat("cd", 32), strings.Repeat("ef", 32), "2026-11-30T00:00:00Z"}
		mutate(&g)
		raw, e := json.Marshal(g)
		if e != nil {
			t.Fatal(e)
		}
		m := &memoryJournal{shortWrite: -1}
		if _, e = journalAppend(m, journalEmptyHead(), journalRecGenesis, raw); e == nil {
			t.Fatalf("bad genesis accepted: %+v", g)
		}
	}
}
