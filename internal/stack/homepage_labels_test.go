package stack

import (
	"strings"
	"testing"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
)

// exposedSpec is spec(name) reached through the proxy on proxyPort for project shop.
func exposedSpec(t *testing.T, name string, proxyPort int) config.Resolved {
	t.Helper()
	sp := spec(t, name)
	sp.Expose("shop", proxyPort)
	return sp
}

func homepageLabels(labels map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range labels {
		if strings.HasPrefix(k, "homepage.") {
			out[k] = v
		}
	}
	return out
}

func TestDefinitionLabelsARoutedContainerForTheDashboardWithALinkToItsFirstRoute(t *testing.T) {
	sp := exposedSpec(t, "mailpit", 80)
	got := homepageLabels(definition(t, "p", sp).Services["mailpit"].Labels)
	want := map[string]string{
		"homepage.group":       "shop",
		"homepage.name":        "mailpit",
		"homepage.icon":        sp.Service.Icon,
		"homepage.href":        "http://mailpit.shop.localhost",
		"homepage.description": sp.Service.Description,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("homepage labels = %v, want only %v", got, want)
	}
	if sp.Service.Icon == "" {
		t.Error("mailpit has no icon")
	}
}

func TestDefinitionLinksThroughTheProxyPortWhenItIsNot80(t *testing.T) {
	got := definition(t, "p", exposedSpec(t, "mailpit", 8088)).Services["mailpit"].Labels["homepage.href"]
	if got != "http://mailpit.shop.localhost:8088" {
		t.Errorf("href = %q", got)
	}
}

func TestDefinitionLinksOpenFGAToItsHTTPRouteNotGRPC(t *testing.T) {
	got := definition(t, "p", exposedSpec(t, "openfga", 80)).Services["openfga"].Labels["homepage.href"]
	if got != "http://openfga.shop.localhost" {
		t.Errorf("href = %q, want the HTTP route", got)
	}
}

func TestDefinitionGivesAContainerWithoutRoutesNoLinkAndEndsItsDescriptionWithItsHostEndpoints(t *testing.T) {
	sp := exposedSpec(t, "postgres", 80)
	labels := definition(t, "p", sp).Services["postgres"].Labels
	if href, ok := labels["homepage.href"]; ok {
		t.Errorf("href = %q, want none", href)
	}
	if want := sp.Service.Description + " · 127.0.0.1:5432"; labels["homepage.description"] != want {
		t.Errorf("description = %q, want %q", labels["homepage.description"], want)
	}
}

func TestDefinitionShowsTheOverriddenHostPortInTheDescription(t *testing.T) {
	sp := exposedSpec(t, "redis", 80)
	sp.Values.Port["redis"] = 6380
	got := definition(t, "p", sp).Services["redis"].Labels["homepage.description"]
	if !strings.HasSuffix(got, " · 127.0.0.1:6380") {
		t.Errorf("description = %q, want the overridden host port last", got)
	}
}

func TestDefinitionDoesNotListHostPortsOfARoutedContainerInItsDescription(t *testing.T) {
	sp := exposedSpec(t, "mailpit", 80)
	if got := definition(t, "p", sp).Services["mailpit"].Labels["homepage.description"]; got != sp.Service.Description {
		t.Errorf("description = %q, want the catalog description alone", got)
	}
}

func TestDefinitionNamesEachContainerOfAServiceWithSeveralLongRunningOnes(t *testing.T) {
	f := definition(t, "p", exposedSpec(t, "elk", 80))
	for _, name := range []string{"elasticsearch", "kibana", "logstash"} {
		if got := f.Services[name].Labels["homepage.name"]; got != name {
			t.Errorf("%s: homepage.name = %q", name, got)
		}
		if f.Services[name].Labels["homepage.group"] != "shop" {
			t.Errorf("%s: group = %q", name, f.Services[name].Labels["homepage.group"])
		}
	}
	sp := exposedSpec(t, "postgres", 80)
	sp.Replica = true
	f = definition(t, "p", sp)
	if f.Services["postgres"].Labels["homepage.name"] != "postgres" || f.Services["postgres-reader"].Labels["homepage.name"] != "postgres-reader" {
		t.Errorf("replicated postgres names = %q and %q", f.Services["postgres"].Labels["homepage.name"], f.Services["postgres-reader"].Labels["homepage.name"])
	}
}

func TestDefinitionKeepsTheServiceNameWhenTheOtherContainersAreOneShot(t *testing.T) {
	f := definition(t, "p", exposedSpec(t, "superset", 80))
	if got := f.Services["superset"].Labels["homepage.name"]; got != "superset" {
		t.Errorf("homepage.name = %q", got)
	}
}

func TestDefinitionGivesOneShotContainersNoDashboardEntry(t *testing.T) {
	f := definition(t, "p", exposedSpec(t, "superset", 80))
	init, ok := f.Services["superset-init"]
	if !ok {
		t.Fatal("no superset-init container")
	}
	if got := homepageLabels(init.Labels); len(got) != 0 {
		t.Errorf("superset-init homepage labels = %v, want none", got)
	}
}

func TestDefinitionShowsNoCredentialsOnTheDashboard(t *testing.T) {
	for _, name := range []string{"postgres", "vault", "forgejo", "keycloak", "rabbitmq", "n8n"} {
		sp := exposedSpec(t, name, 80)
		for cred := range sp.Values.Cred {
			sp.Values.Cred[cred] = "S3cret-" + cred + "-value"
		}
		for _, svc := range definition(t, "p", sp).Services {
			for k, v := range homepageLabels(svc.Labels) {
				if strings.Contains(v, "S3cret-") {
					t.Errorf("%s: %s = %q shows a credential", name, k, v)
				}
			}
		}
	}
}

func TestDefinitionFallsBackToAGenericIconForAServiceWithoutOne(t *testing.T) {
	sp := exposedSpec(t, "redis", 80)
	sp.Service.Icon = ""
	got := definition(t, "p", sp).Services["redis"].Labels["homepage.icon"]
	if got != catalog.FallbackIcon {
		t.Errorf("icon = %q, want %q", got, catalog.FallbackIcon)
	}
}

func TestDefinitionLeavesAContainerOffTheDashboardWhenItsProjectHasNoHostnameLabel(t *testing.T) {
	if got := homepageLabels(definition(t, "p", spec(t, "redis")).Services["redis"].Labels); len(got) != 0 {
		t.Errorf("homepage labels = %v, want none without a project label", got)
	}
}
