// edge-agent runs on the gateway SBC: polls configured serial devices,
// buffers validated readings in SQLite, publishes over MQTT, and executes
// only allowlisted, approved, unexpired commands.
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/autodetect"
	"io"
	"log"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abhisekrath00-ux/iot-platform/edge/internal/cfgpush"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/claim"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/cmdexec"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/config"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/discover"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/driver"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/explorer"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/fleetctl"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/localrules"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/localui"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/mqttc"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/paths"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/queue"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/remoteops"
	"github.com/abhisekrath00-ux/iot-platform/edge/internal/setup"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
)

type envelope struct {
	EventID       string  `json:"event_id"`
	TenantID      string  `json:"tenant_id"`
	GatewayID     string  `json:"gateway_id"`
	DeviceID      string  `json:"device_id"`
	PointID       string  `json:"point_id"`
	ObservedAt    string  `json:"observed_at"`
	Value         float64 `json:"value"`
	Unit          string  `json:"unit"`
	Quality       string  `json:"quality"`
	SchemaVersion int     `json:"schema_version"`
}

type command struct {
	RequestID string          `json:"request_id"`
	Action    string          `json:"action"`
	Params    json.RawMessage `json:"parameters"`
	ExpiresAt time.Time       `json:"expires_at"`
}

var version = "dev"

