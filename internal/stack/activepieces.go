package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// EnsureActivepiecesAdmin makes sure the Activepieces ap (exposed, its admin
// login set) has its admin: it signs the admin up when Activepieces has no user
// yet, and otherwise only checks that the login signs in. It reports whether
// the login signs in. When it does not (the credentials changed after the first
// start, which Activepieces cannot re-apply), it prints why and leaves the
// admin alone.
func (s Stack) EnsureActivepiecesAdmin(ctx context.Context, ap config.Resolved, progress io.Writer) (bool, error) {
	api, err := newActivepiecesAPI(ap)
	if err != nil {
		return false, err
	}
	return api.ensureAdmin(ctx, progress)
}

// apAPI is the REST API of one Activepieces, dialled at base with host
// as the Host header (see ollamaAPI), with the admin's login.
type apAPI struct{ base, host, email, password string }

func newActivepiecesAPI(ap config.Resolved) (apAPI, error) {
	base, host, err := proxyEndpoint(ap.Values.URL["ui"])
	if err != nil {
		return apAPI{}, fmt.Errorf("activepieces: cannot find its URL in %q", ap.Values.URL["ui"])
	}
	return apAPI{base: base, host: host, email: ap.Values.Cred["email"], password: ap.Values.Cred["password"]}, nil
}

// apClient is a signed-in session: the admin's token and the id of the admin's
// project.
type apClient struct {
	apAPI
	http      *http.Client
	token     string
	projectID string
}

// errLoginRefused is a sign-in Activepieces answered 401 to.
var errLoginRefused = errors.New("the admin login was refused")

// loginWarning is what up prints when the admin login no longer signs in.
const loginWarning = "activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset"

func (a apAPI) newClient() *apClient {
	return &apClient{apAPI: a, http: &http.Client{Timeout: 60 * time.Second}}
}

// ensureAdmin is EnsureActivepiecesAdmin once the endpoint is known.
func (a apAPI) ensureAdmin(ctx context.Context, progress io.Writer) (bool, error) {
	c := a.newClient()
	body, _, err := c.do(ctx, http.MethodGet, "/api/v1/flags", nil)
	if err != nil {
		return false, fmt.Errorf("activepieces: cannot check for its admin: %w", err)
	}
	var flags struct {
		UserCreated bool `json:"USER_CREATED"`
	}
	if err := json.Unmarshal(body, &flags); err != nil {
		return false, fmt.Errorf("activepieces: cannot read its flags: %w", err)
	}
	if !flags.UserCreated {
		signUp := map[string]any{
			"email": a.email, "password": a.password, "firstName": "Devstack", "lastName": "Admin",
			"trackEvents": false, "newsLetter": false,
		}
		if _, _, err := c.do(ctx, http.MethodPost, "/api/v1/authentication/sign-up", signUp); err != nil {
			return false, fmt.Errorf("activepieces: cannot create the admin: %w", err)
		}
		return true, nil
	}
	if _, err := a.login(ctx); err != nil {
		if errors.Is(err, errLoginRefused) {
			fmt.Fprintln(progress, loginWarning)
			return false, nil
		}
		return false, fmt.Errorf("activepieces: cannot sign in: %w", err)
	}
	return true, nil
}

// login signs in as the admin. A refused login is errLoginRefused.
func (a apAPI) login(ctx context.Context) (*apClient, error) {
	c := a.newClient()
	body, status, err := c.do(ctx, http.MethodPost, "/api/v1/authentication/sign-in", map[string]any{"email": a.email, "password": a.password})
	if err != nil {
		if status == http.StatusUnauthorized {
			return nil, fmt.Errorf("%w: %w", errLoginRefused, err)
		}
		return nil, err
	}
	var user struct {
		Token     string `json:"token"`
		ProjectID string `json:"projectId"`
	}
	if err := json.Unmarshal(body, &user); err != nil || user.Token == "" || user.ProjectID == "" {
		return nil, errors.New("sign-in answered without a token and a project")
	}
	c.token, c.projectID = user.Token, user.ProjectID
	return c, nil
}

// do sends a JSON request, signed in once there is a token, and returns the body
// of a 2xx answer; anything else is an error carrying Activepieces' message (see
// jsonRequest).
func (c *apClient) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	return jsonRequest(ctx, c.http, c.base, c.host, c.token, method, path, body, activepiecesMessage)
}

// activepiecesMessage is the reason in an error answer: its code and message,
// else the body.
func activepiecesMessage(body []byte) string {
	var e struct {
		Code    string
		Message string
		Params  map[string]any
	}
	if json.Unmarshal(body, &e) == nil && e.Code != "" {
		for _, k := range []string{"message", "error"} {
			if s, ok := e.Params[k].(string); ok && s != "" {
				return e.Code + ": " + s
			}
		}
		if e.Message != "" { // the web framework's own errors, such as a body that fails validation
			return e.Code + ": " + e.Message
		}
		return e.Code
	}
	return strings.TrimSpace(string(body))
}
