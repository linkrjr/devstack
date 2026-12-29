package stack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// ActivepiecesConnection is a connection devstack adds to Activepieces: its
// name, the piece it is for and the piece's auth properties.
type ActivepiecesConnection struct {
	Name, Piece string
	Props       map[string]any
}

// ActivepiecesConnections are the connections Activepieces should have for the
// services running in cs, in catalog order, a reader after its writer. Hosts and
// ports are as reached on the stack network; credentials are the recorded
// settings', else the catalog's defaults. Only the services whose pieces
// Activepieces has get one: postgres, mysql, mongodb, rabbitmq, mailpit (its SMTP
// piece) and kafka.
func ActivepiecesConnections(cs []Container, settings map[string]Settings) []ActivepiecesConnection {
	var out []ActivepiecesConnection
	for _, svc := range catalog.All() {
		cred, host, port, running := serviceEndpoint(svc, cs, settings)
		if !running {
			continue
		}
		add := func(name, piece string, props map[string]any) {
			out = append(out, ActivepiecesConnection{name, "@activepieces/piece-" + piece, props})
		}
		hostPort := host + ":" + strconv.Itoa(port)
		switch svc.Name {
		case "postgres":
			props := func(host string) map[string]any {
				return map[string]any{
					"host": host, "port": port, "database": cred["database"], "user": cred["user"], "password": cred["password"],
					"enable_ssl": false, "reject_unauthorized": false, "certificate": "",
				}
			}
			add("postgres", "postgres", props(host))
			if svc.Replica != nil && isRunning(cs, svc.Replica.Reader.Name) {
				add("postgres (reader)", "postgres", props(svc.Replica.Reader.Name))
			}
		case "mysql":
			props := func(host string) map[string]any {
				return map[string]any{"host": host, "port": port, "database": cred["database"], "user": cred["user"], "password": cred["password"]}
			}
			add("mysql", "mysql", props(host))
			if svc.Replica != nil && isRunning(cs, svc.Replica.Reader.Name) {
				add("mysql (reader)", "mysql", props(svc.Replica.Reader.Name))
			}
		case "mongodb":
			// The piece encodes the password itself, but puts the user in the connection string as it is.
			add("mongodb", "mongodb", map[string]any{
				"host": hostPort, "useAtlasUrl": false, "database": "admin", "authSource": "admin",
				"username": userinfoPart(cred["user"], false), "password": cred["password"],
			})
		case "rabbitmq":
			add("rabbitmq", "rabbitmq", map[string]any{
				"host": host, "port": port, "username": cred["user"], "password": cred["password"], "vhost": "/", "useTls": false,
			})
		case "mailpit":
			add("mailpit", "smtp", map[string]any{"host": host, "port": port, "TLS": false, "email": "", "password": ""})
		case "kafka":
			add("kafka", "apache-kafka", map[string]any{"brokers": hostPort, "securityProtocol": "PLAINTEXT", "rejectUnauthorized": true})
		}
	}
	return out
}

// AddActivepiecesConnections adds to the Activepieces ap (exposed, its admin
// login set) each of conns that the admin's project has no connection of the same
// name and piece for, printing a line per connection added. It never edits or
// deletes a connection, and stops at the first failure, naming the connection.
func (s Stack) AddActivepiecesConnections(ctx context.Context, ap config.Resolved, conns []ActivepiecesConnection, progress io.Writer) error {
	api, err := newActivepiecesAPI(ap)
	if err != nil {
		return err
	}
	return api.addConnections(ctx, conns, progress)
}

// pieceWait is how long to wait for a piece Activepieces has not loaded yet: it
// downloads them on its first start, which takes minutes. pieceRetryDelay is how
// long to wait between asks.
var (
	pieceWait       = 4 * time.Minute
	pieceRetryDelay = 5 * time.Second
)

// addConnections is AddActivepiecesConnections once the endpoint is known.
func (a apAPI) addConnections(ctx context.Context, conns []ActivepiecesConnection, progress io.Writer) error {
	if len(conns) == 0 {
		return nil
	}
	fail := func(name string, err error) error {
		return fmt.Errorf("activepieces: cannot add connection %q: %w", name, err)
	}
	c, err := a.login(ctx)
	if err != nil {
		return fail(conns[0].Name, err)
	}
	has, externalIDs, err := c.connections(ctx)
	if err != nil {
		return fail(conns[0].Name, err)
	}
	for _, conn := range conns {
		if has[conn.Name+"\x00"+conn.Piece] {
			continue
		}
		if err := c.addConnection(ctx, conn, newExternalID(conn.Name, externalIDs), progress); err != nil {
			return fail(conn.Name, err)
		}
		fmt.Fprintf(progress, "activepieces: added connection %q\n", conn.Name)
	}
	return nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// newExternalID is an external id for a connection named name that no connection
// of the project has, since adding one with an id in use would replace that
// connection. It is recorded in used.
func newExternalID(name string, used map[string]bool) string {
	base := "devstack-" + strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	id := base
	for n := 2; used[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	used[id] = true
	return id
}

// connectionPage is how many connections are asked for at a time.
const connectionPage = 100

// connections are the name and piece of every connection of the admin's project,
// as "name\x00piece", and the external ids they use.
func (c *apClient) connections(ctx context.Context) (has, externalIDs map[string]bool, err error) {
	has, externalIDs = map[string]bool{}, map[string]bool{}
	cursor := ""
	for {
		path := "/api/v1/app-connections?projectId=" + url.QueryEscape(c.projectID) + "&limit=" + strconv.Itoa(connectionPage)
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		body, _, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, nil, err
		}
		var page struct {
			Data []struct{ DisplayName, PieceName, ExternalID string }
			Next *string
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, nil, fmt.Errorf("cannot read the connection list: %w", err)
		}
		for _, conn := range page.Data {
			has[conn.DisplayName+"\x00"+conn.PieceName] = true
			externalIDs[conn.ExternalID] = true
		}
		if page.Next == nil || *page.Next == "" || len(page.Data) == 0 {
			return has, externalIDs, nil
		}
		cursor = *page.Next
	}
}

// addConnection posts one connection. Activepieces checks it by connecting to the
// service, and answers 404 while the piece is not loaded, which is waited for.
func (c *apClient) addConnection(ctx context.Context, conn ActivepiecesConnection, externalID string, progress io.Writer) error {
	body := map[string]any{
		"externalId": externalID, "displayName": conn.Name, "pieceName": conn.Piece, "projectId": c.projectID,
		"type":  "CUSTOM_AUTH",
		"value": map[string]any{"type": "CUSTOM_AUTH", "props": conn.Props},
	}
	deadline := time.Now().Add(pieceWait)
	announced := false
	for {
		_, status, err := c.do(ctx, http.MethodPost, "/api/v1/app-connections", body)
		if err == nil {
			return nil
		}
		if status != http.StatusNotFound || !strings.Contains(err.Error(), "piece_metadata_not_found") {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("its piece %s is not loaded: Activepieces downloads its pieces from the internet, so it must be reachable: %w", conn.Piece, err)
		}
		if !announced {
			fmt.Fprintln(progress, "activepieces: waiting for Activepieces to load its pieces")
			announced = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pieceRetryDelay):
		}
	}
}
