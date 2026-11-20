package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	neturl "net/url"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// connection is a Superset database connection devstack registers: its name
// and SQLAlchemy URI.
type connection struct{ name, uri string }

// sqlServices are the services whose databases Superset gets connections to,
// with the SQLAlchemy scheme of the driver the superset image installs.
var sqlServices = []struct{ service, scheme string }{
	{"postgres", "postgresql+psycopg2"},
	{"mysql", "mysql+pymysql"},
}

// supersetConnections are the connections superset should have to the SQL
// services in cs, in catalog order, writer before reader, reached by their
// stack-network name. Without a running superset there are none. Credentials
// are the recorded settings', else the catalog's defaults.
func supersetConnections(cs []Container, settings map[string]Settings) []connection {
	if !isRunning(cs, "superset") {
		return nil
	}
	var out []connection
	for _, sql := range sqlServices {
		svc, ok := catalogService(sql.service)
		if !ok || !isRunning(cs, sql.service) {
			continue
		}
		cred := svc.Defaults().Cred
		for k, v := range settings[sql.service].Credentials {
			cred[k] = v
		}
		add := func(name, host string, port int) {
			u := neturl.URL{
				Scheme: sql.scheme, User: neturl.UserPassword(cred["user"], cred["password"]),
				Host: fmt.Sprintf("%s:%d", host, port), Path: "/" + cred["database"],
			}
			out = append(out, connection{name, u.String()})
		}
		writer := svc.Containers[0]
		add(sql.service, writer.Name, writer.Ports[0].Container)
		if svc.Replica != nil && isRunning(cs, svc.Replica.Reader.Name) {
			reader := svc.Replica.Reader
			add(sql.service+" (reader)", reader.Name, reader.Ports[0].Container)
		}
	}
	return out
}

func isRunning(cs []Container, service string) bool {
	for _, c := range cs {
		if c.Service == service && c.State == "running" {
			return true
		}
	}
	return false
}

func catalogService(name string) (catalog.Service, bool) {
	for _, s := range catalog.All() {
		if s.Name == name {
			return s, true
		}
	}
	return catalog.Service{}, false
}

// registerConnections adds, to the superset running in cs, the connections
// it lacks to the SQL services running in cs (see supersetConnections),
// through the proxy on proxyPort. It works from what runs, so it covers
// services this Up did not start. Nothing is printed when none is added.
func (s Stack) registerConnections(ctx context.Context, cs []Container, proxyPort int, progress io.Writer) error {
	if len(supersetConnections(cs, nil)) == 0 {
		return nil
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	conns := supersetConnections(cs, settings)
	sp, _ := config.Resolve([]string{"superset"}, nil)
	sp[0].Expose(s.Host, proxyPort)
	for k, v := range settings["superset"].Credentials {
		sp[0].Values.Cred[k] = v
	}
	base, host, err := proxyEndpoint(sp[0].Values.URL["web"])
	if err != nil {
		return err
	}
	api := supersetAPI{base: base, host: host, user: sp[0].Values.Cred["user"], password: sp[0].Values.Cred["password"]}
	return api.addConnections(ctx, conns, progress)
}

// supersetAPI is the REST API of one Superset, dialled at base with host as
// the Host header (see ollamaAPI), logged in as user.
type supersetAPI struct{ base, host, user, password string }

// addConnections creates each of conns that Superset has no database of the
// same name for, printing a line per connection created. Existing ones are
// never touched. The first failure stops it, naming the connection.
func (a supersetAPI) addConnections(ctx context.Context, conns []connection, progress io.Writer) error {
	if len(conns) == 0 {
		return nil
	}
	fail := func(name string, err error) error {
		return fmt.Errorf("superset: cannot add connection %q: %w", name, err)
	}
	jar, _ := cookiejar.New(nil)
	c := &supersetClient{supersetAPI: a, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	if err := c.login(ctx); err != nil {
		return fail(conns[0].name, err)
	}
	existing, err := c.databaseNames(ctx)
	if err != nil {
		return fail(conns[0].name, err)
	}
	for _, conn := range conns {
		if existing[conn.name] {
			continue
		}
		if err := c.addDatabase(ctx, conn); err != nil {
			return fail(conn.name, err)
		}
		fmt.Fprintf(progress, "  superset: added connection %q\n", conn.name)
	}
	return nil
}

// supersetClient is a logged-in session: a bearer token and, for writes,
// the CSRF token with the session cookie it belongs to.
type supersetClient struct {
	supersetAPI
	http  *http.Client
	token string
	csrf  string
}

// do sends a JSON request and returns the body of a 2xx answer; anything
// else is an error carrying Superset's message.
func (c *supersetClient) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	var payload io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, payload)
	if err != nil {
		return nil, 0, err
	}
	req.Host = c.host
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRFToken", c.csrf)
		req.Header.Set("Referer", "http://"+c.host+"/")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return b, resp.StatusCode, fmt.Errorf("%s %s answered %s: %s", method, path, resp.Status, supersetMessage(b))
	}
	return b, resp.StatusCode, nil
}

