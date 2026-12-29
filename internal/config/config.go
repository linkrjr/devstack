// Package config loads the optional per-project devstack.yaml and resolves
// which services to start and with what effective settings.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/mail"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// FileName is the project config file, looked up in the project root.
const FileName = "devstack.yaml"

// File is the parsed project config. A service listed without overrides
// is an empty Override.
type File struct {
	Services map[string]Override `yaml:"services"`
	path     string
}

// Override replaces catalog defaults for one service. Ports and
// Credentials are keyed by the catalog's port and credential names.
type Override struct {
	Version     *string           `yaml:"version"`
	Ports       map[string]int    `yaml:"ports"`
	Credentials map[string]string `yaml:"credentials"`
	// Replica asks for a writer plus a read-only reader; only services
	// with catalog.Service.Replica support it. Kept as a node so an
	// explicit `replica:` (null) is told apart from no key (zero node).
	Replica yaml.Node `yaml:"replica"`
	// Host runs the service on the host instead of in a container; only
	// services with catalog.Service.Host support it. A node for the same
	// reason as Replica.
	Host yaml.Node `yaml:"host"`
	// Models is kept as a node so an explicit `models:` (null) or `[]` is
	// told apart from no key (zero node); see models.
	Models yaml.Node `yaml:"models"`
	// Cloud, MultiRegion and Regions configure floci (see catalog.Floci).
	Cloud       *string   `yaml:"cloud"`
	MultiRegion yaml.Node `yaml:"multi_region"`
	Regions     []string  `yaml:"regions"`
	// Database picks one of catalog.Service.Databases by name.
	Database *string `yaml:"database"`
	// ModelList is litellm's cloud models, kept as a node so that an
	// explicit null or empty list is told apart from no key; see modelList.
	ModelList yaml.Node `yaml:"model_list"`
	// Cache caches the service's responses in another service; only services
	// with catalog.Service.Cache support it. A node for the same reason as Replica.
	Cache yaml.Node `yaml:"cache"`
	// Queue runs the service with workers, Workers sets how many; only services
	// with catalog.Service.Queue support them. Nodes for the same reason as Replica.
	Queue   yaml.Node `yaml:"queue"`
	Workers yaml.Node `yaml:"workers"`
	// Workflows is n8n's folder of workflow files, relative to the project folder.
	Workflows *string `yaml:"workflows"`
	// Flows is Activepieces' folder of flow files, relative to the project folder.
	Flows *string `yaml:"flows"`
}

// models returns the configured model names and whether the key was written.
func (o Override) models() (names []string, set bool, err error) {
	if o.Models.Kind == 0 {
		return nil, false, nil
	}
	if o.Models.Tag == "!!null" {
		return nil, true, nil
	}
	err = o.Models.Decode(&names)
	return names, true, err
}

// replica returns the configured value and whether the key was written; a
// null value counts as written and off.
func (o Override) replica() (on, set bool, err error) { return boolValue(o.Replica) }

// host is replica for the host key.
func (o Override) host() (on, set bool, err error) { return boolValue(o.Host) }

// cache is replica for the cache key.
func (o Override) cache() (on, set bool, err error) { return boolValue(o.Cache) }

// queue is replica for the queue key.
func (o Override) queue() (on, set bool, err error) { return boolValue(o.Queue) }

// workers returns the configured number of workers and whether the key was
// written; anything but a whole number from 1 to max is an error.
func (o Override) workers(limit int) (n int, set bool, err error) {
	if o.Workers.Kind == 0 {
		return 0, false, nil
	}
	if o.Workers.Tag != "!!int" || o.Workers.Decode(&n) != nil || n < 1 || n > limit {
		return 0, true, fmt.Errorf("workers must be a whole number from 1 to %d", limit)
	}
	return n, true, nil
}

// multiRegion is replica for the multi_region key.
func (o Override) multiRegion() (on, set bool, err error) { return boolValue(o.MultiRegion) }

// cloud is the configured cloud, or the default.
func (o Override) cloud() string {
	if o.Cloud == nil {
		return catalog.CloudNames()[0]
	}
	return *o.Cloud
}

func boolValue(n yaml.Node) (on, set bool, err error) {
	if n.Kind == 0 {
		return false, false, nil
	}
	if n.Tag == "!!null" {
		return false, true, nil
	}
	err = n.Decode(&on)
	return on, true, err
}

