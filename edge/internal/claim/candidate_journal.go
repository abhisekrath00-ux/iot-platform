package claim

// Candidate attempt journal (Tier 1 of the approved Windows retained-state
// design): a single append-only, hash-chained record file per attempt that
// reproduces the exact semantics of the Linux marker-file set (identity.key,
// candidate-intent.json, candidate-install-plan.json, candidate-started,
// candidate-response.json, prepared-manifest.json).
//
// This file is the platform-neutral core: record format, chain, state
// machine and bounds. The Windows native append/read layer lives in
// candidate_journal_windows.go and is deliberately unwired: candidateOpenStore
// on Windows stays the fail-closed stub, and no product command reaches this
// code. Linux keeps its marker-file store unchanged.
//
// Honest status: everything here is logic proven by synthetic local tests
// only. NTFS namespace durability (gap G1), the OBJ_DONT_REPARSE user-mode
// contract (gap G2) and storage-stack power-loss behavior (gap G3) remain
// unproven; the journal never claims them. A journal that cannot be found
// after a crash is handled by the approved Tier 2 server reconciliation
// rules (W1-W3), never by local inference.
import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
)

const (
	journalMagic      = "HXJ1"
	journalHeaderSize = 84
	// Per-record payload bound, matching the existing 128 KiB retained-file
	// bound. The whole journal is bounded below.
	journalMaxPayload = 131072
	journalMaxTotal   = 512 * 1024
)

// Record types. The sequence below is also the legal order skeleton.
const (
	journalRecGenesis uint16 = iota + 1
	journalRecIdentityKey
	journalRecIntent
	journalRecInstallPlan
	journalRecStarted
	journalRecResponse
	journalRecPreparedManifest
)

// Exact started payloads, byte-identical to the Linux marker contents.
var (
	JournalStartedUncertain = []byte("uncertain\n")
	JournalStartedInstall   = []byte("install-uncertain\n")
)

// journalGenesis is the strict-decoded R0 payload. It binds the identity
// fields Linux spreads across the intent file so the chain anchors them.
type journalGenesis struct {
	Version     int
	Attempt     string
	Server      string
	Serial      string
	Tenant      string
	ResponsePin string
	DeviceRoots string
	CreatedUTC  string
}

// journalOutcome is the single classification every parse lands in.
type journalOutcome int

const (
	journalOutcomeNone       journalOutcome = iota // zero records: no attempt visible locally
	journalOutcomeIncomplete                       // valid chain ending before started: refuse, preserve
	journalOutcomeUncertain                        // valid chain ending at started: recover-first (Tier 2)
	journalOutcomeVerified                         // response (or manifest) retained; server state still needs recover
)

// journalRecord is one validated record returned by journalParse.
type journalRecord struct {
	Type    uint16
	Payload []byte
}

// journalState is the validated state-machine position.
type journalState struct {
	Outcome     journalOutcome
	Genesis     journalGenesis
	HasKey      bool
	HasIntent   bool
	HasPlan     bool
	Started     []byte // exact started payload when present, else nil
	HasResponse bool
	HasManifest bool
	Records     int
}

// journalHead is the append position: chain tip, next sequence and state.
type journalHead struct {
	chain   [32]byte
	nextSeq uint64
	state   journalState
	total   int
}

// journalAppender durably appends one fully encoded record. The native
// contract: a nil return means the bytes were written and the file was
// flushed to the storage stack. Flush behavior on real NTFS is native-tested
// only; this interface never implies the G1 namespace guarantee.
type journalAppender interface {
	AppendJournalRecord(record []byte) error
}

// journalReader returns the whole journal content, bounded.
type journalReader interface {
	ReadJournal() ([]byte, error)
}

var journalSeed = sha256.Sum256([]byte("hexthings-candidate-journal-v1\x00seed"))

// journalEmptyHead is the position of a not-yet-created journal.
func journalEmptyHead() journalHead {
	return journalHead{chain: journalSeed, nextSeq: 0, state: journalState{Outcome: journalOutcomeNone}}
}