func main() {
	cfgPath := flag.String("config", paths.Config(), "config file")
	claimAPI := flag.String("claim-api", "", "control-plane API base URL for enrollment (e.g. https://api.hexmon.example)")
	claimCode := flag.String("claim-code", "", "one-time enrollment claim code from the dashboard")
	claimSerial := flag.String("claim-serial", "", "gateway serial to claim")
	enrollStr := flag.String("enroll", "", "enroll string from the dashboard (server URL, code and serial in one value)")
	scanPort := flag.String("scan-port", "", "read-only Modbus RTU slave scan on this serial port (COM3 or /dev/ttyUSB0), prints responding addresses, then exits")
	scanBaud := flag.Int("scan-baud", 9600, "scan: baud rate")
	scanParity := flag.String("scan-parity", "none", "scan: none|even|odd")
	scanFrom := flag.Int("scan-from", 1, "scan: first slave address")
	scanTo := flag.Int("scan-to", 247, "scan: last slave address")
	scanFunc := flag.Int("scan-func", 4, "scan: Modbus function, 3 or 4 (reads only)")
	scanReg := flag.Int("scan-register", 0, "scan: a register the meter model implements")
	silenceOut := flag.String("silence", "", "silence this alarm output on the running agent for -for, then exit")
	testOut := flag.String("test-output", "", "sound this alarm output for a few seconds on the running agent, then exit")
	forDur := flag.Duration("for", 10*time.Minute, "duration for -silence (max 24h)")
	identityDir := flag.String("identity-dir", paths.Data(), "directory holding identity.json")
	discoverFlag := flag.Bool("discover", false, "look for HexThings servers advertising on the local network (mDNS), print their addresses, then exit; nothing is enrolled")
	scanLAN := flag.String("scan-lan", "", "probe a private IPv4 range (e.g. 192.168.1.0/24, max /22) for open industrial ports (Modbus TCP, OPC UA, IEC 104, DNP3, MQTT), print results, then exit")
	whoIs := flag.String("scan-bacnet", "", "broadcast a BACnet Who-Is to this subnet broadcast address (e.g. 192.168.1.255, or 255.255.255.255) and list devices that answer, then exit")
	scanSNMP := flag.String("scan-snmp", "", "probe a private IPv4 range for SNMPv2c devices (reads sysName/sysDescr only); the community comes from $SNMP_SCAN_COMMUNITY, then exit")
	showVersion := flag.Bool("version", false, "print the agent version and exit")
	checkCfg := flag.Bool("check-config", false, "load and lint -config, print findings, exit 1 on errors")
	listPortsFlag := flag.Bool("list-ports", false, "list serial ports this OS sees, then exit")
	healthFlag := flag.Bool("health", false, "ask the running agent's local status page; exit 0 ok, 1 down, 2 not connected to broker")
	logFileFlag := flag.String("log-file", "", "also write logs to this rotating file (default on a Windows service: <data>/logs/edge-agent.log; env HEXMON_LOG_FILE)")
	detectNow := flag.Bool("detect-now", false, "run one read-only auto-detect pass (serial, local network, BACnet), print the proposals, then exit")
	discoveriesFlag := flag.Bool("discoveries", false, "print the proposals the last auto-detect pass found, then exit")
	ignoreKey := flag.String("ignore", "", "mark an auto-detect proposal (key as printed by -discoveries) as ignored: it is never auto-added or sent to the server again; use -ignore-undo to reverse")
	ignoreUndo := flag.Bool("ignore-undo", false, "with -ignore: put the proposal back to suggested")
	reportPortsFlag := flag.Bool("report-serial-ports", false, "send OS serial port names to own dashboard; no ports are opened or probed")
	reportVerifiedFlag := flag.Bool("report-verified-connection", false, "send the explorer connection that actually answered to own dashboard; refuses when no read has succeeded")
	requestPairingFlag := flag.Bool("request-secure-pairing", false, "request administrator-approved certificate for the existing saved key")
	finishPairingFlag := flag.Bool("finish-secure-pairing", false, "require a fresh server-observed own-gateway diagnostic broker proof, then install certificate files without replacing key/config")
	recoverPairingFlag := flag.Bool("recover-secure-pairing", false, "restore an interrupted public-certificate install while the service is stopped")
	fetchSetupFlag := flag.Bool("fetch-setup", false, "download checked config for the existing identity, without replacing config or starting the service")
	setupServer := flag.String("setup-server", "", "HTTPS control-plane address")
	setupSerial := flag.String("setup-serial", "", "serial matching the saved gateway identity")
	setupOutput := flag.String("setup-output", "", "new staging file for downloaded configuration")
	setupManaged := flag.Bool("allow-managed-devices", false, "explicitly allow signed source-list updates after local import")
	openExplorerFlag := flag.Bool("open-explorer", false, "request a temporary loopback explorer from the running agent; no service restart or device read")
	closeExplorerFlag := flag.Bool("close-explorer", false, "close the running agent explorer and temporary connections without stopping telemetry")
	explorerListen := flag.String("explorer-listen", "", "opt-in read-only Modbus explorer on literal loopback IP:port; owned or explicitly opened temporary connections, disabled by default")
	commissionImport := flag.Bool("import-commissioning", false, "Linux non-root private commissioning input review and explicit retained create/recover only")
	runtimeAssembly := flag.Bool("assemble-private-runtime", false, "experimental creation-bound nonexecuting private runtime transaction, no system install or activation")
	runtimeMapping := flag.Bool("review-runtime-mapping", false, "emit reviewed config/unit mapping from explicit private inputs, no installation or start")
	claimAcceptPrivate := flag.Bool("accept-private-identity", false, "experimental explicit private identity transaction after current recovery; no system install or service")
	claimPrepareReview := flag.Bool("review-private-install", false, "read-only private preparation review, no replay or repair")
	claimPrepare := flag.Bool("prepare-private-install", false, "experimental private payload preparation only from stdin; no system installation or service")
	claimInstallStage := flag.Bool("create-staged-install", false, "experimental new retained attempt and installer binding from stdin; no installation")
	claimInstallReview := flag.Bool("review-staged-install", false, "experimental read-only explicit installer binding from stdin; no install or start")
	claimReview := flag.Bool("review-retained-claim", false, "read-only retained attempt review from stdin, no network or installer changes")
	claimRecovery := flag.Bool("recover-retained-claim", false, "experimental explicit same-attempt HTTPS result recovery from stdin, no enrollment retry or installer changes")
	claimNewAttempt := flag.Bool("create-retained-claim", false, "experimental explicit new retained claim from stdin, refuses existing state, no installer changes")
	flag.Parse()
	if *commissionImport || *runtimeAssembly || *runtimeMapping || *claimAcceptPrivate || *claimPrepareReview || *claimPrepare || *claimInstallStage || *claimInstallReview || *claimReview || *claimRecovery || *claimNewAttempt {
		n := 0
		flag.Visit(func(f *flag.Flag) { n++ })
		if n != 1 || flag.NArg() != 0 {
			log.Fatal("retained claim review or recovery cannot be combined with any other action")
		}
		if *commissionImport {
			if e := setup.RunCommissioningImport(os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *runtimeAssembly {
			if e := setup.RunPrivateRuntimeAssembly(context.Background(), os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *runtimeMapping {
			if e := setup.RunRuntimeMapping(os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimAcceptPrivate {
			if e := claim.RunCandidateAcceptPrivateIdentity(context.Background(), os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimPrepareReview {
			if e := claim.RunCandidateReviewPreparation(os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimPrepare {
			if e := claim.RunCandidatePrepareInstall(os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimInstallStage {
			if e := claim.RunCandidateInstallStage(context.Background(), os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimInstallReview {
			if e := claim.RunCandidateInstallReview(os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimNewAttempt {
			if e := claim.RunCandidateEnrollment(context.Background(), os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *claimRecovery {
			if e := claim.RunCandidateRecovery(context.Background(), os.Stdin, os.Stdout); e != nil {
				log.Fatal(e)
			}
			return
		}
		if e := claim.RunCandidateReview(os.Stdin, os.Stdout); e != nil {
			log.Fatal(e)
		}
		return
	}

	switch {
	case *openExplorerFlag || *closeExplorerFlag:
		if *openExplorerFlag && *closeExplorerFlag {
			fmt.Fprintln(os.Stderr, "choose Open or Close explorer, not both")
			os.Exit(1)
		}
		action := "open"
		if *closeExplorerFlag {
			action = "close"
		}
		receipt, err := explorer.RequestControl(context.Background(), *identityDir, action)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := json.NewEncoder(os.Stdout).Encode(receipt); err != nil {
			os.Exit(1)
		}
		return
	case *reportPortsFlag:
		os.Exit(reportSetupPorts(*setupServer, *identityDir, os.Stdout))
	case *reportVerifiedFlag:
		os.Exit(reportVerifiedConnection(*setupServer, *identityDir, os.Stdout))
	case *requestPairingFlag:
		os.Exit(securePairing(false, *setupServer, *setupSerial, *identityDir, os.Stdout))
	case *finishPairingFlag:
		os.Exit(securePairing(true, *setupServer, *setupSerial, *identityDir, os.Stdout))
	case *recoverPairingFlag:
		if err := setup.RecoverMigration(*identityDir); err != nil {
			fmt.Fprintln(os.Stdout, err)
			os.Exit(1)
		}
		fmt.Println("Interrupted certificate transaction recovered; saved key and identity retained.")
		return
	case *fetchSetupFlag:
		os.Exit(fetchSetup(*setupServer, *setupSerial, *identityDir, *setupOutput, *setupManaged, os.Stdout))
	case *showVersion:
		fmt.Printf("hexmon-edge-agent %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
		return
	case *checkCfg:
		os.Exit(checkConfig(*cfgPath, *identityDir, os.Stdout))
	case *listPortsFlag:
		os.Exit(listPorts(os.Stdout))
	case *detectNow:
		os.Exit(detectNowCLI(*cfgPath, os.Stdout))
	case *ignoreKey != "":
		os.Exit(ignoreCLI(*ignoreKey, *ignoreUndo, os.Stdout))
	case *discoveriesFlag:
		os.Exit(discoveriesCLI(os.Stdout))
	case *healthFlag:
		os.Exit(healthCheck(*cfgPath, os.Stdout))
	}
	defer setupLogFile(*logFileFlag)()
	logRing := &remoteops.Ring{} // in-memory tail of this run's log, for the server's remote log request
	log.SetOutput(io.MultiWriter(log.Writer(), logRing))

	if *scanSNMP != "" {
		hs, err := discover.ScanSNMP(context.Background(), *scanSNMP, os.Getenv("SNMP_SCAN_COMMUNITY"), 800*time.Millisecond)
		if err != nil {
			log.Fatalf("scan-snmp: %v", err)
		}
		for _, h := range hs {
			fmt.Printf("%s  %s  %s\n", h.Addr, h.Name, h.Descr)
		}
		fmt.Printf("%d SNMP device(s) answered.\n", len(hs))
		return
	}
	if *whoIs != "" {
		ds, err := discover.FindBACnet(context.Background(), *whoIs, 3*time.Second)
		if err != nil {
			log.Fatalf("scan-bacnet: %v", err)
		}
		for _, d := range ds {
			fmt.Printf("%s  device,%d  vendor %d\n", d.Addr, d.Instance, d.Vendor)
		}
		fmt.Printf("%d BACnet device(s) answered. Use host=<address> in a bacnet profile.\n", len(ds))
		return
	}
	if *scanLAN != "" {
		hits, err := discover.ScanLAN(context.Background(), *scanLAN, 400*time.Millisecond)
		if err != nil {
			log.Fatalf("scan-lan: %v", err)
		}
		for _, h := range hits {
			fmt.Printf("%s:%d  %s\n", h.Addr, h.Port, h.Service)
		}
		fmt.Printf("%d open port(s). An open port means something is listening, not that it is a supported device.\n", len(hits))
		return
	}
	if *discoverFlag {
		ss, err := discover.FindServers(context.Background(), 3*time.Second)
		if err != nil {
			log.Fatalf("discover: %v", err)
		}
		if len(ss) == 0 {
			fmt.Println("no server answered. Multicast may be blocked on this network; type -claim-api by hand.")
			return
		}
		for _, s := range ss {
			fmt.Printf("%s  (host %s, answered by %s)\n", s.URL(), s.Host, s.From)
		}
		fmt.Println("Confirm the address with your administrator, then use: -claim-api <url> -claim-serial <serial> -claim-code <code>")
		return
	}

	if *silenceOut != "" || *testOut != "" {
		action, out, d := "silence", *silenceOut, *forDur
		if *testOut != "" {
			action, out, d = "test", *testOut, 5*time.Second
		}
		if err := localrules.WriteControl(controlPath(*identityDir), action, out, d); err != nil {
			log.Fatalf("%s: %v", action, err)
		}
		fmt.Printf("%s requested for %s; the running agent applies it within a second\n", action, out)
		return
	}
	if *scanPort != "" {
		found, err := driver.ScanModbusRTU(context.Background(), nil, driver.ScanRequest{
			Port: *scanPort, Baud: *scanBaud, DataBits: 8, StopBits: 1, Parity: *scanParity,
			From: *scanFrom, To: *scanTo, Func: *scanFunc, Register: *scanReg})
		if err != nil {
			log.Fatalf("scan: %v", err)
		}
		for _, f := range found {
			fmt.Printf("slave %d answered register %d with %d\n", f.Address, *scanReg, f.Value)
		}
		fmt.Printf("%d device(s) found\n", len(found))
		return
	}
	if *enrollStr != "" {
		e, err := claim.ParseEnroll(*enrollStr)
		if err != nil {
			log.Fatalf("enroll: %v", err)
		}
		*claimAPI, *claimCode, *claimSerial = strings.Join(e.URLs(), ","), e.Code, e.Serial
	}
	if *claimCode != "" {
		// Enrollment mode: redeem the claim code, persist identity, exit.
		if *claimAPI == "" || *claimSerial == "" {
			log.Fatal("-claim-api and -claim-serial are required with -claim-code")
		}
		id, used, err := claim.RedeemAny(context.Background(), strings.Split(*claimAPI, ","), *claimCode, *claimSerial)
		if err != nil {
			log.Fatalf("claim: %v", err)
		}
		log.Printf("claim answered by %s", used)
		if err := claim.SaveIdentity(*identityDir, id); err != nil {
			log.Fatalf("claim: %v", err)
		}
		log.Printf("claimed: gateway %s enrolled; identity saved to %s/identity.json", id.GatewayID, *identityDir)
		return
	}

	recoveryCtl := cfgpush.New(config.ManagedPath(), nil, "", "", true)
	if err := recoveryCtl.Recover(time.Now()); err != nil {
		log.Fatalf("managed devices recovery: %v", err)
	}
	if pre := recoveryCtl.Preflight(time.Now()); pre != nil {
		log.Printf("managed devices: %s (%s)", pre.State, pre.Detail)
	}
	if setup.MigrationPending(*identityDir) {
		log.Fatal("interrupted secure pairing transaction; keep service stopped and use Recover pairing")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	cfg.DefaultIdentityFiles(*identityDir)
	q, err := queue.Open(cfg.QueuePath)
	if err != nil {
		log.Fatalf("queue: %v", err)
	}
	defer q.Close()

	ctx, stop, svcDone := rootContext()
	defer svcDone()
	defer stop()

	// Commands pass cmdexec's gate (allowlist, expiry, TTL, replay) and are then
	// executed by the configured simulation or allowlisted Modbus actuator. With no
	// command_mode every command is rejected locally, without a terminal ACK.
	gate := cmdexec.NewGate(cfg.AllowedCommands)
	// Never actuate with only process-local replay protection. The sibling store
	// preserves existing identity/config/telemetry and fails closed on disk errors.
	if cfg.CommandMode != "" {
		replay, err := cmdexec.OpenReplay(cfg.QueuePath + ".commands.sqlite")
		if err != nil {
			log.Fatalf("command replay protection unavailable; no MQTT command listener started")
		}
		defer replay.Close()
		gate.Store = replay
	}

	var actuator cmdexec.Actuator
	switch cfg.CommandMode {
	case "simulate":
		actuator = &cmdexec.Simulated{}
		log.Printf("command mode: SIMULATE - no hardware will be actuated")
	case "modbus":
		// Real writes. Still behind approval + four-eyes on the server, the
		// gate's allowlist (modbus.write must be listed) and per-device `writes`.
		actuator = &modbusActuator{reg: writers, auto: autoAllowed(cfg.AllowAutomaticCommands, cfg.Outputs)}
		log.Printf("command mode: MODBUS - allowlisted registers can be written after four-eyes approval")
	}
	var mcp atomic.Pointer[mqttc.Client]
	opsHandler := remoteops.NewHandler(logRing, cfg.RemoteRestart)
	onCmd := func(_ mqtt.Client, m mqtt.Message) {
		ack, ok := cmdexec.Handle(ctx, gate, actuator, m.Payload(), time.Now())
		log.Printf("cmd %s: %s %s", ack.RequestID, ack.State, ack.Detail)
		mc := mcp.Load()
		if !ok || mc == nil {
			return
		}
		b, _ := json.Marshal(ack)
		if err := mc.Publish("t/"+cfg.TenantID+"/g/"+cfg.GatewayID+"/cmd/ack", b); err != nil {
			log.Printf("cmd %s: ack publish: %v", ack.RequestID, err)
		}
	}

	tracker := localui.NewTracker()
	detectStore := autodetect.OpenStore(discoveriesPath())
	startLocalUI(ctx, cfg, q, detectStore, func() bool { c := mcp.Load(); return c != nil && c.Connected() }, tracker)

	// Edge-local alarm rules run independently of the broker connection, so a
	// siren still sounds if the server or network is gone (also at boot).
	rulesEng := startLocalRules(ctx, cfg, *cfgPath, *identityDir, func() bool { c := mcp.Load(); return c != nil && c.Connected() })
	_ = rulesEng

	var pushKey ed25519.PublicKey
	if cfg.FleetPublicKey != "" {
		var err error
		pushKey, err = fleetctl.ParsePublicKey(cfg.FleetPublicKey)
		if err != nil {
			log.Fatalf("source update key: %v", err)
		}
	}
	pushCtl := cfgpush.New(config.ManagedPath(), pushKey, cfg.TenantID, cfg.Serial, cfg.ManagedDevices)
	pushTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/config"
	var pushPublishMu sync.Mutex
	drainPushResults := func() {
		pushPublishMu.Lock()
		defer pushPublishMu.Unlock()
		mc := mcp.Load()
		if mc == nil || !mc.Connected() {
			return
		}
		for _, res := range pushCtl.PendingResults() {
			b, _ := json.Marshal(res)
			if err := mc.Publish(pushTopic+"/result", b); err != nil {
				return
			}
			if err := pushCtl.AcknowledgeResult(res); err != nil {
				log.Printf("config result persistence: %v", err)
				return
			}
		}
	}

	telemetryTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/telemetry"
	diagTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/diag"

	// Poll loops run under a supervisor so fleet config applies can reload
	// them without restarting the agent (or dropping the MQTT connection).
	sup := startSupervisor(cfg, q, telemetryTopic, tracker)
	defer sup.stop()
	startExplorerControl(ctx, *identityDir, *explorerListen)

	var sourceReady atomic.Bool
	sourceReady.Store(true)
	reloadSourceDevices := func() error {
		cfgMu.Lock()
		defer cfgMu.Unlock()
		candidate, err := config.Load(*cfgPath)
		if err != nil {
			return err
		}
		sup.stop()
		cfg.Devices = candidate.Devices
		*sup = *startSupervisor(cfg, q, telemetryTopic, tracker)
		sourceReady.Store(true)
		return nil
	}
	// Probation watchdog for server-pushed device templates: if the agent never reaches the broker within
	// the probation window after a push, the previous list is restored and the running poll supervisor reloads the previous list.
	if cfg.ManagedDevices {
		wd := pushCtl
		go func() {
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-t.C:
					drainPushResults()
					c := mcp.Load()
					if res, restart := wd.Settle(c != nil && c.Connected() && sourceReady.Load(), now); res != nil {
						log.Printf("managed devices: %s %s", res.State, res.Detail)
						drainPushResults()
						if restart {
							if err := reloadSourceDevices(); err != nil {
								log.Printf("managed devices rollback reload: %v", err)
							}
						}
					}
				}
			}
		}()
	}

	// Edge-side auto-detect: finds devices with no server and no broker; when the
	// broker is reachable the proposals are also offered as "auto-" scan results.
	startAutodetect(ctx, cfg, detectStore,
		func(b []byte) error {
			mc := mcp.Load()
			if mc == nil || !mc.Connected() {
				return fmt.Errorf("broker not connected")
			}
			return mc.Publish("t/"+cfg.TenantID+"/g/"+cfg.GatewayID+"/scan/result", b)
		},
		func() {
			cfgMu.Lock()
			defer cfgMu.Unlock()
			sup.stop()
			nc, err := config.Load(*cfgPath)
			if err != nil {
				log.Printf("autodetect: reload failed, keeping the current config: %v", err)
			} else {
				*cfg = *nc
			}
			*sup = *startSupervisor(cfg, q, telemetryTopic, tracker)
			log.Printf("autodetect: polling restarted with %d device(s)", len(cfg.Devices))
		})

	// The broker connection comes up in the background: polling, buffering and
	// local rules must not wait for the server.
	go func() {
		var mc *mqttc.Client
		for {
			c, err := mqttc.Connect(cfg, onCmd)
			if err == nil {
				mc = c
				break
			}
			log.Printf("mqtt: %v (retrying in 30s; running offline)", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
		mcp.Store(mc)
		// Fleet manifests: retained release assignments. Verify the staged
		// artifact, then ACK (or fail with the exact reason) on fleet/ack.
		if cfg.FleetPublicKey != "" {
			k, kerr := fleetctl.ParsePublicKey(cfg.FleetPublicKey)
			if kerr != nil {
				log.Fatalf("fleet: %v", kerr)
			}
			fleetctl.TrustedKey, fleetctl.ExpectedTenant = k, cfg.TenantID
			log.Printf("fleet: signed manifests required")
		}
		fleetTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/fleet"
		artifactDir := cfg.ArtifactDir
		if artifactDir == "" {
			artifactDir = paths.Artifacts()
		}
		if err := mc.Subscribe(fleetTopic, func(_ mqtt.Client, m mqtt.Message) {
			ack := fleetctl.HandleManifest(m.Payload(), artifactDir, cfg.Serial)
			if ack.State == "acked" {
				// Verified: apply the config artifact with backup + health check +
				// automatic rollback. The supervisor restarts poll loops on the
				// new config; any failure restores the previous one.
				var mfst fleetctl.Manifest
				if json.Unmarshal(m.Payload(), &mfst) == nil && mfst.ArtifactSHA256 != nil {
					ack = applyFleetConfig(mfst, artifactDir, *cfgPath, cfg, sup, q, telemetryTopic, tracker)
				}
			}
			b, _ := json.Marshal(ack)
			if err := mc.Publish(fleetTopic+"/ack", b); err != nil {
				log.Printf("fleet: ack publish: %v", err)
				return
			}
			log.Printf("fleet: campaign %s -> %s (%s)", ack.CampaignID, ack.State, ack.Detail)
		}); err != nil {
			log.Printf("fleet subscribe: %v", err)
		}

		// Remote maintenance: send recent log lines, or restart this agent. Gate and limits in remoteops.
		opsTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/ops"
		if err := mc.Subscribe(opsTopic, func(_ mqtt.Client, m mqtt.Message) {
			res, ok, restart := opsHandler.Handle(m.Payload(), time.Now())
			log.Printf("ops %s: %s ok=%v %s", res.OpID, res.Kind, res.OK, res.Detail)
			if ok {
				b, _ := json.Marshal(res)
				if err := mc.Publish(opsTopic+"/result", b); err != nil {
					log.Printf("ops %s: result publish: %v", res.OpID, err)
				}
			}
			if restart {
				go func() {
					time.Sleep(2 * time.Second) // let the result leave first
					log.Printf("ops: restarting on an approved request")
					stop()
				}()
			}
		}); err != nil {
			log.Printf("ops subscribe: %v", err)
		}

		// Server-pushed device templates (device list only), signed, with probation and rollback. See cfgpush.
		pubPush := func(res cfgpush.Result) {
			b, _ := json.Marshal(res)
			if err := mc.Publish(pushTopic+"/result", b); err != nil {
				log.Printf("config push %s: result publish: %v", res.PushID, err)
			}
		}
		drainPushResults()
		if cfg.ManagedDevices {
			if res, _ := pushCtl.Settle(true, time.Now()); res != nil {
				drainPushResults()
			}
		}
		if err := mc.Subscribe(pushTopic, func(_ mqtt.Client, m mqtt.Message) {
			sourceReady.Store(false)
			res := pushCtl.Apply(m.Payload(), time.Now())
			log.Printf("config push %s v%d: %s %s", res.PushID, res.Version, res.State, res.Detail)
			if res.State == "applied" {
				drainPushResults()
			} else {
				pubPush(res)
			}
			if res.State == "applied" {
				if err := reloadSourceDevices(); err != nil {
					log.Printf("config push reload failed: %v; restoring previous list", err)
					result, restored := pushCtl.Settle(false, time.Now().Add(cfgpush.Probation+time.Second))
					if restored && result != nil {
						if err := reloadSourceDevices(); err != nil {
							log.Printf("config push rollback reload failed: %v", err)
						}
					} else {
						// Keep readiness false. A restore/state-write failure must never
						// turn the previous list into a confirmation of the new one.
						log.Printf("config push rollback has not been durably confirmed; retrying recovery")
					}
				} else {
					pushCtl.Settle(mc.Connected(), time.Now())
				}
				drainPushResults()
			} else {
				sourceReady.Store(true)
			}
		}); err != nil {
			log.Printf("config push subscribe: %v", err)
		} else {
			log.Printf("config push subscription ready")
		}

		// Commissioning probes: read-only port tests, answered on diag/result.
		// Runs inline; a probe is a single register read with a bounded timeout.
		if err := mc.Subscribe(diagTopic, func(_ mqtt.Client, m mqtt.Message) {
			var req driver.ProbeRequest
			if err := json.Unmarshal(m.Payload(), &req); err != nil {
				log.Printf("diag: bad payload: %v", err)
				return
			}
			timeout := time.Duration(req.TimeoutMs) * time.Millisecond
			if timeout <= 0 || timeout > 30*time.Second {
				timeout = 3 * time.Second
			}
			pctx, cancel := context.WithTimeout(ctx, timeout)
			res := driver.RunProbe(pctx, nil, req)
			cancel()
			b, _ := json.Marshal(res)
			if err := mc.Publish(diagTopic+"/result", b); err != nil {
				log.Printf("diag: result publish: %v", err)
				return
			}
			log.Printf("diag: probe for session %s: ok=%v (%dms)", res.SessionID, res.OK, res.LatencyMs)
		}); err != nil {
			log.Printf("diag subscribe: %v", err)
		} else {
			log.Printf("diag subscription ready")
		}

		// Dashboard discovery scans (read-only): answered on scan/result. Runs in
		// its own goroutine; scanMu keeps it to one at a time.
		scanTopic := "t/" + cfg.TenantID + "/g/" + cfg.GatewayID + "/scan"
		if err := mc.Subscribe(scanTopic, func(_ mqtt.Client, m mqtt.Message) {
			payload := append([]byte(nil), m.Payload()...)
			go func() {
				res := runScanRequest(ctx, payload, nil, cfgSnapshot(cfg).Autodetect)
				b, _ := json.Marshal(res)
				if err := mc.Publish(scanTopic+"/result", b); err != nil {
					log.Printf("scan: result publish: %v", err)
					return
				}
				log.Printf("scan %s (%s): ok=%v", res.ScanID, res.Kind, res.OK)
			}()
		}); err != nil {
			log.Printf("scan subscribe: %v", err)
		}

		// Drain loop: publish buffered items, delete only after broker ACK.
		go func() {
			t := time.NewTicker(2 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					items, err := q.Next(ctx, 100)
					if err != nil {
						log.Printf("queue next: %v", err)
						continue
					}
					for _, it := range items {
						if err := mc.Publish(it.Topic, it.Payload); err != nil {
							log.Printf("publish: %v (keeping %d buffered)", err, it.ID)
							break
						}
						if err := q.Ack(ctx, it.ID); err != nil {
							log.Printf("queue ack: %v", err)
						}
					}
				}
			}
		}()

	}()
	defer func() {
		if c := mcp.Load(); c != nil {
			c.Close()
		}
	}()

	log.Printf("edge-agent up: gateway=%s tenant=%s devices=%d", cfg.GatewayID, cfg.TenantID, len(cfg.Devices))
	<-ctx.Done()
	log.Printf("shutting down")
}

// supervisor owns the per-device poll goroutines for one loaded config.
var writers = &writerRegistry{}

type supervisor struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func startSupervisor(cfg *config.Config, q *queue.Queue, telemetryTopic string, tr *localui.Tracker) *supervisor {
	tr.Reset()
	writers.reset()
	ctx, cancel := context.WithCancel(context.Background())
	s := &supervisor{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		var wg sync.WaitGroup
		for _, dev := range cfg.Devices {
			dev := dev
			tr.Register(dev.ID, dev.Profile)
			d, err := driver.New(dev)
			if err != nil {
				tr.RecordError(dev.ID, dev.Profile, err)
				log.Printf("device %s: %v (will retry next reload)", dev.ID, err)
				continue
			}
			defer d.Close()
			if reader, ok := d.(driver.RangeReader); ok {
				transport, endpoint := "rtu", dev.Port
				if dev.Profile == "modbus-tcp" {
					transport = "tcp"
					port := dev.NetPort
					if port == 0 {
						port = 502
					}
					endpoint = net.JoinHostPort(dev.Host, fmt.Sprint(port))
				}
				remove := explorerDrivers.Add(explorer.Connection{Name: dev.ID, Transport: transport, Endpoint: endpoint, Unit: dev.Address}, reader)
				defer remove() // LIFO: detach and drain before the driver closes
			}
			if w, ok := d.(driver.Writer); ok && len(dev.Writes) > 0 {
				writers.set(dev.ID, w)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				t := time.NewTicker(dev.Interval)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						readings, err := d.Poll(ctx)
						if err != nil {
							log.Printf("poll %s: %v", dev.ID, err)
							tr.RecordError(dev.ID, dev.Profile, err)
							continue
						}
						vals := map[string]float64{}
						for _, r := range readings {
							vals[r.PointID] = r.Value
						}
						tr.RecordRead(dev.ID, dev.Profile, vals)
						if e := ruleObs.Load(); e != nil {
							e.Observe(dev.ID, vals)
						}
						for _, r := range readings {
							e := envelope{
								EventID: uuid.NewString(), TenantID: cfg.TenantID,
								GatewayID: cfg.GatewayID, DeviceID: r.DeviceID, PointID: r.PointID,
								ObservedAt: time.Now().UTC().Format(time.RFC3339Nano),
								Value:      r.Value, Unit: r.Unit, Quality: "measured", SchemaVersion: 1,
							}
							b, _ := json.Marshal(e)
							if err := q.Put(ctx, telemetryTopic, b); err != nil {
								log.Printf("queue put: %v", err)
							}
						}
					}
				}
			}()
		}
		wg.Wait()
	}()
	log.Printf("supervisor up: %d devices", len(cfg.Devices))
	return s
}

func (s *supervisor) stop() {
	s.cancel()
	<-s.done
}

// applyFleetConfig installs a verified config artifact and restarts the poll
// supervisor on it. Identity is pinned: a config naming a different gateway
// or tenant is refused. Any install/validation failure rolls back
// byte-for-byte and restarts the old loops; the ACK reports the outcome.
func applyFleetConfig(m fleetctl.Manifest, artifactDir, cfgPath string, cfg *config.Config, sup *supervisor, q *queue.Queue, telemetryTopic string, tracker *localui.Tracker) fleetctl.Ack {
	ack := fleetctl.Ack{CampaignID: m.CampaignID}
	artPath, err := fleetctl.ArtifactPath(artifactDir, *m.ArtifactSHA256)
	if err != nil {
		ack.State, ack.Detail = "failed", err.Error()
		return ack
	}
	newCfg, err := config.Load(artPath)
	if err != nil {
		ack.State, ack.Detail = "failed", "new config invalid: "+err.Error()
		return ack
	}
	if newCfg.GatewayID != cfg.GatewayID || newCfg.TenantID != cfg.TenantID {
		ack.State = "failed"
		ack.Detail = "config identity mismatch: refusing another gateway's config"
		return ack
	}

	if err := validateRulesFor(newCfg, cfgPath); err != nil {
		ack.State, ack.Detail = "failed", "new config's local rules invalid: "+err.Error()
		return ack
	}
	cfgMu.Lock()
	defer cfgMu.Unlock()
	sup.stop()
	res := fleetctl.ApplyConfig(artPath, cfgPath)
	if !res.Applied {
		// rollback supervisor to the (untouched) old config
		*sup = *startSupervisor(cfg, q, telemetryTopic, tracker)
		ack.State = "failed"
		ack.Detail = fmt.Sprintf("release %s apply failed, rolled back: %v", m.Version, res.Err)
		return ack
	}
	// health check: the installed config loads and its supervisor starts
	installed, err := config.Load(cfgPath)
	if err != nil || len(installed.Devices) != res.Devices {
		if rbErr := fleetctl.Rollback(cfgPath, res.BackupPath); rbErr != nil {
			log.Printf("fleet: ROLLBACK FAILED: %v", rbErr)
		}
		*sup = *startSupervisor(cfg, q, telemetryTopic, tracker)
		ack.State = "failed"
		ack.Detail = fmt.Sprintf("release %s failed health check, rolled back", m.Version)
		return ack
	}
	*cfg = *installed
	*sup = *startSupervisor(cfg, q, telemetryTopic, tracker)
	if _, err := restartLocalRules(cfg); err != nil {
		log.Printf("fleet: local rules restart: %v", err)
	}
	ack.State = "acked"
	ack.Detail = fmt.Sprintf("release %s applied: %d devices polling (backup %s)", m.Version, res.Devices, res.BackupPath)
	return ack
}

// startLocalUI serves the read-only status page unless disabled in config.
func startLocalUI(ctx context.Context, cfg *config.Config, q *queue.Queue, ds *autodetect.Store, connected func() bool, tr *localui.Tracker) {
	addr := cfg.UI.Listen
	if addr == "off" {
		return
	}
	if addr == "" {
		addr = "127.0.0.1:8088"
	}
	h := localui.Handler(localui.Info{
		GatewayID: cfg.GatewayID, TenantID: cfg.TenantID, Version: version,
		BrokerHost: fmt.Sprintf("%s:%d", cfg.MQTT.Host, cfg.MQTT.Port), BrokerTLS: cfg.MQTT.TLS,
		Connected: connected, QueueDepth: q.Depth,
		Discoveries: func() any { return ds.Snapshot() },
	}, tr)
	go func() {
		if err := localui.Serve(ctx, addr, h); err != nil {
			log.Printf("local ui: %v (status page disabled)", err)
		}
	}()
	log.Printf("local status page on http://%s", addr)
}
