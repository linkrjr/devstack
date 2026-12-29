//go:build integration

package stack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// apRequest sends a JSON request to the Activepieces of project through the
// proxy on port 80, with token as the bearer when it is not empty, and returns
// the status and body. The proxy may have been recreated a moment ago and not
// know the route yet, so 404 and 5xx are retried briefly.
func apRequest(t *testing.T, project, method, path, token, body string) (int, []byte) {
	t.Helper()
	var err error
	for i := 0; i < 30; i++ {
		var resp *http.Response
		req, _ := http.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.Host = "activepieces." + project + ".localhost"
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err = (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound && resp.StatusCode < 500 {
				return resp.StatusCode, b
			}
			err = nil
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("%s %s: %v", method, path, err)
	return 0, nil
}

func apFlag(t *testing.T, project, name string) any {
	t.Helper()
	_, b := apRequest(t, project, http.MethodGet, "/api/v1/flags", "", "")
	var flags map[string]any
	if err := json.Unmarshal(b, &flags); err != nil {
		t.Fatalf("flags: %v\n%s", err, b)
	}
	return flags[name]
}

func TestActivepiecesKeepsItsUsersAndSessionsAcrossDownAndUpAndLosesThemWithVolumes(t *testing.T) { // AC2, AC3, AC11, AC12
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := func() []config.Resolved { return exposed(project, spec(t, "activepieces")) }
	upProject(t, s, specs()...)

	if got := apFlag(t, project, "PUBLIC_URL"); got != "http://activepieces."+project+".localhost/" {
		t.Errorf("PUBLIC_URL = %v", got)
	}
	if got := apFlag(t, project, "USER_CREATED"); got == true {
		t.Errorf("USER_CREATED on a fresh volume = %v (want it absent or false)", got)
	}
	code, b := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-up", "",
		`{"email":"admin@example.com","password":"Devstack-admin1","firstName":"Devstack","lastName":"Admin","trackEvents":false,"newsLetter":false}`)
	if code != http.StatusOK {
		t.Fatalf("sign-up answered %d: %s", code, b)
	}
	var user struct{ Token string }
	if err := json.Unmarshal(b, &user); err != nil || user.Token == "" {
		t.Fatalf("sign-up body: %v\n%s", err, b)
	}

	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if got := apFlag(t, project, "USER_CREATED"); got != true {
		t.Errorf("USER_CREATED after down and up = %v", got)
	}
	// The session of before still works: the JWT secret is fixed.
	if code, b := apRequest(t, project, http.MethodGet, "/api/v1/projects", user.Token, ""); code != http.StatusOK {
		t.Errorf("old token answered %d: %s", code, b)
	}

	if err := s.Down(ctx, true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if got := apFlag(t, project, "USER_CREATED"); got == true {
		t.Errorf("USER_CREATED after down --volumes and up = %v", got)
	}
}

func TestActivepiecesAdminIsSignedUpOnceAndAChangedLoginIsOnlyWarnedAbout(t *testing.T) { // AC7, AC8, AC9
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-admin"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ap := exposed(project, spec(t, "activepieces"))[0]
	ap.Values.Cred["email"], ap.Values.Cred["password"] = "me@example.com", "Secret-pass1!"
	upProject(t, s, ap)

	var out strings.Builder
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || !ok || out.String() != "" {
		t.Fatalf("ok=%v err=%v output=%q", ok, err, out.String())
	}
	signIn := func(email, password string) int {
		code, _ := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-in", "", `{"email":"`+email+`","password":"`+password+`"}`)
		return code
	}
	if got := signIn("me@example.com", "Secret-pass1!"); got != http.StatusOK {
		t.Errorf("the configured login answered %d", got)
	}
	if got := signIn("admin@example.com", "Devstack-admin1"); got == http.StatusOK {
		t.Error("the default login signs in")
	}
	// A second run signs in only; a changed password is warned about and nothing is changed.
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || !ok || out.String() != "" {
		t.Errorf("second run: ok=%v err=%v output=%q", ok, err, out.String())
	}
	ap.Values.Cred["password"] = "Other-pass2!"
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || ok || !strings.Contains(out.String(), "applies only to a new data volume") {
		t.Errorf("changed login: ok=%v err=%v output=%q", ok, err, out.String())
	}
	if got := signIn("me@example.com", "Secret-pass1!"); got != http.StatusOK {
		t.Errorf("the original login answered %d after the warning", got)
	}
}