func journalChain(prev [32]byte, headerWithoutChain []byte, payload []byte) [32]byte {
	h := sha256.New()
	h.Write(prev[:])
	h.Write(headerWithoutChain)
	h.Write(payload)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func journalEncode(prev [32]byte, seq uint64, typ uint16, payload []byte) ([]byte, [32]byte, error) {
	if len(payload) == 0 || len(payload) > journalMaxPayload {
		return nil, prev, fmt.Errorf("journal payload outside bound")
	}
	head := make([]byte, journalHeaderSize)
	copy(head[0:4], journalMagic)
	binary.LittleEndian.PutUint16(head[4:6], journalHeaderSize)
	binary.LittleEndian.PutUint16(head[6:8], typ)
	binary.LittleEndian.PutUint64(head[8:16], seq)
	binary.LittleEndian.PutUint32(head[16:20], uint32(len(payload)))
	sum := sha256.Sum256(payload)
	copy(head[20:52], sum[:])
	chain := journalChain(prev, head[0:52], payload)
	copy(head[52:84], chain[:])
	return append(head, payload...), chain, nil
}

// journalGenesisHead validates and encodes the R0 record fields.
func journalGenesisHead(attempt, server, serial, tenant, responsePin, deviceRoots, createdUTC string) ([]byte, error) {
	g := journalGenesis{1, attempt, server, serial, tenant, responsePin, deviceRoots, createdUTC}
	if e := journalValidateGenesis(g); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(g)
	if e != nil {
		return nil, e
	}
	if len(raw) > journalMaxPayload {
		return nil, fmt.Errorf("journal genesis outside bound")
	}
	return raw, nil
}

func journalValidateGenesis(g journalGenesis) error {
	if g.Version != 1 || len(g.Attempt) != 64 || g.Server == "" || g.Serial == "" || len(g.Serial) > 256 || g.Tenant == "" || len(g.ResponsePin) != 64 || len(g.DeviceRoots) != 64 || g.CreatedUTC == "" {
		return fmt.Errorf("journal genesis invalid")
	}
	if _, e := hex.DecodeString(g.Attempt); e != nil {
		return fmt.Errorf("journal genesis attempt invalid")
	}
	if _, e := hex.DecodeString(g.ResponsePin); e != nil {
		return fmt.Errorf("journal genesis pin invalid")
	}
	if _, e := hex.DecodeString(g.DeviceRoots); e != nil {
		return fmt.Errorf("journal genesis roots invalid")
	}
	return nil
}

func journalValidateKey(raw []byte) error {
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "EC PRIVATE KEY" || len(rest) != 0 {
		return fmt.Errorf("journal identity key invalid")
	}
	key, e := x509.ParseECPrivateKey(block.Bytes)
	if e != nil || key.Curve.Params().BitSize != 256 {
		return fmt.Errorf("journal identity key invalid")
	}
	return nil
}

func journalValidateIntent(raw []byte) (candidateIntent, error) {
	var v candidateIntent
	if candidateDecodeRecovery(raw, &v) != nil {
		return v, fmt.Errorf("journal intent invalid")
	}
	if len(v.ID) != 64 || v.Server == "" || v.Serial == "" || len(v.Serial) > 256 || v.Tenant == "" || len(v.ResponsePin) != 64 || len(v.DeviceRoots) != 64 || v.CSR == "" {
		return v, fmt.Errorf("journal intent invalid")
	}
	if _, e := hex.DecodeString(v.ID); e != nil {
		return v, fmt.Errorf("journal intent attempt invalid")
	}
	return v, nil
}

// journalValidatePlan bounds and strict-decodes the install plan payload.
func journalValidatePlan(raw []byte) error {
	var plan candidateInstallPlan
	if candidateDecodeRecovery(raw, &plan) != nil {
		return fmt.Errorf("journal install plan invalid")
	}
	if plan.Version != 3 || len(plan.Attempt) != 64 || plan.IntentSHA256 == "" || plan.Phase == "" {
		return fmt.Errorf("journal install plan invalid")
	}
	return nil
}

// journalValidateStarted enforces the exact marker byte strings.
func journalValidateStarted(payload []byte) error {
	if !bytes.Equal(payload, JournalStartedUncertain) && !bytes.Equal(payload, JournalStartedInstall) {
		return fmt.Errorf("journal started record invalid")
	}
	return nil
}

// journalValidateTransition checks the state machine for appending typ after
// st, with the payload rules that depend on prior state.
func journalValidateTransition(st journalState, typ uint16, payload []byte) error {
	if len(payload) == 0 || len(payload) > journalMaxPayload {
		return fmt.Errorf("journal payload outside bound")
	}
	switch typ {
	case journalRecGenesis:
		if st.Records != 0 {
			return fmt.Errorf("journal genesis must be first")
		}
		var g journalGenesis
		if candidateDecodeRecovery(payload, &g) != nil {
			return fmt.Errorf("journal genesis invalid")
		}
		return journalValidateGenesis(g)
	case journalRecIdentityKey:
		if st.Records == 0 || st.HasKey {
			return fmt.Errorf("journal identity key out of order")
		}
		return journalValidateKey(payload)
	case journalRecIntent:
		if !st.HasKey || st.HasIntent {
			return fmt.Errorf("journal intent out of order")
		}
		v, e := journalValidateIntent(payload)
		if e != nil {
			return e
		}
		g := st.Genesis
		if v.ID != g.Attempt || v.Server != g.Server || v.Serial != g.Serial || v.Tenant != g.Tenant || v.ResponsePin != g.ResponsePin || v.DeviceRoots != g.DeviceRoots {
			return fmt.Errorf("journal intent differs from genesis")
		}
		return nil
	case journalRecInstallPlan:
		if !st.HasIntent || st.HasPlan || st.Started != nil {
			return fmt.Errorf("journal install plan out of order")
		}
		return journalValidatePlan(payload)
	case journalRecStarted:
		if !st.HasIntent || st.Started != nil {
			return fmt.Errorf("journal started out of order")
		}
		if e := journalValidateStarted(payload); e != nil {
			return e
		}
		// Mirrors Linux: the install-uncertain marker exists only for
		// installer-bound attempts, which always carry a plan.
		if bytes.Equal(payload, JournalStartedInstall) && !st.HasPlan {
			return fmt.Errorf("journal install start without plan")
		}
		return nil
	case journalRecResponse:
		if st.Started == nil || st.HasResponse {
			return fmt.Errorf("journal response out of order")
		}
		return nil
	case journalRecPreparedManifest:
		if !st.HasResponse || st.HasManifest {
			return fmt.Errorf("journal manifest out of order")
		}
		return nil
	}
	return fmt.Errorf("journal record type unknown")
}

func journalApply(st journalState, typ uint16, payload []byte) journalState {
	st.Records++
	switch typ {
	case journalRecGenesis:
		// Already strict-decoded by the transition check.
		_ = candidateDecodeRecovery(payload, &st.Genesis)
		st.Outcome = journalOutcomeIncomplete
	case journalRecIdentityKey:
		st.HasKey = true
	case journalRecIntent:
		st.HasIntent = true
	case journalRecInstallPlan:
		st.HasPlan = true
	case journalRecStarted:
		st.Started = append([]byte(nil), payload...)
		st.Outcome = journalOutcomeUncertain
	case journalRecResponse:
		st.HasResponse = true
		st.Outcome = journalOutcomeVerified
	case journalRecPreparedManifest:
		st.HasManifest = true
	}
	return st
}

// journalAppend validates, encodes and durably appends one record through
// the appender. On any error the head is unchanged; callers treat a write
// error as an uncertain attempt and re-read or recover, never assume.
func journalAppend(a journalAppender, h journalHead, typ uint16, payload []byte) (journalHead, error) {
	if a == nil {
		return h, fmt.Errorf("journal appender required")
	}
	if e := journalValidateTransition(h.state, typ, payload); e != nil {
		return h, e
	}
	rec, chain, e := journalEncode(h.chain, h.nextSeq, typ, payload)
	if e != nil {
		return h, e
	}
	if h.total+len(rec) > journalMaxTotal {
		return h, fmt.Errorf("journal size bound reached")
	}
	if e = a.AppendJournalRecord(rec); e != nil {
		return h, e
	}
	h.chain = chain
	h.nextSeq++
	h.total += len(rec)
	h.state = journalApply(h.state, typ, payload)
	return h, nil
}

// journalParse fully validates raw journal bytes: bounds, header fields,
// sequence continuity, per-record payload hash, full hash chain, genesis and
// intent strict decoding and cross-check, and the state machine. It never
// mutates anything. A torn or altered tail is an error, never a truncation
// to repair: recovery is read-only by design (decision D3).
func journalParse(raw []byte) (journalHead, []journalRecord, error) {
	if len(raw) > journalMaxTotal {
		return journalHead{}, nil, fmt.Errorf("journal exceeds size bound")
	}
	h := journalEmptyHead()
	var records []journalRecord
	off := 0
	for off < len(raw) {
		if len(raw)-off < journalHeaderSize {
			return journalHead{}, nil, fmt.Errorf("journal torn tail")
		}
		head := raw[off : off+journalHeaderSize]
		if string(head[0:4]) != journalMagic || binary.LittleEndian.Uint16(head[4:6]) != journalHeaderSize {
			return journalHead{}, nil, fmt.Errorf("journal header invalid")
		}
		typ := binary.LittleEndian.Uint16(head[6:8])
		seq := binary.LittleEndian.Uint64(head[8:16])
		n := binary.LittleEndian.Uint32(head[16:20])
		if seq != h.nextSeq || n == 0 || n > journalMaxPayload {
			return journalHead{}, nil, fmt.Errorf("journal sequence or length invalid")
		}
		end := off + journalHeaderSize + int(n)
		if end > len(raw) {
			return journalHead{}, nil, fmt.Errorf("journal torn record")
		}
		payload := raw[off+journalHeaderSize : end]
		sum := sha256.Sum256(payload)
		if !bytes.Equal(head[20:52], sum[:]) {
			return journalHead{}, nil, fmt.Errorf("journal payload hash mismatch")
		}
		if chain := journalChain(h.chain, head[0:52], payload); !bytes.Equal(head[52:84], chain[:]) {
			return journalHead{}, nil, fmt.Errorf("journal chain broken")
		}
		if e := journalValidateTransition(h.state, typ, payload); e != nil {
			return journalHead{}, nil, e
		}
		h.chain = journalChain(h.chain, head[0:52], payload)
		h.nextSeq++
		h.total = end
		h.state = journalApply(h.state, typ, payload)
		records = append(records, journalRecord{typ, payload})
		off = end
	}
	return h, records, nil
}

// journalVerifyReadback re-reads through r and returns the validated head
// and records, or an error. Callers use it after appends and at recovery;
// it is the only supported way to learn journal state.
func journalVerifyReadback(r journalReader) (journalHead, []journalRecord, error) {
	if r == nil {
		return journalHead{}, nil, fmt.Errorf("journal reader required")
	}
	raw, e := r.ReadJournal()
	if e != nil {
		return journalHead{}, nil, e
	}
	if len(raw) == 0 {
		h := journalEmptyHead()
		return h, nil, nil
	}
	return journalParse(raw)
}
