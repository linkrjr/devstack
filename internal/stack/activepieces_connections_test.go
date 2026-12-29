package stack

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func connectionNames(cs []ActivepiecesConnection) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name+"/"+strings.TrimPrefix(c.Piece, "@activepieces/piece-"))
	}
	return out
}

func connectionNamed(t *testing.T, cs []ActivepiecesConnection, name string) ActivepiecesConnection {
	t.Helper()
	for _, c := range cs {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no connection %q in %v", name, connectionNames(cs))
	return ActivepiecesConnection{}
}

func TestActivepiecesConnectionsAreOneForEachRunningServiceOfAC21InCatalogOrderNamedAfterIt(t *testing.T) { // AC21
	cs := healthy("redis", "postgres", "postgres-reader", "mysql", "mysql-reader", "mongodb", "rabbitmq", "kafka", "mailpit", "ollama", "litellm", "n8n", "vault", "activepieces")
	got := connectionNames(ActivepiecesConnections(cs, nil))
	want := []string{
		"postgres/postgres", "postgres (reader)/postgres", "mysql/mysql", "mysql (reader)/mysql", "mongodb/mongodb",
		"rabbitmq/rabbitmq", "mailpit/smtp", "kafka/apache-kafka",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("connections\n got %v\nwant %v", got, want)
	}
}

func TestActivepiecesConnectionsOnlyCoverServicesThatAreRunning(t *testing.T) {
	cs := []Container{{Service: "postgres", State: "running"}, {Service: "mysql", State: "exited"}, {Service: "postgres-reader", State: "exited"}}
	if got := connectionNames(ActivepiecesConnections(cs, nil)); strings.Join(got, ",") != "postgres/postgres" {
		t.Errorf("connections = %v", got)
	}
	if got := ActivepiecesConnections(nil, nil); len(got) != 0 {
		t.Errorf("connections = %v", got)
	}
}

func TestActivepiecesConnectionsUseTheStackNetworkHostnamesPortsAndDefaultCredentials(t *testing.T) { // AC21, AC22
	cs := healthy("postgres", "postgres-reader", "mysql", "mongodb", "rabbitmq", "kafka", "mailpit")
	conns := ActivepiecesConnections(cs, nil)
	for name, want := range map[string]map[string]any{
		"postgres":          {"host": "postgres", "port": 5432, "database": "postgres", "user": "postgres", "password": "postgres", "enable_ssl": false, "reject_unauthorized": false},
		"postgres (reader)": {"host": "postgres-reader", "port": 5432, "database": "postgres", "user": "postgres", "password": "postgres", "enable_ssl": false},
		"mysql":             {"host": "mysql", "port": 3306, "database": "devstack", "user": "root", "password": "mysql"},
		"mongodb":           {"host": "mongodb:27017", "useAtlasUrl": false, "database": "admin", "username": "root", "password": "mongo", "authSource": "admin"},
		"rabbitmq":          {"host": "rabbitmq", "port": 5672, "username": "guest", "password": "guest", "vhost": "/", "useTls": false},
		"kafka":             {"brokers": "kafka:19092", "securityProtocol": "PLAINTEXT", "rejectUnauthorized": true},
		"mailpit":           {"host": "mailpit", "port": 1025, "TLS": false, "email": "", "password": ""},
	} {
		got := connectionNamed(t, conns, name).Props
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s = %#v, want %#v", name, k, got[k], w)
			}
		}
	}
}

func TestActivepiecesConnectionsUseTheConfiguredCredentialsOfTheRunningServices(t *testing.T) {
	settings := map[string]Settings{
		"postgres": {Credentials: map[string]string{"user": "u", "password": "p@ss", "database": "d"}},
		"mysql":    {Credentials: map[string]string{"password": "m", "database": "x"}},
		"mongodb":  {Credentials: map[string]string{"user": "me", "password": "a@b/c"}},
		"rabbitmq": {Credentials: map[string]string{"user": "r", "password": "q"}},
	}
	conns := ActivepiecesConnections(healthy("postgres", "mysql", "mongodb", "rabbitmq"), settings)
	for name, want := range map[string]map[string]any{
		"postgres": {"user": "u", "password": "p@ss", "database": "d"},
		"mysql":    {"user": "root", "password": "m", "database": "x"},
		// The MongoDB piece encodes the password itself, but puts the user in the connection string as it is.
		"mongodb":  {"username": "me", "password": "a@b/c"},
		"rabbitmq": {"username": "r", "password": "q"},
	} {
		got := connectionNamed(t, conns, name).Props
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s = %#v, want %#v", name, k, got[k], w)
			}
		}
	}
}

