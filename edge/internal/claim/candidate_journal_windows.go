//go:build windows

package claim

// Dormant native journal layer for the approved Tier 1 design. Deliberately
// unwired: candidateOpenStore on Windows stays the fail-closed stub, no
// product command or test reaches these functions, and nothing here enables
// any storage. Crossbuild proves syntax and types only. NTFS namespace
// durability (gap G1), the user-mode reparse contract (gap G2) and
// storage-stack power-loss behavior (gap G3) remain unproven and are never
// claimed here.
//
// Reparse refusal follows the approved Tier-0 correction: the load-bearing
// check is opening with FILE_FLAG_OPEN_REPARSE_POINT (documented: bypasses
// normal reparse processing) plus the post-open FILE_ATTRIBUTE_REPARSE_POINT
// refusal (documented), not OBJ_DONT_REPARSE. The flush step is per-file
// FlushFileBuffers, the only documented non-administrative durability call;
// no directory flush is attempted (G1).
import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// journalNativeFile is the native journalAppender/journalReader for one
// fixed exact path inside an attempt directory. Path policy (local absolute
// drive path, no UNC, no ADS, exact components) is enforced by the caller
// side of the wired increment, not here.
type journalNativeFile struct{ path string }

func journalNativeOpen(path string, access, createmode uint32) (windows.Handle, error) {
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, e
	}
	// FILE_SHARE_READ only: no write or delete sharing, so the OS enforces a
	// single writer while the append handle is open.
	h, e := windows.CreateFile(name, access, windows.FILE_SHARE_READ, nil, createmode, windows.FILE_FLAG_WRITE_THROUGH|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return 0, e
	}
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil {
		windows.CloseHandle(h)
		return 0, e
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return 0, fmt.Errorf("journal reparse point refused")
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		windows.CloseHandle(h)
		return 0, fmt.Errorf("journal must be a file")
	}
	if info.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return 0, fmt.Errorf("journal single-link required")
	}
	return h, nil
}

// journalNativeCreate exclusively creates the journal file. An existing
// name fails the create, which is the documented attempt-gate collision
// signal; durability of that new name binding across power loss is G1 and
// is covered by the Tier 2 server invariants, never claimed here.
func journalNativeCreate(path string) error {
	h, e := journalNativeOpen(path, windows.FILE_APPEND_DATA|windows.READ_CONTROL|windows.SYNCHRONIZE, windows.CREATE_NEW)
	if e != nil {
		return e
	}
	return windows.CloseHandle(h)
}

// AppendJournalRecord appends one fully encoded record at end of file in a
// single WriteFile, then flushes. A short write, flush failure or close
// failure is an error; the caller treats it as an uncertain attempt and
// re-reads or recovers, never assumes.
func (f journalNativeFile) AppendJournalRecord(record []byte) error {
	if len(record) == 0 || len(record) > journalHeaderSize+journalMaxPayload {
		return fmt.Errorf("journal record outside bound")
	}
	h, e := journalNativeOpen(f.path, windows.FILE_APPEND_DATA|windows.SYNCHRONIZE, windows.OPEN_EXISTING)
	if e != nil {
		return e
	}
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil {
		windows.CloseHandle(h)
		return e
	}
	if uint64(info.FileSizeHigh)<<32|uint64(info.FileSizeLow)+uint64(len(record)) > journalMaxTotal {
		windows.CloseHandle(h)
		return fmt.Errorf("journal size bound reached")
	}
	if _, e = windows.SetFilePointer(h, 0, nil, windows.FILE_END); e != nil {
		windows.CloseHandle(h)
		return e
	}
	var done uint32
	if e = windows.WriteFile(h, record, &done, nil); e != nil {
		windows.CloseHandle(h)
		return e
	}
	if int(done) != len(record) {
		windows.CloseHandle(h)
		return io.ErrShortWrite
	}
	if e = windows.FlushFileBuffers(h); e != nil {
		windows.CloseHandle(h)
		return e
	}
	return windows.CloseHandle(h)
}

// ReadJournal returns the whole journal, bounded, after the same reparse,
// type and link checks. An empty file is valid (no records).
func (f journalNativeFile) ReadJournal() ([]byte, error) {
	h, e := journalNativeOpen(f.path, windows.FILE_GENERIC_READ, windows.OPEN_EXISTING)
	if e != nil {
		return nil, e
	}
	file := os.NewFile(uintptr(h), f.path)
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, journalMaxTotal+1))
	if e != nil {
		return nil, e
	}
	if len(raw) > journalMaxTotal {
		return nil, fmt.Errorf("journal exceeds size bound")
	}
	return raw, nil
}

// Compile-time interface checks for the dormant layer.
var (
	_ journalAppender = journalNativeFile{}
	_ journalReader   = journalNativeFile{}
)
