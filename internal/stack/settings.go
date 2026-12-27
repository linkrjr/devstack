package stack

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// settingsLabel holds a service's effective Settings as JSON on each of its
// containers, so they can be read back from what is running.
const settingsLabel = "devstack.settings"

// Settings are the version, host ports and credentials a service was started
// with, keyed by the catalog's port and credential names.
type Settings struct {
	Version     string            `json:"version"`
	Ports       map[string]int    `json:"ports"`
	Credentials map[string]string `json:"credentials"`
	// Cloud, Regions and MultiRegion are floci's (see config.Resolved).
	Cloud       string   `json:"cloud,omitempty"`
	Regions     []string `json:"regions,omitempty"`
	MultiRegion bool     `json:"multi_region,omitempty"`
	// Database is config.Resolved.Database.
	Database string `json:"database,omitempty"`
	// Cache is config.Resolved.Cache.
	Cache bool `json:"cache,omitempty"`
	// Traces is config.Resolved.Traces.
	Traces bool `json:"traces,omitempty"`
	// Queue and Workers are config.Resolved.Queue and Workers.
	Queue   bool `json:"queue,omitempty"`
	Workers int  `json:"workers,omitempty"`
	// Workflows is config.Resolved.WorkflowsFolder: the folder as devstack.yaml
	// wrote it, so `config create` can write it back.
	Workflows string `json:"workflows,omitempty"`
	// PasswordSet is whether n8n's owner password is not the default one. The
	// password itself is never recorded (n8n gets only its hash).
	PasswordSet bool `json:"password_set,omitempty"`
	// Mail is config.Resolved.Mail.
	Mail bool `json:"mail,omitempty"`
	// Routed is the model names litellm was created routing (Values.Routed);
	// names only, never a key.
	Routed []string `json:"routed,omitempty"`
}

// Settings returns the settings recorded on the project's containers, keyed
// by catalog service name. Containers created before devstack recorded
// them have none and are left out.
func (s Stack) Settings(ctx context.Context) (map[string]Settings, error) {
	var ids, errb bytes.Buffer
	if err := s.Compose(ctx, nil, &ids, &errb, "ps", "-a", "-q"); err != nil {
		return nil, fmt.Errorf("cannot list containers: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	out := map[string]Settings{}
	if strings.TrimSpace(ids.String()) == "" {
		return out, nil
	}
	var labels bytes.Buffer
	args := append([]string{"inspect", "--format", "{{json .Config.Labels}}"}, strings.Fields(ids.String())...)
	if err := s.run(ctx, "", nil, &labels, &errb, args...); err != nil {
		return nil, fmt.Errorf("cannot inspect containers: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	sc := bufio.NewScanner(&labels)
	for sc.Scan() {
		var l map[string]string
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("cannot read container labels: %w", err)
		}
		var st Settings
		if raw := l[settingsLabel]; raw != "" {
			if err := json.Unmarshal([]byte(raw), &st); err != nil {
				return nil, fmt.Errorf("cannot read %s of %s: %w", settingsLabel, l["devstack.service"], err)
			}
			out[l["devstack.service"]] = st
		}
	}
	return out, sc.Err()
}