// supersetMessage is the reason in an error answer: its message, msg or first
// error's message, else the body itself.
func supersetMessage(body []byte) string {
	var e struct {
		Message any `json:"message"`
		Msg     string
		Errors  []struct{ Message string }
	}
	if json.Unmarshal(body, &e) == nil {
		switch {
		case e.Message != nil:
			if s, ok := e.Message.(string); ok {
				return s
			}
			b, _ := json.Marshal(e.Message)
			return string(b)
		case e.Msg != "":
			return e.Msg
		case len(e.Errors) > 0:
			return e.Errors[0].Message
		}
	}
	return strings.TrimSpace(string(body))
}

// login gets the access token and the CSRF token. The proxy answers 404 or
// 5xx until it has picked up superset's route, so those are retried briefly.
func (c *supersetClient) login(ctx context.Context) error {
	creds := map[string]any{"username": c.user, "password": c.password, "provider": "db", "refresh": false}
	var body []byte
	var err error
	for attempt := 0; ; attempt++ {
		var status int
		body, status, err = c.do(ctx, http.MethodPost, "/api/v1/security/login", creds)
		if err == nil || attempt == 15 || (status != http.StatusNotFound && status < 500 && status != 0) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if err != nil {
		return err
	}
	var login struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &login); err != nil || login.AccessToken == "" {
		return fmt.Errorf("login answered no access token")
	}
	c.token = login.AccessToken
	body, _, err = c.do(ctx, http.MethodGet, "/api/v1/security/csrf_token/", nil)
	if err != nil {
		return err
	}
	var csrf struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(body, &csrf); err != nil || csrf.Result == "" {
		return fmt.Errorf("superset answered no CSRF token")
	}
	c.csrf = csrf.Result
	return nil
}

// databaseNames are the names of all connections Superset has.
func (c *supersetClient) databaseNames(ctx context.Context) (map[string]bool, error) {
	q := neturl.Values{"q": {"(columns:!(database_name),page_size:-1)"}}
	body, _, err := c.do(ctx, http.MethodGet, "/api/v1/database/?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Result []struct {
			Name string `json:"database_name"`
		}
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("cannot read the database list: %w", err)
	}
	names := map[string]bool{}
	for _, d := range list.Result {
		names[d.Name] = true
	}
	return names, nil
}

// addDatabase creates the connection; Superset tests it first and refuses
// one that cannot connect.
func (c *supersetClient) addDatabase(ctx context.Context, conn connection) error {
	_, _, err := c.do(ctx, http.MethodPost, "/api/v1/database/", map[string]any{
		"database_name": conn.name, "sqlalchemy_uri": conn.uri, "expose_in_sqllab": true,
	})
	return err
}
