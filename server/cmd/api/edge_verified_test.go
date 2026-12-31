package main

import "testing"

func TestVerifiedConnectionValidation(t *testing.T) {
	rtu := verifiedConnection{Transport: "rtu", Port: "COM7", Baud: 9600, DataBits: 8, StopBits: 1, Parity: "even", Unit: 3, Function: 3, Offset: 0, Count: 2, Words: []uint16{1234, 567}, At: "2026-12-29T09:00:00Z"}
	if !rtu.valid() {
		t.Fatal("a proven RTU connection must be accepted")
	}
	tcp := verifiedConnection{Transport: "tcp", Host: "10.1.2.3", NetPort: 502, Unit: 1, Function: 4, Offset: 10, Count: 1, Words: []uint16{7}, At: "2026-12-29T09:00:00Z"}
	if !tcp.valid() {
		t.Fatal("a proven TCP connection must be accepted")
	}
	cases := map[string]func(*verifiedConnection){
		"no transport":        func(v *verifiedConnection) { v.Transport = "" },
		"rtu without a port":  func(v *verifiedConnection) { v.Port = "" },
		"rtu with tcp host":   func(v *verifiedConnection) { v.Host = "10.0.0.1" },
		"bad parity":          func(v *verifiedConnection) { v.Parity = "mark" },
		"baud out of range":   func(v *verifiedConnection) { v.Baud = 100 },
		"unit zero":           func(v *verifiedConnection) { v.Unit = 0 },
		"function out of set": func(v *verifiedConnection) { v.Function = 5 },
		"words not matching":  func(v *verifiedConnection) { v.Words = []uint16{1} },
		"range past the end":  func(v *verifiedConnection) { v.Offset, v.Count, v.Words = 65535, 2, []uint16{1, 2} },
		"tcp without host":    func(v *verifiedConnection) { v.Transport, v.Host, v.NetPort, v.Port = "tcp", "", 502, "" },
	}
	for name, mutate := range cases {
		v := rtu
		mutate(&v)
		if v.valid() {
			t.Fatalf("%s should be refused", name)
		}
	}
}
