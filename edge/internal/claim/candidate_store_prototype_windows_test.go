//go:build windows && hex_candidate_native_prototype

package claim

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestCandidateWindowsPrototypeNames(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../key", "a\\b", "a:b", "NUL", "con.txt", "COM1", "lpt9.txt", "tail.", "tail ", "a\x00b"} {
		if candidateWindowsName(name) {
			t.Fatal("unsafe native name accepted", name)
		}
	}
	for _, name := range []string{"identity.key", "candidate-response.json", "candidate-started"} {
		if !candidateWindowsName(name) {
			t.Fatal("exact native name refused", name)
		}
	}
	// This remains true even when a native acceptance environment opts in below.
	if store, e := candidateOpenStore(`C:\private\attempt`, false); e == nil {
		store.Close()
		t.Fatal("prototype accidentally enabled product storage")
	}
}

func TestCandidateWindowsPrototypeNativeAcceptance(t *testing.T) {
	if os.Getenv("HEX_NATIVE_CANDIDATE_STORE_ACCEPTANCE") != "1" {
		t.Skip("dormant native prototype acceptance not requested")
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	security, e := windows.SecurityDescriptorFromString("O:" + user.User.Sid.String() + "D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if e != nil {
		t.Fatal(e)
	}
	parent := filepath.Join(t.TempDir(), "protected-parent")
	text, e := windows.UTF16PtrFromString(parent)
	if e != nil {
		t.Fatal(e)
	}
	attrs := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: security}
	if e = windows.CreateDirectory(text, &attrs); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(parent, "attempt")
	store, e := candidateOpenWindowsPrototype(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	// Pinning a live directory denies its rename while the prototype is open,
	// rather than following a replacement path. Test failure is not bypassed.
	if e = os.Rename(dir, dir+"-moved"); e == nil {
		t.Fatal("open native directory unexpectedly permitted replacement")
	}
	if e = store.Write("identity.key", []byte("synthetic-native-only")); e != nil {
		t.Fatal("native exclusive write/flush acceptance", e)
	}
	raw, e := store.Read("identity.key")
	if e != nil || !bytes.Equal(raw, []byte("synthetic-native-only")) {
		t.Fatal("native exact read", e)
	}
	if e = store.Write("identity.key", []byte("replace")); e == nil {
		t.Fatal("exclusive native create overwrote key")
	}
	if _, e = candidateOpenWindowsPrototype(dir, true); e == nil {
		t.Fatal("native attempt create replay allowed")
	}
	if _, e = store.Read("..\\escape"); e == nil {
		t.Fatal("native read escaped")
	}
	publicSD, e := windows.SecurityDescriptorFromString("O:" + user.User.Sid.String() + "D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;WD)")
	if e != nil {
		t.Fatal(e)
	}
	acl, _, e := publicSD.DACL()
	if e != nil {
		t.Fatal(e)
	}
	if e = windows.SetNamedSecurityInfo(filepath.Join(dir, "identity.key"), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Read("identity.key"); e == nil {
		t.Fatal("broad native file DACL accepted")
	}
	// Hardlink probe last, because it may consume the store. Real NTFS evidence
	// from the first acceptance runs: while the prototype pins the attempt
	// directory with FILE_SHARE_READ only, CreateHardLink inside it fails
	// persistently with ERROR_SHARING_VIOLATION. If that holds here, the pin
	// blocks link injection outright (stronger than designed) and the
	// multi-link refusal is proven after closing the store through the journal
	// open, which applies the same NumberOfLinks check. A scanner race is
	// still tolerated, bounded; any other error fails.
	keyPath := filepath.Join(dir, "identity.key")
	linkPath := filepath.Join(dir, "hardlink")
	linked := false
	for attempt := 0; attempt < 40; attempt++ {
		if e = os.Link(keyPath, linkPath); e == nil {
			linked = true
			break
		}
		var linkErr *os.LinkError
		if !errors.As(e, &linkErr) || !errors.Is(e, windows.ERROR_SHARING_VIOLATION) {
			t.Fatal("native hardlink test setup", e)
		}
		time.Sleep(250 * time.Millisecond)
	}
	if linked {
		if _, e = store.Read("identity.key"); e == nil {
			t.Fatal("native multi-link secret accepted")
		}
		if e = os.Remove(linkPath); e != nil {
			t.Fatal(e)
		}
		t.Log("multi-link refusal proven with the store open")
	} else {
		t.Log("FINDING: the pinned attempt directory persistently refuses hardlink creation (ERROR_SHARING_VIOLATION); the pin blocks link injection, stronger than the designed read-time refusal")
		if e = store.Close(); e != nil {
			t.Fatal(e)
		}
		store.handle = 0 // consumed: keep the deferred Close above a no-op
		if e = os.Link(keyPath, linkPath); e != nil {
			t.Fatal("hardlink still refused after the store closed; an external holder is at play, not the pin", e)
		}
		h, e := journalNativeOpen(keyPath, windows.FILE_GENERIC_READ, windows.OPEN_EXISTING)
		if e == nil {
			windows.CloseHandle(h)
			t.Fatal("native multi-link secret accepted by the journal open checks")
		}
		if e = os.Remove(linkPath); e != nil {
			t.Fatal(e)
		}
		t.Log("multi-link refusal proven through the journal open after closing the store")
	}
	t.Log("PASS native prototype exact protected DACL create/read/exclusive/rename/hardlink/broad-DACL refusal. This test alone does not accept ancestors, junctions, recovery/reboot or installer behavior; product storage remains disabled.")
}

// Ancestor junction and directory DACL probes on real NTFS. Gap G2 is the
// user-mode reparse contract for ancestor components: the walk opens every
// component with OBJ_DONT_REPARSE plus FILE_OPEN_REPARSE_POINT, and this test
// is the first native evidence for whether that actually refuses a directory
// junction substituted for an ancestor. If the open below succeeds, the
// refusal is NOT real and the wired increment needs a per-component attribute
// check; the failure is the G2 finding, not a test bug.
func TestCandidateWindowsPrototypeReparseAclAcceptance(t *testing.T) {
	if os.Getenv("HEX_NATIVE_CANDIDATE_STORE_ACCEPTANCE") != "1" {
		t.Skip("dormant native prototype acceptance not requested")
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	security, e := windows.SecurityDescriptorFromString("O:" + user.User.Sid.String() + "D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	inner := filepath.Join(root, "real")
	parent := filepath.Join(inner, "protected-parent")
	text, e := windows.UTF16PtrFromString(parent)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(inner, 0700); e != nil {
		t.Fatal(e)
	}
	attrs := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: security}
	if e = windows.CreateDirectory(text, &attrs); e != nil {
		t.Fatal(e)
	}
	// Baseline: a fresh attempt under the real ancestor opens.
	store, e := candidateOpenWindowsPrototype(filepath.Join(parent, "attempt"), true)
	if e != nil {
		t.Fatal(e)
	}
	store.Close()
	// Substitute a junction for the ancestor and retry under the same path.
	target := filepath.Join(root, "real-target")
	if e = os.Rename(inner, target); e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("cmd", "/c", "mklink", "/J", inner, target).CombinedOutput(); e != nil {
		t.Skipf("junction creation unavailable in this environment: %v %s", e, out)
	}
	if _, e = candidateOpenWindowsPrototype(filepath.Join(parent, "attempt-through-junction"), true); e == nil {
		t.Fatal("G2 finding: ancestor directory junction silently traversed; the open-time reparse contract is not real and needs a per-component attribute check")
	}
	// Restore the real layout for the DACL probe.
	if e = os.Remove(inner); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(target, inner); e != nil {
		t.Fatal(e)
	}
	// Loosen the protected parent's DACL with a world grant; the strict check
	// must refuse the next create under it.
	broad, e := windows.SecurityDescriptorFromString("O:" + user.User.Sid.String() + "D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;WD)")
	if e != nil {
		t.Fatal(e)
	}
	acl, _, e := broad.DACL()
	if e != nil {
		t.Fatal(e)
	}
	if e = windows.SetNamedSecurityInfo(parent, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = candidateOpenWindowsPrototype(filepath.Join(parent, "attempt-after-loosen"), true); e == nil {
		t.Fatal("loosened ancestor DACL accepted by the strict native check")
	}
	// Unprotect the DACL (inheritance back on) without adding entries; the
	// protected-DACL requirement must refuse it too.
	strict, e := windows.SecurityDescriptorFromString("O:" + user.User.Sid.String() + "D:(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if e != nil {
		t.Fatal(e)
	}
	acl2, _, e := strict.DACL()
	if e != nil {
		t.Fatal(e)
	}
	if e = windows.SetNamedSecurityInfo(parent, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl2, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = candidateOpenWindowsPrototype(filepath.Join(parent, "attempt-after-unprotect"), true); e == nil {
		t.Fatal("unprotected ancestor DACL accepted by the strict native check")
	}
	t.Log("PASS native ancestor junction refusal and strict directory DACL enforcement on real NTFS. Product storage remains disabled.")
}