// Resolved is a selected service with its effective settings: feed Values
// to catalog.Render and Version to Container.Ref.
type Resolved struct {
	Service catalog.Service
	Version string
	Values  catalog.Values
	// Ollama is, for litellm, the Ollama that is already running in the
	// project when none is among the services being started; litellm routes to
	// it as if it were. Callers that start services set it.
	Ollama *Resolved
	// ModelList is litellm's cloud models from devstack.yaml.
	ModelList []ModelEntry
	// Cache caches the service's responses (see catalog.Service.Cache). Unlike
	// Replica, Resolve sets it from the config file for names given in args too.
	Cache bool
	// Traces sends the service's traces to another service (see
	// catalog.Service.Traces). Not a config key: it follows from that service
	// being in the stack. Callers that start services set it; the stack also
	// sets it when that service is among those it starts.
	Traces bool
	// Replica runs the service as writer and reader (see catalog.Service.Replica).
	// Resolve sets it only for services selected by the config file, never for
	// names given in args; callers that ask the user may set it.
	Replica bool
	// Host runs the service on the host, with no container (see catalog.Service.Host).
	// Like Replica, Resolve sets it only for services selected by the config file.
	Host bool
	// Regions are floci's configured first and second region; only the
	// first runs unless MultiRegion. Like Replica, Resolve sets MultiRegion
	// only for services selected by the config file. Service is built from
	// them (see catalog.Floci).
	Regions     []string
	MultiRegion bool
	// Database names the catalog.Service.Databases entry the service keeps
	// its data in; empty is the default. Like Replica, Resolve sets it only
	// for services selected by the config file.
	Database string
	// Queue runs the service with Workers workers (see catalog.Service.Queue).
	// Like Database, Resolve sets them only for services selected by the config
	// file: queue mode needs the database the file names.
	Queue   bool
	Workers int
	// Mail sends the service's email to another service (see
	// catalog.Service.Mail). Not a config key: it follows from that service
	// being in the stack. Callers that start services set it; the stack also
	// sets it when that service is among those it starts.
	Mail bool
	// Workflows is the absolute path of the folder of workflow files to import
	// (n8n); empty for none. Unlike Database, Resolve sets it for names given
	// in args too: it is not a startup choice.
	Workflows string
	// WorkflowsFolder is that folder as devstack.yaml writes it.
	WorkflowsFolder string
}

// SetFloci rebuilds a floci selection for cloud and regions (nil means the
// cloud's defaults), with ports and credentials back at the defaults.
func (r *Resolved) SetFloci(cloud string, regions []string, multi bool) {
	c, _ := catalog.CloudByName(cloud)
	if regions == nil {
		regions = c.Regions[:]
	}
	r.Service = catalog.Floci(cloud, regions, multi)
	r.Version, r.Values = r.Service.Version, r.Service.Defaults()
	r.Regions, r.MultiRegion = regions, multi
}

// Expose fills in the hostnames the shared proxy serves this selection's
// routes at, for project (see ProxyLabel) on proxyPort.
func (r *Resolved) Expose(project string, proxyPort int) {
	r.Values.Expose(r.Service.Routes(), project, proxyPort)
}

// Containers are the containers this selection runs: none on the host.
// With a database choice, the first container gets the database's env and
// waits for its setup containers, which follow it.
func (r Resolved) Containers() []catalog.Container {
	if r.Host {
		return nil
	}
	cs := r.Service.Active(r.Replica)
	db := r.DatabaseService()
	queue := r.Service.Queue
	if !r.Queue || queue == nil {
		queue = nil
	}
	mail := r.Mail && r.Service.Mail != nil
	if len(db.Env) == 0 && len(db.Setup) == 0 && queue == nil && !mail {
		return cs
	}
	first := cs[0]
	first.Env = append(slices.Clone(first.Env), db.Env...)
	if mail {
		first.Env = append(first.Env, r.Service.Mail.Env...)
	}
	first.DependsOn = slices.Clone(first.DependsOn)
	for _, c := range db.Setup {
		first.DependsOn = append(first.DependsOn, c.Name)
	}
	out := append([]catalog.Container{first}, cs[1:]...)
	if queue != nil {
		out[0].Env = append(out[0].Env, append(slices.Clone(queue.Env), queue.MainEnv...)...)
		// Workers share the database and the queue, and wait for the first container.
		for i := 1; i <= r.Workers; i++ {
			w := queue.Worker
			w.Name = queue.WorkerName(i)
			w.Env = slices.Concat(w.Env, db.Env, queue.Env)
			out = append(out, w)
		}
	}
	return append(out, db.Setup...)
}

