package explorer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// verifiedSource answers with a connection whose request is known, so a
// recorder can be checked field by field.
type verifiedSource struct{ fail bool }

func (v *verifiedSource) Connections() []Connection {
	return []Connection{{ID: "temp-v1", Name: "Temporary explorer", Transport: "rtu", Endpoint: "COM7", Unit: 3, Temporary: true}}
}
func (v *verifiedSource) Verified(id string) (Connection, Connect, bool) {
	if id != "temp-v1" {
		return Connection{}, Connect{}, false
	}
	return Connection{ID: "temp-v1", Name: "Temporary explorer", Transport: "rtu", Endpoint: "COM7", Unit: 3, Temporary: true},
		Connect{Transport: "rtu", Port: "COM7", Baud: 9600, DataBits: 8, StopBits: 1, Parity: "even", Unit: 3}, true
}
func (v *verifiedSource) Read(_ context.Context, r Range) ([]uint16, error) {
	if v.fail {
		return nil, errors.New("no response from the meter")
	}
	return []uint16{1234, 567}, nil
}

func serve(s *Server, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request(s, "POST", "/api/read", body))
	return w
}

func TestRecorderGetsExactlyWhatAnswered(t *testing.T) {
	s2, err := New("127.0.0.1:19191", &verifiedSource{})
	if err != nil {
		t.Fatal(err)
	}
	var got []Verified
	s2.Recorder = func(v Verified) { got = append(got, v) }
	if w := serve(s2, `{"connection":"temp-v1","function":3,"offset":0,"count":2}`); w.Code != http.StatusOK {
		t.Fatalf("read refused: %d %s", w.Code, w.Body.String())
	}
	if len(got) != 1 {
		t.Fatalf("want one recorded verification, got %d", len(got))
	}
	v := got[0]
	if v.Transport != "rtu" || v.Port != "COM7" || v.Baud != 9600 || v.DataBits != 8 || v.StopBits != 1 || v.Parity != "even" || v.Unit != 3 || !v.Temporary {
		t.Fatalf("recorded connection is not the one that answered: %+v", v)
	}
	if v.Function != 3 || v.Offset != 0 || v.Count != 2 || len(v.Words) != 2 || v.Words[0] != 1234 || v.Words[1] != 567 {
		t.Fatalf("recorded register window or words are wrong: %+v", v)
	}
	if v.At.IsZero() {
		t.Fatal("recorded verification has no time")
	}
}

func TestFailedReadRecordsNothing(t *testing.T) {
	s, err := New("127.0.0.1:19191", &verifiedSource{fail: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []Verified
	s.Recorder = func(v Verified) { got = append(got, v) }
	w := serve(s, `{"connection":"temp-v1","function":3,"offset":0,"count":2}`)
	if w.Code != http.StatusOK {
		t.Fatalf("read request should still be answered: %d", w.Code)
	}
	if len(got) != 0 {
		t.Fatalf("a failed read must record nothing, got %+v", got)
	}
}

func TestUnknownConnectionRecordsNothing(t *testing.T) {
	s, err := New("127.0.0.1:19191", &verifiedSource{})
	if err != nil {
		t.Fatal(err)
	}
	var got []Verified
	s.Recorder = func(v Verified) { got = append(got, v) }
	// A connection the source no longer knows cannot be described as proven.
	serve(s, `{"connection":"gone-v1","function":3,"offset":0,"count":2}`)
	if len(got) != 0 {
		t.Fatalf("an unknown connection must record nothing, got %+v", got)
	}
}
