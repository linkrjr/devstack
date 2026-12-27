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
	"strconv"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// N8NCredential is a credential devstack adds to n8n: its name, n8n's
// credential type and the credential's data.
type N8NCredential struct {
	Name, Type string
	Data       map[string]any
}

// N8NCredentials are the credentials n8n should have for the services running
// in cs, in catalog order, a reader after its writer. Hosts and ports are as
// reached on the stack network; credentials are the recorded settings', else
// the catalog's defaults. project is the label in proxy hostnames. hostOllama
// is the port of an Ollama running on the host, or 0.
func N8NCredentials(cs []Container, settings map[string]Settings, project string, hostOllama int) []N8NCredential {
	var out []N8NCredential
	for _, svc := range catalog.All() {
		cred := svc.Defaults().Cred
		for k, v := range settings[svc.Name].Credentials {
			cred[k] = v
		}
		first := svc.Containers[0]
		running := isRunning(cs, first.Name)
		host, port := first.Name, 0
		switch {
		case len(first.Ports) > 0:
			port = first.Ports[0].Container
			if p, ok := svc.InternalPorts[first.Ports[0].Name]; ok {
				port = p
			}
		case len(first.Routes) > 0:
			port = first.Routes[0].Port
		}
		add := func(name, typ string, data map[string]any) { out = append(out, N8NCredential{name, typ, data}) }
		switch svc.Name {
		case "postgres":
			if !running {
				continue
			}
			data := func(host string) map[string]any {
				return map[string]any{
					"host": host, "port": port, "database": cred["database"], "user": cred["user"], "password": cred["password"],
					"ssl": "disable", "allowUnauthorizedCerts": false, "maxConnections": 100,
				}
			}
			add("postgres", "postgres", data(host))
			if svc.Replica != nil && isRunning(cs, svc.Replica.Reader.Name) {
				add("postgres (reader)", "postgres", data(svc.Replica.Reader.Name))
			}
		case "mysql":
			if !running {
				continue
			}
			data := func(host string) map[string]any {
				return map[string]any{
					"host": host, "port": port, "database": cred["database"], "user": cred["user"], "password": cred["password"],
					"ssl": false, "connectTimeout": 10000,
				}
			}
			add("mysql", "mySql", data(host))
			if svc.Replica != nil && isRunning(cs, svc.Replica.Reader.Name) {
				add("mysql (reader)", "mySql", data(svc.Replica.Reader.Name))
			}
		case "mongodb":
			if running {
				// n8n builds mongodb://user:password@host:port itself, without escaping.
				add("mongodb", "mongoDb", map[string]any{
					"configurationType": "values", "host": host, "port": port, "database": "admin",
					"user": userinfoPart(cred["user"], false), "password": userinfoPart(cred["password"], true), "tls": false,
				})
			}
		case "redis":
			if running {
				add("redis", "redis", map[string]any{"host": host, "port": port, "user": "", "password": "", "database": 0, "ssl": false})
			}
		case "rabbitmq":
			if running {
				add("rabbitmq", "rabbitmq", map[string]any{
					"hostname": host, "port": port, "username": cred["user"], "password": cred["password"],
					"vhost": "/", "ssl": false, "passwordless": false,
				})
			}
		case "mailpit":
			if running {
				add("mailpit", "smtp", map[string]any{
					"host": host, "port": port, "user": "", "password": "", "secure": false, "disableStartTls": true,
				})
			}
		case "kafka":
			if running {
				add("kafka", "kafka", map[string]any{
					"brokers": host + ":" + strconv.Itoa(port), "clientId": "n8n", "ssl": false, "authentication": false,
				})
			}
		case "ollama":
			switch {
			case running:
				add("ollama", "ollamaApi", map[string]any{"baseUrl": "http://" + host + ":" + strconv.Itoa(port)})
			case hostOllama > 0:
				add("ollama", "ollamaApi", map[string]any{"baseUrl": "http://host.docker.internal:" + strconv.Itoa(hostOllama)})
			}
		case "litellm":
			if running {
				add("litellm", "openAiApi", map[string]any{
					"apiKey": cred["master_key"], "url": "http://" + catalog.HostName(svc.Containers[0].Routes[0].Sub, project) + "/v1", "header": false,
				})
			}
		}
	}
	return out
}

// userinfoPart is s as it may appear in a URL's user or password.
func userinfoPart(s string, password bool) string {
	if password {
		return strings.TrimPrefix(neturl.UserPassword("x", s).String(), "x:")
	}
	return neturl.User(s).String()
}