// DatabaseService is the chosen entry of Service.Databases (zero when the
// service has no choice).
func (r Resolved) DatabaseService() catalog.Database {
	db, _ := r.Service.Database(r.Database)
	return db
}

// Connection are the connection details this selection shows.
func (r Resolved) Connection() []catalog.Detail {
	if r.Host {
		return r.Service.Host.Connection
	}
	details := append(slices.Clone(r.Service.ConnectionDetails(r.Replica)), r.DatabaseService().Connection...)
	if r.Queue && r.Service.Queue != nil {
		details = append(details, catalog.Detail{Label: "Mode", Template: fmt.Sprintf("queue mode, %d worker(s)", r.Workers)})
	}
	if r.Mail && r.Service.Mail != nil {
		details = append(details, r.Service.Mail.Connection...)
	}
	if r.Cache && r.Service.Cache != nil {
		details = append(details, r.Service.Cache.Connection...)
	}
	if r.Traces && r.Service.Traces != nil {
		details = append(details, r.Service.Traces.Connection...)
	}
	return details
}

// Env are the env vars this selection prints.
func (r Resolved) Env() []catalog.EnvVar {
	if r.Host {
		return r.Service.Host.Env
	}
	return r.Service.EnvVars(r.Replica)
}

// Load reads FileName from dir. It returns nil, nil when there is no file.
func Load(dir string) (*File, error) {
	path := filepath.Join(dir, FileName)
	fh, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer fh.Close()

	f := &File{path: path}
	dec := yaml.NewDecoder(fh)
	dec.KnownFields(true)
	if err := dec.Decode(f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("invalid %s: %w", path, err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("invalid %s: only one YAML document is allowed", path)
	}
	return f, nil
}

// Resolve returns the services to start, in catalog order. Names given in
// args win over the config file's services; with neither it returns nil so
// the caller can fall back to the interactive checklist. The config file is
// validated even when args override its service list.
func Resolve(args []string, f *File) ([]Resolved, error) {
	var overrides map[string]Override
	if f != nil {
		overrides = f.Services
		if err := f.validate(); err != nil {
			return nil, err
		}
	}

	names := args
	fromFile := len(args) == 0
	if fromFile {
		for n := range overrides {
			names = append(names, n)
		}
	}
	if err := checkKnown(names); err != nil {
		return nil, err
	}

	var out []Resolved
	for _, s := range catalog.All() {
		if !slices.Contains(names, s.Name) {
			continue
		}
		o := overrides[s.Name]
		r := Resolved{Service: s, Version: s.Version, Values: s.Defaults()}
		if s.Cloud != "" {
			multi, _, _ := o.multiRegion() // validated above
			r.SetFloci(o.cloud(), o.Regions, fromFile && multi)
		}
		if o.Version != nil {
			r.Version = *o.Version
		}
		for k, v := range o.Ports {
			r.Values.Port[k] = v
		}
		for k, v := range o.Credentials {
			r.Values.Cred[k] = v
		}
		on, _, _ := o.replica() // validated above
		r.Replica = fromFile && on
		on, _, _ = o.host() // validated above
		r.Host = fromFile && on
		if names, set, _ := o.models(); set {
			r.Values.Models = unique(names)
		}
		if o.Database != nil && fromFile {
			r.Database = *o.Database
		}
		if on, _, _ := o.queue(); on && fromFile && s.Queue != nil { // validated above
			r.Queue, r.Workers = true, 1
			if n, set, _ := o.workers(s.Queue.MaxWorkers); set {
				r.Workers = n
			}
		}
		if o.Workflows != nil && f != nil {
			r.Workflows, r.WorkflowsFolder = workflowsDir(filepath.Dir(f.path), *o.Workflows), *o.Workflows
		}
		if o.Flows != nil && f != nil {
			r.Workflows, r.WorkflowsFolder = workflowsDir(filepath.Dir(f.path), *o.Flows), *o.Flows
		}
		r.ModelList, _ = o.modelList(s.Name) // validated above
		r.Cache, _, _ = o.cache()            // validated above
		out = append(out, r)
	}
	if err := checkModelLists(out); err != nil {
		return nil, err
	}
	return AddDatabases(out, f), nil
}

// AddDatabases adds, in catalog order, each database service that a service
// of rs keeps its data in but rs does not select. It runs single node with
// the config file's other overrides.
func AddDatabases(rs []Resolved, f *File) []Resolved {
	var missing []string
	for _, r := range rs {
		db := r.DatabaseService().Service
		if db != "" && !slices.ContainsFunc(rs, func(o Resolved) bool { return o.Service.Name == db }) && !slices.Contains(missing, db) {
			missing = append(missing, db)
		}
	}
	if len(missing) == 0 {
		return rs
	}
	added, _ := Resolve(missing, f) // f was validated, and database services keep no data elsewhere
	var out []Resolved
	for _, s := range catalog.All() {
		for _, r := range append(rs, added...) {
			if r.Service.Name == s.Name {
				out = append(out, r)
			}
		}
	}
	return out
}

func checkKnown(names []string) error {
	var unknown, valid []string
	known := map[string]bool{}
	for _, s := range catalog.All() {
		known[s.Name] = true
		valid = append(valid, s.Name)
	}
	for _, n := range names {
		if !known[n] && !slices.Contains(unknown, n) {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return fmt.Errorf("unknown service(s): %s (valid: %s)", strings.Join(unknown, ", "), strings.Join(valid, ", "))
}

// validate checks every service entry against the catalog.
func (f *File) validate() error {
	var names []string
	for n := range f.Services {
		names = append(names, n)
	}
	if err := checkKnown(names); err != nil {
		return fmt.Errorf("invalid %s: %w", f.path, err)
	}
	for _, s := range catalog.All() {
		if o, ok := f.Services[s.Name]; ok {
			if err := o.validate(s, filepath.Dir(f.path)); err != nil {
				return fmt.Errorf("invalid %s: %w", f.path, err)
			}
		}
	}
	return nil
}

// minPasswordLen is the shortest password a service accepts; shorter ones
// make it fail to start with no hint of the cause.
var minPasswordLen = map[string]int{"elk": 6, "forgejo": 8, "nocodb": 8}

func (o Override) validate(s catalog.Service, dir string) error {
	name := s.Name
	if err := o.validateFloci(s); err != nil {
		return err
	}
	if s.Cloud != "" {
		// Credentials differ per cloud.
		s = catalog.Floci(o.cloud(), nil, false)
	}
	d := s.Defaults()
	if o.Version != nil && *o.Version == "" {
		return fmt.Errorf("%s: version must not be empty", name)
	}
	if _, set, err := o.replica(); set && s.Replica == nil {
		return fmt.Errorf("%s: replica is not supported (only %s)", name, servicesWith(func(s catalog.Service) bool { return s.Replica != nil }))
	} else if err != nil {
		return fmt.Errorf("%s: replica must be true or false", name)
	}
	if _, set, err := o.host(); set && s.Host == nil {
		return fmt.Errorf("%s: host is not supported (only %s)", name, servicesWith(func(s catalog.Service) bool { return s.Host != nil }))
	} else if err != nil {
		return fmt.Errorf("%s: host must be true or false", name)
	}
	if o.Database != nil {
		if len(s.Databases) == 0 {
			return fmt.Errorf("%s: database is not supported (only %s)", name, servicesWith(func(s catalog.Service) bool { return len(s.Databases) > 0 }))
		}
		if _, ok := s.Database(*o.Database); !ok || *o.Database == "" {
			var valid []string
			for _, d := range s.Databases {
				valid = append(valid, d.Name)
			}
			return fmt.Errorf("%s: unknown database %q (valid: %s)", name, *o.Database, strings.Join(valid, ", "))
		}
	}
	if _, err := o.modelList(name); err != nil {
		return err
	}
	if _, set, err := o.cache(); set && s.Cache == nil {
		return fmt.Errorf("%s: cache is not supported (only %s)", name, servicesWith(func(s catalog.Service) bool { return s.Cache != nil }))
	} else if err != nil {
		return fmt.Errorf("%s: cache must be true or false", name)
	}
	if err := o.validateQueue(s); err != nil {
		return err
	}
	if err := validateWorkflowsFolder(s, dir, "workflows", o.Workflows, "n8n"); err != nil {
		return err
	}
	if err := validateWorkflowsFolder(s, dir, "flows", o.Flows, "activepieces"); err != nil {
		return err
	}
	if models, set, err := o.models(); set {
		switch {
		case len(s.Models) == 0:
			return fmt.Errorf("%s: models is only supported for ollama", name)
		case err != nil:
			return fmt.Errorf("%s: models must be a list of names", name)
		case len(models) == 0:
			return fmt.Errorf("%s: models must not be empty", name)
		case slices.ContainsFunc(models, func(m string) bool { return strings.TrimSpace(m) == "" }):
			return fmt.Errorf("%s: model names must not be empty", name)
		}
		// ollama would read a leading dash as one of its own flags.
		for _, m := range models {
			if strings.HasPrefix(strings.TrimSpace(m), "-") {
				return fmt.Errorf("%s: model name %q must not start with \"-\"", name, m)
			}
		}
	}
	for k, p := range o.Ports {
		if _, ok := d.Port[k]; !ok {
			return fmt.Errorf("%s: unknown port %q (valid: %s)", name, k, keys(d.Port))
		}
		if p < 1 || p > 65535 {
			return fmt.Errorf("%s: port %q = %d is out of range 1-65535", name, k, p)
		}
	}
	for k, v := range o.Credentials {
		if _, ok := d.Cred[k]; !ok {
			return fmt.Errorf("%s: unknown credential %q (valid: %s)", name, k, keys(d.Cred))
		}
		if v == "" {
			return fmt.Errorf("%s: credential %q must not be empty", name, k)
		}
		if n := minPasswordLen[name]; k == "password" && utf8.RuneCountInString(v) < n {
			return fmt.Errorf("%s: credential %q must be at least %d characters", name, k, n)
		}
		// Kibana's docker entrypoint word-splits env-derived settings, so
		// whitespace in the password leaves kibana_system unable to log in.
		if name == "elk" && k == "password" && strings.ContainsFunc(v, unicode.IsSpace) {
			return fmt.Errorf("%s: credential %q must not contain whitespace", name, k)
		}
		if name == "n8n" {
			if err := validateN8NCredential(k, v); err != nil {
				return err
			}
		}
		if name == "activepieces" {
			if err := validateActivepiecesCredential(k, v); err != nil {
				return err
			}
		}
		if name == "litellm" && k == "master_key" && !strings.HasPrefix(v, "sk-") {
			return fmt.Errorf(`litellm: credential "master_key" must start with "sk-"`)
		}
		if name == "elk" && k == "user" {
			return fmt.Errorf(`elk: credential "user" cannot be overridden (Elasticsearch's built-in superuser is always %q); only "password" can be changed`, d.Cred[k])
		}
		if name == "mysql" && k == "user" {
			return fmt.Errorf(`mysql: credential "user" cannot be overridden (the login is always %q); only "password" and "database" can be changed`, d.Cred[k])
		}
	}
	return nil
}

// validateQueue checks the queue and workers keys.
func (o Override) validateQueue(s catalog.Service) error {
	name := s.Name
	on, queueSet, queueErr := o.queue()
	_, workersSet, _ := o.workers(1)
	for key, set := range map[string]bool{"queue": queueSet, "workers": workersSet} {
		if set && s.Queue == nil {
			return fmt.Errorf("%s: %s is not supported (only %s)", name, key, servicesWith(func(s catalog.Service) bool { return s.Queue != nil }))
		}
	}
	if s.Queue == nil {
		return nil
	}
	if queueErr != nil {
		return fmt.Errorf("%s: queue must be true or false", name)
	}
	if _, set, err := o.workers(s.Queue.MaxWorkers); set {
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if !on {
			return fmt.Errorf("%s: workers needs queue: true", name)
		}
	}
	if on && (o.Database == nil || *o.Database != "postgres") {
		return fmt.Errorf("%s: queue mode needs database: postgres", name)
	}
	return nil
}

// workflowsDir is the folder named by the workflows key of a config file in dir.
func workflowsDir(dir, folder string) string {
	if filepath.IsAbs(folder) {
		return folder
	}
	return filepath.Join(dir, folder)
}

// validateWorkflowsFolder checks a key (workflows or flows) naming a folder of
// files to import into the service only: the folder must exist.
func validateWorkflowsFolder(s catalog.Service, dir, key string, value *string, only string) error {
	if value == nil {
		return nil
	}
	if s.Name != only {
		return fmt.Errorf("%s: %s is not supported (only %s)", s.Name, key, only)
	}
	if strings.TrimSpace(*value) == "" {
		return fmt.Errorf("%s: %s must not be empty", s.Name, key)
	}
	path := workflowsDir(dir, *value)
	switch info, err := os.Stat(path); {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s: %s folder %s does not exist", s.Name, key, path)
	case err != nil:
		return fmt.Errorf("%s: cannot read %s folder %s: %w", s.Name, key, path, err)
	case !info.IsDir():
		return fmt.Errorf("%s: %s %s is not a folder", s.Name, key, path)
	}
	return nil
}

// validateN8NCredential checks n8n's owner login, whose rules n8n enforces
// itself when it creates the owner.
func validateN8NCredential(key, v string) error {
	switch key {
	case "email":
		if a, err := mail.ParseAddress(v); err != nil || a.Address != v || a.Name != "" {
			return fmt.Errorf(`n8n: credential "email" must be an email address`)
		}
	case "password":
		n := utf8.RuneCountInString(v)
		switch {
		case n < 8:
			return fmt.Errorf(`n8n: credential "password" must be at least 8 characters`)
		case n > 64:
			return fmt.Errorf(`n8n: credential "password" must be at most 64 characters`)
		case !strings.ContainsFunc(v, unicode.IsDigit):
			return fmt.Errorf(`n8n: credential "password" must contain a digit`)
		case !strings.ContainsFunc(v, unicode.IsUpper):
			return fmt.Errorf(`n8n: credential "password" must contain an uppercase letter`)
		}
	}
	return nil
}

// validateActivepiecesCredential checks Activepieces' admin login. Activepieces
// itself only needs an email address and 8 to 64 characters; devstack asks for
// more, so that the login also meets the usual password policy.
func validateActivepiecesCredential(key, v string) error {
	switch key {
	case "email":
		if a, err := mail.ParseAddress(v); err != nil || a.Address != v || a.Name != "" {
			return fmt.Errorf(`activepieces: credential "email" must be an email address`)
		}
	case "password":
		n := utf8.RuneCountInString(v)
		special := func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
		switch {
		case n < 8:
			return fmt.Errorf(`activepieces: credential "password" must be at least 8 characters`)
		case n > 64:
			return fmt.Errorf(`activepieces: credential "password" must be at most 64 characters`)
		case !strings.ContainsFunc(v, unicode.IsLower):
			return fmt.Errorf(`activepieces: credential "password" must contain a lowercase letter`)
		case !strings.ContainsFunc(v, unicode.IsUpper):
			return fmt.Errorf(`activepieces: credential "password" must contain an uppercase letter`)
		case !strings.ContainsFunc(v, unicode.IsDigit):
			return fmt.Errorf(`activepieces: credential "password" must contain a digit`)
		case !strings.ContainsFunc(v, special):
			return fmt.Errorf(`activepieces: credential "password" must contain a special character`)
		}
	}
	return nil
}

// regionName is a region as it appears in a hostname label.
var regionName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// validateFloci checks the cloud, multi_region and regions keys.
func (o Override) validateFloci(s catalog.Service) error {
	name := s.Name
	_, multiSet, multiErr := o.multiRegion()
	if s.Cloud == "" {
		for key, set := range map[string]bool{"cloud": o.Cloud != nil, "multi_region": multiSet, "regions": o.Regions != nil} {
			if set {
				return fmt.Errorf("%s: %s is only supported for floci", name, key)
			}
		}
		return nil
	}
	if multiErr != nil {
		return fmt.Errorf("%s: multi_region must be true or false", name)
	}
	if _, ok := catalog.CloudByName(o.cloud()); !ok {
		return fmt.Errorf("%s: unknown cloud %q (valid: %s)", name, o.cloud(), strings.Join(catalog.CloudNames(), ", "))
	}
	if o.Regions == nil {
		return nil
	}
	if len(o.Regions) != 2 {
		return fmt.Errorf("%s: regions must list exactly 2 regions, the first and the second", name)
	}
	for _, r := range o.Regions {
		if !regionName.MatchString(r) {
			return fmt.Errorf("%s: region %q must be lowercase letters, digits and dashes, as in us-east-1", name, r)
		}
	}
	if o.Regions[0] == o.Regions[1] {
		return fmt.Errorf("%s: regions must be two different regions", name)
	}
	return nil
}

// servicesWith names the catalog services for which has is true.
func servicesWith(has func(catalog.Service) bool) string {
	var names []string
	for _, s := range catalog.All() {
		if has(s) {
			names = append(names, s.Name)
		}
	}
	return strings.Join(names, ", ")
}

// unique drops repeated names, keeping the first occurrence of each in order.
func unique(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func keys[V any](m map[string]V) string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	if len(ks) == 0 {
		return "none"
	}
	return strings.Join(ks, ", ")
}

// written is one service entry as Marshal writes it.
type written struct {
	Cloud       string            `yaml:"cloud,omitempty"`
	MultiRegion bool              `yaml:"multi_region,omitempty"`
	Regions     []string          `yaml:"regions,omitempty"`
	Version     string            `yaml:"version,omitempty"`
	Ports       map[string]int    `yaml:"ports,omitempty"`
	Credentials map[string]string `yaml:"credentials,omitempty"`
	Replica     bool              `yaml:"replica,omitempty"`
	Host        bool              `yaml:"host,omitempty"`
	Models      []string          `yaml:"models,omitempty"`
	Database    string            `yaml:"database,omitempty"`
	ModelList   []ModelEntry      `yaml:"model_list,omitempty"`
	Cache       bool              `yaml:"cache,omitempty"`
	Queue       bool              `yaml:"queue,omitempty"`
	Workers     int               `yaml:"workers,omitempty"`
	Workflows   string            `yaml:"workflows,omitempty"`
	Flows       string            `yaml:"flows,omitempty"`
}

// Marshal returns the devstack.yaml that starts rs again, in the order
// given. It lists version, ports and credentials only where they differ
// from the catalog defaults; a service with nothing to list is a bare key.
func Marshal(rs []Resolved) ([]byte, error) {
	services := &yaml.Node{Kind: yaml.MappingNode}
	for _, r := range rs {
		d := r.Service.Defaults()
		w := written{Replica: r.Replica, Host: r.Host, Models: r.Values.Models, MultiRegion: r.MultiRegion, ModelList: r.ModelList, Cache: r.Cache}
		if r.Service.Name == "activepieces" {
			w.Flows = r.WorkflowsFolder
		} else {
			w.Workflows = r.WorkflowsFolder
		}
		if r.Queue {
			w.Queue = true
			if r.Workers != 1 {
				w.Workers = r.Workers
			}
		}
		if c := r.Service.Cloud; c != "" {
			if c != catalog.CloudNames()[0] {
				w.Cloud = c
			}
			if cl, _ := catalog.CloudByName(c); !slices.Equal(r.Regions, cl.Regions[:]) {
				w.Regions = r.Regions
			}
		}
		if r.Version != r.Service.Version {
			w.Version = r.Version
		}
		if r.Database != "" && r.Database != r.Service.Databases[0].Name {
			w.Database = r.Database
		}
		for k, v := range r.Values.Port {
			if v != d.Port[k] {
				if w.Ports == nil {
					w.Ports = map[string]int{}
				}
				w.Ports[k] = v
			}
		}
		for k, v := range r.Values.Cred {
			if v != d.Cred[k] {
				if w.Credentials == nil {
					w.Credentials = map[string]string{}
				}
				w.Credentials[k] = v
			}
		}
		val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
		if !reflect.DeepEqual(w, written{}) {
			val = &yaml.Node{}
			if err := val.Encode(w); err != nil {
				return nil, err
			}
		}
		services.Content = append(services.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: r.Service.Name}, val)
	}
	root := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "services"}, services}}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	return buf.Bytes(), enc.Close()
}
