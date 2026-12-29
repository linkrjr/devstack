package stack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeActivepieces is the part of Activepieces' API devstack uses: sign-up
// (only while it has no user), sign-in and the flags.
type fakeActivepieces struct {
	mu              sync.Mutex
	email, password string // the one user, "" while there is none
	requests        []string
	signedUp        []map[string]any
	// connections: has are the ones the project has, added the ones posted; failing
	// names a connection it refuses and unloaded how many posts answer that the piece
	// is not loaded yet.
	has      []map[string]any
	added    []map[string]any
	failing  string
	unloaded int
	pageSize int
	// flows: the ones the project has, then what was created, imported into
	// (by flow id) and deleted. importFailing names a flow whose import it refuses.
	flows         []map[string]any
	imported      map[string]map[string]any
	deleted       []string
	importFailing string
}

func (f *fakeActivepieces) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	switch r.Method + " " + r.URL.Path {
	case "GET /api/v1/flags":
		_, _ = w.Write([]byte(`{"USER_CREATED":` + map[bool]string{true: "true", false: "false"}[f.email != ""] + `}`))
	case "POST /api/v1/authentication/sign-up":
		if f.email != "" {
			http.Error(w, `{"code":"INVITATION_ONLY_SIGN_UP","params":{"message":"User is not invited to the platform"}}`, http.StatusForbidden)
			return
		}
		f.email, f.password = in["email"].(string), in["password"].(string)
		f.signedUp = append(f.signedUp, in)
		_, _ = w.Write([]byte(`{"token":"t-up","projectId":"proj1"}`))
	case "POST /api/v1/authentication/sign-in":
		if in["email"] != f.email || in["password"] != f.password || f.email == "" {
			http.Error(w, `{"code":"INVALID_CREDENTIALS","params":null}`, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"token":"t-in","projectId":"proj1"}`))
	case "GET /api/v1/app-connections":
		if r.Header.Get("Authorization") != "Bearer t-in" || r.URL.Query().Get("projectId") != "proj1" {
			http.Error(w, `{"code":"INVALID_BEARER_TOKEN","params":null}`, http.StatusUnauthorized)
			return
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
		end := len(f.has)
		if f.pageSize > 0 && start+f.pageSize < end {
			end = start + f.pageSize
		}
		page := map[string]any{"data": f.has[start:end], "next": nil, "previous": nil}
		if end < len(f.has) {
			page["next"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(page)
	case "POST /api/v1/app-connections":
		if r.Header.Get("Authorization") != "Bearer t-in" {
			http.Error(w, `{"code":"INVALID_BEARER_TOKEN","params":null}`, http.StatusUnauthorized)
			return
		}
		if f.unloaded > 0 {
			f.unloaded--
			http.Error(w, `{"code":"ENTITY_NOT_FOUND","params":{"message":"piece_metadata_not_found pieceName=`+fmt.Sprint(in["pieceName"])+`"}}`, http.StatusNotFound)
			return
		}
		if in["displayName"] == f.failing {
			http.Error(w, `{"code":"INVALID_APP_CONNECTION","params":{"error":"password authentication failed"}}`, http.StatusBadRequest)
			return
		}
		f.added = append(f.added, in)
		_, _ = w.Write([]byte(`{"id":"c1"}`))
	default:
		if !f.serveFlows(w, r, in) {
			http.NotFound(w, r)
		}
	}
}

// serveFlows answers the flow endpoints and reports whether the request was one.
func (f *fakeActivepieces) serveFlows(w http.ResponseWriter, r *http.Request, in map[string]any) bool {
	if r.URL.Path != "/api/v1/flows" && !strings.HasPrefix(r.URL.Path, "/api/v1/flows/") {
		return false
	}
	if r.Header.Get("Authorization") != "Bearer t-in" {
		http.Error(w, `{"code":"INVALID_BEARER_TOKEN","params":null}`, http.StatusUnauthorized)
		return true
	}
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/flows"), "/")
	switch {
	case r.Method == http.MethodGet && id == "":
		start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
		end := len(f.flows)
		if f.pageSize > 0 && start+f.pageSize < end {
			end = start + f.pageSize
		}
		page := map[string]any{"data": f.flows[start:end], "next": nil, "previous": nil}
		if end < len(f.flows) {
			page["next"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(page)
	case r.Method == http.MethodPost && id == "":
		n := strconv.Itoa(len(f.flows) + 1)
		f.flows = append(f.flows, map[string]any{"id": "flow" + n, "externalId": "ext" + n, "status": "DISABLED", "version": map[string]any{"displayName": in["displayName"]}})
		_, _ = w.Write([]byte(`{"id":"flow` + n + `","externalId":"ext` + n + `"}`))
	case r.Method == http.MethodPost:
		req, _ := in["request"].(map[string]any)
		if in["type"] != "IMPORT_FLOW" || req["displayName"] == f.importFailing {
			http.Error(w, `{"statusCode":400,"code":"FST_ERR_VALIDATION","error":"Bad Request","message":"body/request/trigger Invalid input"}`, http.StatusBadRequest)
			return true
		}
		if f.imported == nil {
			f.imported = map[string]map[string]any{}
		}
		f.imported[id] = req
		_, _ = w.Write([]byte(`{}`))
	case r.Method == http.MethodDelete:
		f.deleted = append(f.deleted, id)
		for i, fl := range f.flows {
			if fl["id"] == id {
				f.flows = append(f.flows[:i], f.flows[i+1:]...)
				break
			}
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		return false
	}
	return true
}

func newFakeActivepieces(t *testing.T) (*fakeActivepieces, apAPI) {
	t.Helper()
	f := &fakeActivepieces{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, apAPI{base: srv.URL, host: "activepieces.app.localhost", email: "admin@example.com", password: "Devstack-admin1"}
}

func TestEnsureAdminSignsUpTheConfiguredAdminWhenActivepiecesHasNoUser(t *testing.T) { // AC7, AC8
	f, api := newFakeActivepieces(t)
	api.email, api.password = "me@example.com", "Secret-pass1!"
	var out strings.Builder
	ok, err := api.ensureAdmin(context.Background(), &out)
	if err != nil || !ok || out.String() != "" {
		t.Fatalf("ok=%v err=%v output=%q", ok, err, out.String())
	}
	if len(f.signedUp) != 1 {
		t.Fatalf("signed up = %v", f.signedUp)
	}
	su := f.signedUp[0]
	if su["email"] != "me@example.com" || su["password"] != "Secret-pass1!" || su["firstName"] != "Devstack" || su["lastName"] != "Admin" ||
		su["trackEvents"] != false || su["newsLetter"] != false {
		t.Errorf("sign-up body = %v", su)
	}
}

func TestEnsureAdminOnlySignsInWhenActivepiecesHasAUser(t *testing.T) { // AC9
	f, api := newFakeActivepieces(t)
	f.email, f.password = "admin@example.com", "Devstack-admin1"
	var out strings.Builder
	ok, err := api.ensureAdmin(context.Background(), &out)
	if err != nil || !ok || out.String() != "" || len(f.signedUp) != 0 {
		t.Errorf("ok=%v err=%v output=%q signed up=%v", ok, err, out.String(), f.signedUp)
	}
}

func TestEnsureAdminWarnsAndLeavesTheAdminAloneWhenTheLoginNoLongerSignsIn(t *testing.T) { // AC9
	f, api := newFakeActivepieces(t)
	f.email, f.password = "admin@example.com", "Other-pass1!"
	var out strings.Builder
	ok, err := api.ensureAdmin(context.Background(), &out)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	want := "activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset\n"
	if out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if len(f.signedUp) != 0 || f.password != "Other-pass1!" {
		t.Errorf("the admin was changed: %v %q", f.signedUp, f.password)
	}
}

func TestEnsureAdminFailsNamingTheReasonWhenSignUpIsRefused(t *testing.T) {
	_, api := newFakeActivepieces(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/flags" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.Error(w, `{"code":"VALIDATION","params":{"message":"password too weak"}}`, http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)
	api.base = srv.URL
	ok, err := api.ensureAdmin(context.Background(), &strings.Builder{})
	if err == nil || ok || !strings.Contains(err.Error(), "activepieces: cannot create the admin") || !strings.Contains(err.Error(), "password too weak") {
		t.Errorf("ok=%v err=%v", ok, err)
	}
}

func TestActivepiecesAPIRetriesWhileTheProxyHasNotPickedUpTheRoute(t *testing.T) {
	old := retryDelay
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = old })
	f, api := newFakeActivepieces(t)
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tries++; tries <= 2 {
			http.NotFound(w, r)
			return
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	api.base = srv.URL
	if ok, err := api.ensureAdmin(context.Background(), &strings.Builder{}); err != nil || !ok || len(f.signedUp) != 1 {
		t.Errorf("ok=%v err=%v signed up=%v", ok, err, f.signedUp)
	}
}

func TestLoginKeepsTheTokenAndTheProjectOfTheAdmin(t *testing.T) {
	f, api := newFakeActivepieces(t)
	f.email, f.password = "admin@example.com", "Devstack-admin1"
	c, err := api.login(context.Background())
	if err != nil || c.token != "t-in" || c.projectID != "proj1" {
		t.Errorf("client = %+v, err = %v", c, err)
	}
}