func TestActivepiecesConnectionsGiveNoConnectionToRedisOllamaOrLiteLLM(t *testing.T) { // AC21
	if got := ActivepiecesConnections(healthy("redis", "ollama", "litellm"), nil); len(got) != 0 {
		t.Errorf("connections = %v", connectionNames(got))
	}
}

func signedInFake(t *testing.T) (*fakeActivepieces, apAPI) {
	t.Helper()
	f, api := newFakeActivepieces(t)
	f.email, f.password = "admin@example.com", "Devstack-admin1"
	return f, api
}

func pgAndRedisConnections() []ActivepiecesConnection {
	return []ActivepiecesConnection{
		{Name: "postgres", Piece: "@activepieces/piece-postgres", Props: map[string]any{"host": "postgres"}},
		{Name: "mailpit", Piece: "@activepieces/piece-smtp", Props: map[string]any{"host": "mailpit"}},
	}
}

func TestAddConnectionsSignsInAddsEachConnectionTheProjectLacksAndPrintsALinePerConnection(t *testing.T) { // AC21, AC24
	f, api := signedInFake(t)
	var out strings.Builder
	if err := api.addConnections(context.Background(), pgAndRedisConnections(), &out); err != nil {
		t.Fatal(err)
	}
	if want := "activepieces: added connection \"postgres\"\nactivepieces: added connection \"mailpit\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if len(f.added) != 2 {
		t.Fatalf("added = %v", f.added)
	}
	pg := f.added[0]
	value, _ := pg["value"].(map[string]any)
	props, _ := value["props"].(map[string]any)
	if pg["displayName"] != "postgres" || pg["pieceName"] != "@activepieces/piece-postgres" || pg["projectId"] != "proj1" || pg["type"] != "CUSTOM_AUTH" ||
		value["type"] != "CUSTOM_AUTH" || props["host"] != "postgres" || pg["externalId"] == "" {
		t.Errorf("posted = %v", pg)
	}
}

func TestAddConnectionsAddsOnlyWhenTheProjectHasNoConnectionOfThatNameAndPiece(t *testing.T) { // AC23
	f, api := signedInFake(t)
	f.has = []map[string]any{
		{"displayName": "postgres", "pieceName": "@activepieces/piece-postgres", "externalId": "mine"},
		// Same name, other piece: it is not the one devstack adds.
		{"displayName": "mailpit", "pieceName": "@activepieces/piece-http", "externalId": "devstack-mailpit"},
		// A connection for a service that is not in the stack any more stays.
		{"displayName": "kafka", "pieceName": "@activepieces/piece-apache-kafka", "externalId": "devstack-kafka"},
	}
	var out strings.Builder
	if err := api.addConnections(context.Background(), pgAndRedisConnections(), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.added) != 1 || f.added[0]["displayName"] != "mailpit" || out.String() != "activepieces: added connection \"mailpit\"\n" {
		t.Fatalf("added = %v, output %q", f.added, out.String())
	}
	// The new connection does not reuse the external id of another one, which would replace it.
	if f.added[0]["externalId"] == "devstack-mailpit" || f.added[0]["externalId"] == "" {
		t.Errorf("external id = %v", f.added[0]["externalId"])
	}
	for _, r := range f.requests {
		if strings.HasPrefix(r, "PATCH") || strings.HasPrefix(r, "PUT") || strings.HasPrefix(r, "DELETE") {
			t.Errorf("request %s edits or deletes", r)
		}
	}
}

