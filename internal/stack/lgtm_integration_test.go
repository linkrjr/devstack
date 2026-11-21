//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run with: go test -tags integration -run LGTM ./internal/stack
// Needs a running Docker and free ports 80, 4317 and 4318.

const (
	busyboxImage    = "busybox:1.37"
	curlImage       = "curlimages/curl:8.11.1"
	telemetrygenRef = "ghcr.io/open-telemetry/opentelemetry-collector-contrib/telemetrygen:v0.120.0"
)

// --- minimal protobuf encoding of the OTLP export requests ---

func pbVarint(v uint64) []byte {
	var b []byte
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func pbBytes(field int, b []byte) []byte {
	return append(append(pbVarint(uint64(field)<<3|2), pbVarint(uint64(len(b)))...), b...)
}

func pbString(field int, s string) []byte { return pbBytes(field, []byte(s)) }

func pbInt(field int, v uint64) []byte { return append(pbVarint(uint64(field)<<3), pbVarint(v)...) }

func pbFixed64(field int, v uint64) []byte {
	return binary.LittleEndian.AppendUint64(pbVarint(uint64(field)<<3|1), v)
}

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// otlpResource is a Resource whose only attribute is service.name.
func otlpResource(service string) []byte {
	kv := cat(pbString(1, "service.name"), pbBytes(2, pbString(1, service)))
	return pbBytes(1, pbBytes(1, kv))
}

type otlpSignal struct {
	name    string // logs, traces or metrics
	service string // gRPC service
	request []byte
}

// traceIDOf is the trace id of the span otlpSignals sends for service (at most 16 bytes long).
func traceIDOf(service string) []byte {
	return append([]byte(service), make([]byte, 16-len(service))...)
}

// otlpSignals returns one log record, one span and one gauge sample from service.
func otlpSignals(service string) []otlpSignal {
	now := uint64(time.Now().UnixNano())
	traceID, spanID := traceIDOf(service), make([]byte, 8)
	binary.BigEndian.PutUint64(spanID, now)
	record := cat(pbFixed64(1, now), pbInt(2, 9), pbBytes(5, pbString(1, "itest log from "+service)))
	span := cat(pbBytes(1, traceID), pbBytes(2, spanID), pbString(5, "itest span"), pbInt(6, 1), pbFixed64(7, now), pbFixed64(8, now+uint64(time.Millisecond)))
	gauge := cat(pbString(1, "itest_gauge"), pbBytes(5, pbBytes(1, cat(pbFixed64(3, now), pbFixed64(4, 0x4045000000000000)))))
	return []otlpSignal{
		{"logs", "opentelemetry.proto.collector.logs.v1.LogsService", pbBytes(1, cat(otlpResource(service), pbBytes(2, pbBytes(2, record))))},
		{"traces", "opentelemetry.proto.collector.trace.v1.TraceService", pbBytes(1, cat(otlpResource(service), pbBytes(2, pbBytes(2, span))))},
		{"metrics", "opentelemetry.proto.collector.metrics.v1.MetricsService", pbBytes(1, cat(otlpResource(service), pbBytes(2, pbBytes(2, gauge))))},
	}
}

// sendOTLPHTTP posts the signals to the collector's OTLP/HTTP receiver on the host.
func sendOTLPHTTP(t *testing.T, port int, service string) {
	t.Helper()
	for _, sig := range otlpSignals(service) {
		resp, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/%s", port, sig.name), "application/x-protobuf", bytes.NewReader(sig.request))
		if err != nil {
			t.Fatalf("OTLP/HTTP %s: %v", sig.name, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("OTLP/HTTP %s: %d %s", sig.name, resp.StatusCode, body)
		}
	}
}

// sendOTLPGRPC calls the collector's OTLP/gRPC receiver on the host over
// cleartext HTTP/2, which is all gRPC is.
func sendOTLPGRPC(t *testing.T, port int, service string) {
	t.Helper()
	tr := &http.Transport{Protocols: new(http.Protocols)}
	tr.Protocols.SetUnencryptedHTTP2(true)
	client := &http.Client{Transport: tr, Timeout: 20 * time.Second}
	for _, sig := range otlpSignals(service) {
		frame := append([]byte{0}, binary.BigEndian.AppendUint32(nil, uint32(len(sig.request)))...)
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/%s/Export", port, sig.service), bytes.NewReader(append(frame, sig.request...)))
		req.Header.Set("Content-Type", "application/grpc")
		req.Header.Set("TE", "trailers")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("OTLP/gRPC %s: %v", sig.name, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		status := resp.Trailer.Get("Grpc-Status")
		if status == "" {
			status = resp.Header.Get("Grpc-Status")
		}
		if resp.StatusCode != http.StatusOK || status != "0" {
			t.Fatalf("OTLP/gRPC %s: http %d, grpc-status %q, message %q", sig.name, resp.StatusCode, status, resp.Trailer.Get("Grpc-Message"))
		}
	}
}

// sendFromContainer sends a log and a metric with telemetrygen, and a span with
// curl, from containers on the stack network to endpoint (lgtm:4317 or
// lgtm:4318). telemetrygen cannot set a trace id, so curl posts the span that
// otlpSignals builds and the test finds it by id.
func sendFromContainer(t *testing.T, s Stack, endpoint, service string, useHTTP bool) {
	t.Helper()
	for _, sig := range []string{"logs", "metrics"} {
		args := []string{"run", "--rm", "--network", s.Network(), telemetrygenRef, sig,
			"--otlp-insecure", "--otlp-endpoint", endpoint, "--otlp-attributes", `service.name="` + service + `"`}
		if useHTTP {
			args = append(args, "--otlp-http")
		}
		args = append(args, "--"+sig, "1")
		if out, err := dockerRun(args...); err != nil {
			t.Fatalf("telemetrygen %s to %s: %v\n%s", sig, endpoint, err, out)
		}
	}
	dir := t.TempDir()
	span := otlpSignals(service)[1]
	body, url, headers := span.request, "http://"+endpoint+"/v1/traces", []string{"-H", "Content-Type: application/x-protobuf"}
	if !useHTTP {
		body = append(append([]byte{0}, binary.BigEndian.AppendUint32(nil, uint32(len(body)))...), body...)
		url = "http://" + endpoint + "/" + span.service + "/Export"
		headers = []string{"--http2-prior-knowledge", "-H", "Content-Type: application/grpc", "-H", "TE: trailers"}
	}
	if err := os.WriteFile(filepath.Join(dir, "span.bin"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"run", "--rm", "--network", s.Network(), "-v", dir + ":/d:ro", curlImage, "-sS", "-D", "-", "-o", "/dev/null", "--data-binary", "@/d/span.bin"}, headers...)
	out, err := dockerRun(append(args, url)...)
	if err != nil || !strings.Contains(out, " 200") || (!useHTTP && !strings.Contains(strings.ToLower(out), "grpc-status: 0")) {
		t.Fatalf("curl span to %s: %v\n%s", url, err, out)
	}
}

// --- Grafana through the proxy ---

type grafana struct {
	t        *testing.T
	host     string // Host header, which may carry a port
	user     string
	password string
}

// do sends a request to the proxy on the host port 80 as g.host without
// following redirects. A user of "" sends no credentials.
func (g grafana) do(method, path, user, password string, body any) (*http.Response, []byte) {
	g.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://127.0.0.1"+path, rd)
	req.Host = g.host
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.SetBasicAuth(user, password)
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		g.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

// admin is do with the stack's admin credentials.
func (g grafana) admin(method, path string, body any) (*http.Response, []byte) {
	g.t.Helper()
	return g.do(method, path, g.user, g.password, body)
}

// dataSources maps each provisioned data source's type to its uid.
func (g grafana) dataSources() map[string]string {
	g.t.Helper()
	_, b := g.admin(http.MethodGet, "/api/datasources", nil)
	var list []struct{ Type, UID string }
	if err := json.Unmarshal(b, &list); err != nil {
		g.t.Fatalf("data sources: %v: %s", err, b)
	}
	out := map[string]string{}
	for _, d := range list {
		out[d.Type] = d.UID
	}
	return out
}

// queryCount runs a query on a data source through Grafana and returns how
// many results (log streams, traces or series) it found.
func (g grafana) queryCount(dsType, query string) int {
	g.t.Helper()
	uid, ok := g.dataSources()[dsType]
	if !ok {
		g.t.Fatalf("no %s data source: %v", dsType, g.dataSources())
	}
	path := "/api/datasources/proxy/uid/" + uid
	switch dsType {
	case "loki":
		path += "/loki/api/v1/query_range?limit=10&query=" + url.QueryEscape(query)
	case "tempo":
		path += "/api/search?q=" + url.QueryEscape(query)
	case "prometheus":
		path += "/api/v1/query?query=" + url.QueryEscape(query)
	}
	resp, b := g.admin(http.MethodGet, path, nil)
	if resp.StatusCode != http.StatusOK {
		return 0
	}
	var res struct {
		Data struct {
			Result []json.RawMessage `json:"result"`
		} `json:"data"`
		Traces []json.RawMessage `json:"traces"`
	}
	_ = json.Unmarshal(b, &res)
	return len(res.Data.Result) + len(res.Traces)
}

// seen waits up to 30 seconds for the log, span and metric of service to be
// visible in Loki, Tempo and Prometheus. The span is looked up by the trace id
// that every sender in this file gives it.
func (g grafana) seen(service string) {
	g.t.Helper()
	for ds, q := range map[string]string{
		"loki":       `{service_name="` + service + `"}`,
		"prometheus": `last_over_time({job="` + service + `"}[1h])`,
	} {
		began := time.Now()
		for g.queryCount(ds, q) == 0 {
			if time.Since(began) > 30*time.Second {
				g.t.Errorf("%s has nothing for service %q after 30s (query %s)", ds, service, q)
				break
			}
			time.Sleep(time.Second)
		}
	}
	if !g.traceStored(service) {
		g.t.Errorf("tempo has no span for service %q", service)
	}
}

// traceStored waits up to 30 seconds for Tempo to return the span sent for service by trace id.
func (g grafana) traceStored(service string) bool {
	g.t.Helper()
	uid := g.dataSources()["tempo"]
	for began := time.Now(); time.Since(began) < 30*time.Second; time.Sleep(time.Second) {
		if resp, _ := g.admin(http.MethodGet, "/api/datasources/proxy/uid/"+uid+"/api/traces/"+hex.EncodeToString(traceIDOf(service)), nil); resp.StatusCode == http.StatusOK {
			return true
		}
	}
	return false
}

// ready waits for the proxy to route g.host to Grafana. Right after up starts a
// fresh shared proxy, its first requests fail with a connection error (EOF,
// refused) or 404/502 until it has picked the container up. That cold-start delay
// belongs to the generic proxy: mailpit behaves the same. It is a few seconds,
// and the wait is bounded at 60 seconds. It logs the delay it saw.
func (g grafana) ready() {
	g.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/login", nil)
	req.Host = g.host
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	began := time.Now()
	for time.Since(began) < 60*time.Second {
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				g.t.Logf("proxy routed %s to Grafana after %s", g.host, time.Since(began).Round(time.Second))
				return
			}
		}
		time.Sleep(time.Second)
	}
	g.t.Fatalf("the proxy does not route %s to Grafana after 60s", g.host)
}

// gone reports whether none of Loki, Tempo and Prometheus has anything for service.
func (g grafana) gone(service string) bool {
	uid := g.dataSources()["tempo"]
	resp, _ := g.admin(http.MethodGet, "/api/datasources/proxy/uid/"+uid+"/api/traces/"+hex.EncodeToString(traceIDOf(service)), nil)
	return g.queryCount("loki", `{service_name="`+service+`"}`) == 0 && resp.StatusCode == http.StatusNotFound &&
		g.queryCount("prometheus", `last_over_time({job="`+service+`"}[1h])`) == 0
}

func (g grafana) loginStatus(user, password string) int {
	g.t.Helper()
	resp, _ := g.do(http.MethodPost, "/login", "", "", map[string]string{"user": user, "password": password})
	return resp.StatusCode
}

func TestLGTMStackServesGrafanaAndStoresOTLPTelemetry(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-lgtm"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := exposed(project, spec(t, "lgtm"))
	out := upProject(t, s, specs...)
	host := "grafana." + project + ".localhost"
	g := grafana{t: t, host: host, user: "admin", password: "admin"}

	t.Run("accepts OTLP over HTTP and gRPC from the host as soon as up returns", func(t *testing.T) {
		sendOTLPHTTP(t, 4318, "itest-early-http")
		sendOTLPGRPC(t, 4317, "itest-early-grpc")
	})
	g.ready()

	t.Run("up leaves lgtm healthy", func(t *testing.T) {
		cs, err := s.Containers(ctx)
		if err != nil || len(cs) != 1 || cs[0].Service != "lgtm" || cs[0].Health != "healthy" {
			t.Errorf("containers = %+v, %v; want lgtm healthy", cs, err)
		}
		if !strings.Contains(out, "lgtm: healthy") {
			t.Errorf("up output has no healthy line:\n%s", out)
		}
	})

	t.Run("the image health check script exists and passes", func(t *testing.T) {
		var o bytes.Buffer
		if err := s.Compose(ctx, nil, &o, &o, "exec", "-T", "lgtm", "/otel-lgtm/docker/healthcheck.sh"); err != nil {
			t.Errorf("%v\n%s", err, o.String())
		}
	})

	t.Run("publishes the OTLP ports on 127.0.0.1 and no Grafana port", func(t *testing.T) {
		for port, want := range map[string]string{"4317": "127.0.0.1:4317", "4318": "127.0.0.1:4318"} {
			var o bytes.Buffer
			if err := s.Compose(ctx, nil, &o, &o, "port", "lgtm", port); err != nil || strings.TrimSpace(o.String()) != want {
				t.Errorf("port %s published as %q, %v; want %s", port, o.String(), err, want)
			}
		}
		var o bytes.Buffer
		if err := s.Compose(ctx, nil, &o, &o, "port", "lgtm", "3000"); err == nil && !strings.Contains(o.String(), "invalid IP") {
			t.Errorf("Grafana's port 3000 is published as %q", o.String())
		}
	})

	t.Run("shows the Grafana login page through the proxy", func(t *testing.T) {
		resp, body := g.do(http.MethodGet, "/login", "", "", nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Grafana") {
			t.Errorf("login page: %d, %.200s", resp.StatusCode, body)
		}
	})

	t.Run("sends a visitor who has not logged in to the login page on the proxy hostname", func(t *testing.T) {
		resp, _ := g.do(http.MethodGet, "/", "", "", nil)
		if loc := resp.Header.Get("Location"); resp.StatusCode/100 != 3 || !strings.HasSuffix(loc, "/login") || (strings.Contains(loc, "://") && !strings.HasPrefix(loc, "http://"+host+"/")) {
			t.Errorf("GET / = %d, Location %q; want a redirect to /login on %s", resp.StatusCode, loc, host)
		}
		if resp, _ := g.do(http.MethodGet, "/api/user", "", "", nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("anonymous /api/user = %d, want 401", resp.StatusCode)
		}
	})

	t.Run("logs in as admin with the password admin", func(t *testing.T) {
		if code := g.loginStatus("admin", "admin"); code != http.StatusOK {
			t.Errorf("login status = %d, want 200", code)
		}
	})

	t.Run("builds share links on the proxy hostname, never localhost:3000", func(t *testing.T) {
		resp, b := g.admin(http.MethodPost, "/api/short-urls", map[string]string{"path": "d/itest"})
		var link struct{ URL string }
		_ = json.Unmarshal(b, &link)
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(link.URL, "http://"+host+"/") {
			t.Errorf("share link = %d %q, want a link on http://%s/", resp.StatusCode, link.URL, host)
		}
	})

	t.Run("reaches Grafana at the proxy hostname on port 80 from a container on the stack network", func(t *testing.T) {
		// busybox wget resolves through Docker's DNS; curl would resolve *.localhost to loopback itself.
		o, err := dockerRun("run", "--rm", "--network", s.Network(), busyboxImage, "wget", "-q", "-O", "/dev/null", "http://"+host+"/login")
		if err != nil {
			t.Errorf("wget from the stack network: %v\n%s", err, o)
		}
	})

	t.Run("provisions working Loki, Tempo and Prometheus data sources", func(t *testing.T) {
		ds := g.dataSources()
		for _, typ := range []string{"loki", "tempo", "prometheus"} {
			uid, ok := ds[typ]
			if !ok {
				t.Errorf("no %s data source in %v", typ, ds)
				continue
			}
			resp, b := g.admin(http.MethodGet, "/api/datasources/uid/"+uid+"/health", nil)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("%s health = %d %s", typ, resp.StatusCode, b)
			}
		}
	})

	t.Run("shows a log, span and metric sent over OTLP/HTTP from the host", func(t *testing.T) {
		sendOTLPHTTP(t, 4318, "itest-http")
		g.seen("itest-http")
	})

	t.Run("shows a log, span and metric sent over OTLP/gRPC from the host", func(t *testing.T) {
		sendOTLPGRPC(t, 4317, "itest-grpc")
		g.seen("itest-grpc")
	})

	t.Run("shows a log, span and metric sent over OTLP/gRPC from a container to lgtm:4317", func(t *testing.T) {
		sendFromContainer(t, s, "lgtm:4317", "itest-net-grpc", false)
		g.seen("itest-net-grpc")
	})

	t.Run("shows a log, span and metric sent over OTLP/HTTP from a container to lgtm:4318", func(t *testing.T) {
		sendFromContainer(t, s, "lgtm:4318", "itest-net-http", true)
		g.seen("itest-net-http")
	})

	// Persistence: what exists now must survive down and up, and go with the volume.
	if resp, b := g.admin(http.MethodPost, "/api/admin/users", map[string]string{"name": "itest", "login": "itest-user", "password": "itest-pass"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("create user: %d %s", resp.StatusCode, b)
	}
	if resp, b := g.admin(http.MethodPost, "/api/dashboards/db", map[string]any{"overwrite": true, "dashboard": map[string]any{"uid": "itest-dash", "title": "itest dashboard"}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("create dashboard: %d %s", resp.StatusCode, b)
	}
	// Tempo keeps a new span in memory and writes it to disk about a minute after it
	// arrived, and down does not flush it: a span younger than that is lost with the
	// container (checked by hand: gone after 10s, kept after 100s). Wait until the
	// search finds itest-http, which only happens once it is on disk, so that the
	// persistence check below is about the volume.
	for began := time.Now(); g.queryCount("tempo", `{resource.service.name="itest-http"}`) == 0; time.Sleep(time.Second) {
		if time.Since(began) > 120*time.Second {
			t.Fatal("tempo never wrote the span of itest-http to disk")
		}
	}
	restart := func(volumes bool) {
		t.Helper()
		if err := s.Down(ctx, volumes, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		upProject(t, s, exposed(project, spec(t, "lgtm"))...)
		g.ready()
	}

	restart(false)
	t.Run("keeps telemetry, dashboards and users across down and up", func(t *testing.T) {
		g.t = t
		g.seen("itest-http")
		if resp, _ := g.admin(http.MethodGet, "/api/dashboards/uid/itest-dash", nil); resp.StatusCode != http.StatusOK {
			t.Errorf("dashboard after down and up: %d", resp.StatusCode)
		}
		if code := g.loginStatus("itest-user", "itest-pass"); code != http.StatusOK {
			t.Errorf("login of the created user after down and up = %d, want 200", code)
		}
	})

	restart(true)
	t.Run("drops telemetry, dashboards and users with down --volumes", func(t *testing.T) {
		g.t = t
		if !g.gone("itest-http") {
			t.Errorf("telemetry of itest-http survived down --volumes")
		}
		if resp, _ := g.admin(http.MethodGet, "/api/dashboards/uid/itest-dash", nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("dashboard after down --volumes: %d, want 404", resp.StatusCode)
		}
		if code := g.loginStatus("itest-user", "itest-pass"); code == http.StatusOK {
			t.Errorf("created user can still log in after down --volumes")
		}
	})
}

func TestLGTMWithCustomCredentialsPortsAndProxyPortKeepsGrafanaLinksOnTheProxyAddress(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-lgtm-custom"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	sp := spec(t, "lgtm")
	sp.Values.Cred["user"], sp.Values.Cred["password"] = "u", "p"
	sp.Values.Port["otlp_grpc"], sp.Values.Port["otlp_http"] = 24317, 24318
	sp.Expose(project, 8080) // the proxy itself stays on port 80; only the configured port is in Grafana's URL
	upProject(t, s, sp)
	host := "grafana." + project + ".localhost:8080"
	g := grafana{t: t, host: host, user: "u", password: "p"}
	g.ready()

	t.Run("logs in with the configured user and password", func(t *testing.T) {
		if code := g.loginStatus("u", "p"); code != http.StatusOK {
			t.Errorf("login u/p = %d, want 200", code)
		}
	})

	t.Run("refuses admin / admin on the fresh volume", func(t *testing.T) {
		if code := g.loginStatus("admin", "admin"); code != http.StatusUnauthorized {
			t.Errorf("login admin/admin = %d, want 401", code)
		}
	})

	t.Run("keeps the proxy port in the login redirect and share links", func(t *testing.T) {
		resp, _ := g.do(http.MethodGet, "/", "", "", nil)
		if loc := resp.Header.Get("Location"); resp.StatusCode/100 != 3 || (strings.Contains(loc, "://") && !strings.HasPrefix(loc, "http://"+host+"/")) || strings.Contains(loc, "localhost:3000") {
			t.Errorf("GET / = %d, Location %q; want a redirect on %s", resp.StatusCode, loc, host)
		}
		_, b := g.admin(http.MethodPost, "/api/short-urls", map[string]string{"path": "d/itest"})
		var link struct{ URL string }
		_ = json.Unmarshal(b, &link)
		if !strings.HasPrefix(link.URL, "http://"+host+"/") {
			t.Errorf("share link = %q, want a link on http://%s/", link.URL, host)
		}
	})

	t.Run("receives OTLP on the moved host ports", func(t *testing.T) {
		sendOTLPHTTP(t, 24318, "itest-moved-http")
		sendOTLPGRPC(t, 24317, "itest-moved-grpc")
		g.seen("itest-moved-http")
		g.seen("itest-moved-grpc")
	})

	t.Run("receives OTLP from the stack network on the container ports whatever the host ports", func(t *testing.T) {
		sendFromContainer(t, s, "lgtm:4317", "itest-moved-net", false)
		g.seen("itest-moved-net")
	})
}

// dockerRun runs docker with args and returns its combined output.
func dockerRun(args ...string) (string, error) {
	var o bytes.Buffer
	err := execDocker(context.Background(), "", nil, &o, &o, args...)
	return o.String(), err
}
