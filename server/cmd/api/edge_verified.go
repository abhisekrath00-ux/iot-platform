package main

// The join between a verified explorer read and a saved device.
//
// The device explorer runs on the gateway itself, so a connection proven there
// never reaches the dashboard on its own. The agent reports exactly the
// connection that answered, this stores it per gateway, and the device form may
// prefill from it. Nothing here is a device, a config push or an authorization:
// the device is still created through the normal device API, and only the fields
// the read proved are carried.

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/abhisekrath00-ux/iot-platform/server/internal/auth"
)

type verifiedConnection struct {
	Transport string   `json:"transport"`
	Port      string   `json:"port"`
	Baud      int      `json:"baud"`
	DataBits  int      `json:"data_bits"`
	StopBits  int      `json:"stop_bits"`
	Parity    string   `json:"parity"`
	Host      string   `json:"host"`
	NetPort   int      `json:"net_port"`
	Unit      int      `json:"unit"`
	Temporary bool     `json:"temporary"`
	Function  int      `json:"function"`
	Offset    int      `json:"offset"`
	Count     int      `json:"count"`
	Words     []uint16 `json:"words"`
	At        string   `json:"at"`
}

func (v verifiedConnection) valid() bool {
	if v.Unit < 1 || v.Unit > 247 || v.Function < 1 || v.Function > 4 || v.Offset < 0 || v.Offset > 65535 || v.Count < 1 || v.Count > 32 || v.Offset+v.Count > 65536 {
		return false
	}
	if len(v.Words) != v.Count {
		return false
	}
	switch v.Transport {
	case "rtu":
		return v.Port != "" && len(v.Port) <= 256 && v.Baud >= 300 && v.Baud <= 115200 && v.DataBits == 8 &&
			(v.StopBits == 1 || v.StopBits == 2) && (v.Parity == "none" || v.Parity == "even" || v.Parity == "odd") &&
			v.Host == "" && v.NetPort == 0
	case "tcp":
		return v.Host != "" && len(v.Host) <= 64 && v.NetPort >= 1 && v.NetPort <= 65535 &&
			v.Port == "" && v.Baud == 0 && v.DataBits == 0 && v.StopBits == 0 && v.Parity == ""
	}
	return false
}

// reportVerifiedConnection stores the connection a read proved on this gateway.
func (s *server) reportVerifiedConnection(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.migrationGateway(w, r); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var in verifiedConnection
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || !in.valid() {
		http.Error(w, "invalid verified connection", 400)
		return
	}
	verifiedAt, err := time.Parse(time.RFC3339Nano, in.At)
	if err != nil || verifiedAt.Before(time.Now().Add(-24*time.Hour)) || verifiedAt.After(time.Now().Add(5*time.Minute)) {
		http.Error(w, "invalid verification time", 400)
		return
	}
	raw, _ := json.Marshal(in)
	if _, e := s.st.Pool.Exec(r.Context(),
		`INSERT INTO edge_verified_connections(gateway_id,tenant_id,payload,verified_at) VALUES($1,$2,$3,$4)
		 ON CONFLICT(gateway_id) DO UPDATE SET payload=EXCLUDED.payload,verified_at=EXCLUDED.verified_at,reported_at=now()
		 WHERE edge_verified_connections.tenant_id=EXCLUDED.tenant_id`,
		auth.User(r), auth.Tenant(r), raw, verifiedAt); e != nil {
		dbErr(w, e)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "reported", "note": "the connection that answered one read; no device was created"})
}

// getVerifiedConnection returns the last connection this gateway proved.
func (s *server) getVerifiedConnection(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin", "operator") {
		return
	}
	var raw []byte
	var verifiedAt, reportedAt time.Time
	e := s.st.Pool.QueryRow(r.Context(),
		`SELECT v.payload,v.verified_at,v.reported_at FROM edge_verified_connections v
		 JOIN gateways g ON g.id=v.gateway_id AND g.tenant_id=v.tenant_id
		 WHERE v.gateway_id=$1 AND v.tenant_id=$2 AND g.status='active'`,
		r.PathValue("id"), auth.Tenant(r)).Scan(&raw, &verifiedAt, &reportedAt)
	if e != nil {
		http.Error(w, "No verified connection from this gateway yet. On that PC open the device explorer, connect to the meter and read it once.", 404)
		return
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		http.Error(w, "stored verification is unreadable", 500)
		return
	}
	out["verified_at"] = verifiedAt
	out["reported_at"] = reportedAt
	writeJSON(w, 200, out)
}