// AddN8NCredentials adds to the n8n n8n (exposed, its owner login set) each of
// creds that it has no credential of the same name and type for, printing a line
// per credential added. It never edits or deletes a credential, and stops at the
// first failure, naming the credential.
func (s Stack) AddN8NCredentials(ctx context.Context, n8n config.Resolved, creds []N8NCredential, progress io.Writer) error {
	api, err := newN8NAPI(n8n)
	if err != nil {
		return err
	}
	return api.addCredentials(ctx, creds, progress)
}

// n8nAPI is the REST API of one n8n, dialled at base with host as the Host
// header (see ollamaAPI), logged in as the owner.
type n8nAPI struct{ base, host, email, password string }

func newN8NAPI(n8n config.Resolved) (n8nAPI, error) {
	base, host, err := proxyEndpoint(n8n.Values.URL["ui"])
	if err != nil {
		return n8nAPI{}, fmt.Errorf("n8n: cannot find its URL in %q", n8n.Values.URL["ui"])
	}
	return n8nAPI{base: base, host: host, email: n8n.Values.Cred["email"], password: n8n.Values.Cred["password"]}, nil
}

// addCredentials is AddN8NCredentials once the endpoint is known.
func (a n8nAPI) addCredentials(ctx context.Context, creds []N8NCredential, progress io.Writer) error {
	if len(creds) == 0 {
		return nil
	}
	fail := func(name string, err error) error {
		return fmt.Errorf("n8n: cannot add credential %q: %w", name, err)
	}
	c, err := a.login(ctx)
	if err != nil {
		return fail(creds[0].Name, err)
	}
	has, err := c.credentials(ctx)
	if err != nil {
		return fail(creds[0].Name, err)
	}
	for _, cred := range creds {
		if has[cred.Name+"\x00"+cred.Type] {
			continue
		}
		body := map[string]any{"name": cred.Name, "type": cred.Type, "data": cred.Data}
		if _, _, err := c.do(ctx, http.MethodPost, "/rest/credentials", body); err != nil {
			return fail(cred.Name, err)
		}
		fmt.Fprintf(progress, "n8n: added credential %q\n", cred.Name)
	}
	return nil
}

// n8nClient is a logged-in session: its cookie.
type n8nClient struct {
	n8nAPI
	http *http.Client
}

// login logs in as the owner. The proxy answers 404 or 5xx until it has picked
// up n8n's route, so those are retried briefly.
func (a n8nAPI) login(ctx context.Context) (*n8nClient, error) {
	jar, _ := cookiejar.New(nil)
	c := &n8nClient{a, &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	body := map[string]any{"emailOrLdapLoginId": a.email, "password": a.password}
	if _, status, err := c.do(ctx, http.MethodPost, "/rest/login", body); err != nil {
		if status == http.StatusUnauthorized {
			return nil, fmt.Errorf("the owner login %s was refused: n8n was started with other credentials than devstack.yaml has: run `devstack down` and `devstack up`: %w", a.email, err)
		}
		return nil, err
	}
	return c, nil
}

// credentials are the name and type of every credential n8n has, as "name\x00type".
func (c *n8nClient) credentials(ctx context.Context) (map[string]bool, error) {
	body, _, err := c.do(ctx, http.MethodGet, "/rest/credentials", nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct{ Name, Type string }
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("cannot read the credential list: %w", err)
	}
	has := map[string]bool{}
	for _, cr := range list.Data {
		has[cr.Name+"\x00"+cr.Type] = true
	}
	return has, nil
}

// rateLimitDelay is how long to wait before asking again after n8n answered 429:
// it allows 5 logins per owner per minute, so a few runs of `devstack up` in a
// row make it refuse until the minute is over.
var rateLimitDelay = 5 * time.Second

// do sends a JSON request and returns the body of a 2xx answer; anything else
// is an error carrying n8n's message. The proxy answers 404 or 5xx until it has
// picked up n8n's route, so those are retried briefly, and n8n's 429 is waited
// out.
func (c *n8nClient) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	var out []byte
	var status int
	var err error
	for attempt := 0; ; attempt++ {
		out, status, err = c.once(ctx, method, path, payload)
		limited := status == http.StatusTooManyRequests
		if err == nil || attempt == 15 || (!limited && status != http.StatusNotFound && status < 500 && status != 0) {
			return out, status, err
		}
		delay := retryDelay
		if limited {
			delay = rateLimitDelay
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (c *n8nClient) once(ctx context.Context, method, path string, payload []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Host = c.host
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return b, resp.StatusCode, fmt.Errorf("%s %s answered %s: %s", method, path, resp.Status, n8nMessage(b))
	}
	return b, resp.StatusCode, nil
}

// n8nMessage is the reason in an error answer: its message, else the body.
func n8nMessage(body []byte) string {
	var e struct{ Message string }
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return e.Message
	}
	return strings.TrimSpace(string(body))
}