func TestAddConnectionsFindsExistingConnectionsOnEveryPage(t *testing.T) {
	f, api := signedInFake(t)
	f.pageSize = 1
	f.has = []map[string]any{
		{"displayName": "other", "pieceName": "@activepieces/piece-http", "externalId": "a"},
		{"displayName": "other2", "pieceName": "@activepieces/piece-http", "externalId": "b"},
		{"displayName": "postgres", "pieceName": "@activepieces/piece-postgres", "externalId": "c"},
	}
	if err := api.addConnections(context.Background(), pgAndRedisConnections()[:1], io.Discard); err != nil || len(f.added) != 0 {
		t.Errorf("err = %v, added = %v", err, f.added)
	}
}

func TestAddConnectionsPrintsNothingAndAddsNothingWhenTheProjectHasThemAll(t *testing.T) { // AC24
	f, api := signedInFake(t)
	f.has = []map[string]any{{"displayName": "postgres", "pieceName": "@activepieces/piece-postgres", "externalId": "x"}}
	var out strings.Builder
	if err := api.addConnections(context.Background(), pgAndRedisConnections()[:1], &out); err != nil || out.String() != "" || len(f.added) != 0 {
		t.Errorf("err=%v output=%q added=%v", err, out.String(), f.added)
	}
}

func TestAddConnectionsDoesNotEvenSignInWithNothingToAdd(t *testing.T) {
	f, api := signedInFake(t)
	if err := api.addConnections(context.Background(), nil, io.Discard); err != nil || len(f.requests) != 0 {
		t.Errorf("err=%v requests=%v", err, f.requests)
	}
}

func TestAddConnectionsFailsNamingTheConnectionAndTheReasonAndStops(t *testing.T) { // AC25
	f, api := signedInFake(t)
	f.failing = "postgres"
	var out strings.Builder
	err := api.addConnections(context.Background(), pgAndRedisConnections(), &out)
	if err == nil || !strings.Contains(err.Error(), `activepieces: cannot add connection "postgres"`) || !strings.Contains(err.Error(), "password authentication failed") {
		t.Fatalf("err = %v", err)
	}
	if out.String() != "" || len(f.added) != 0 {
		t.Errorf("output = %q, added = %v", out.String(), f.added)
	}
}

func TestAddConnectionsFailsNamingTheFirstConnectionWhenTheLoginIsRefused(t *testing.T) {
	_, api := signedInFake(t)
	api.password = "Other-pass1!"
	err := api.addConnections(context.Background(), pgAndRedisConnections(), io.Discard)
	if err == nil || !strings.Contains(err.Error(), `activepieces: cannot add connection "postgres"`) {
		t.Errorf("err = %v", err)
	}
}

func fastPieces(t *testing.T) {
	t.Helper()
	oldDelay, oldWait, oldRetry := pieceRetryDelay, pieceWait, retryDelay
	pieceRetryDelay, pieceWait, retryDelay = time.Millisecond, 200*time.Millisecond, time.Millisecond
	t.Cleanup(func() { pieceRetryDelay, pieceWait, retryDelay = oldDelay, oldWait, oldRetry })
}

func TestAddConnectionsWaitsForAPieceThatIsNotLoadedYet(t *testing.T) { // AC25
	fastPieces(t)
	f, api := signedInFake(t)
	f.unloaded = 20 // more than one request's own retries
	var out strings.Builder
	if err := api.addConnections(context.Background(), pgAndRedisConnections()[:1], &out); err != nil || len(f.added) != 1 {
		t.Fatalf("err = %v, added = %v", err, f.added)
	}
	if !strings.Contains(out.String(), "waiting for Activepieces to load its pieces") || !strings.HasSuffix(out.String(), "activepieces: added connection \"postgres\"\n") {
		t.Errorf("output = %q", out.String())
	}
}

func TestAddConnectionsFailsNamingTheConnectionAndThePieceWhenItNeverLoads(t *testing.T) { // AC25
	fastPieces(t)
	f, api := signedInFake(t)
	f.unloaded = 1 << 20
	err := api.addConnections(context.Background(), pgAndRedisConnections(), io.Discard)
	for _, want := range []string{`activepieces: cannot add connection "postgres"`, "@activepieces/piece-postgres", "internet"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	if len(f.added) != 0 {
		t.Errorf("added = %v", f.added)
	}
}
