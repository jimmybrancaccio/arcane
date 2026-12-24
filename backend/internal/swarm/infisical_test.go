package swarm

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
	"github.com/libtnb/sqlite"
	"gorm.io/gorm"

	mobySwarm "github.com/moby/moby/api/types/swarm"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	settingsInternal "getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	infisicalTestRuntime struct {
		resolution types.SecretResolution
		recorded   bool
	}
)

func (r *infisicalTestRuntime) ResolveSecrets(context.Context, types.SecretOwner) (types.SecretResolution, error) {
	return r.resolution, nil
}

func (r *infisicalTestRuntime) RecordSecretDeployment(context.Context, types.SecretOwner, types.SecretResolution) error {
	r.recorded = true
	return nil
}

func (*infisicalTestRuntime) SecretVariableNames(context.Context, types.SecretOwner) ([]string, error) {
	return nil, nil
}

func TestInfisicalEnvironmentPreservesUnrelatedServiceConfiguration(t *testing.T) {
	spec := mobySwarm.ServiceSpec{
		Annotations: mobySwarm.Annotations{Name: "example_api", Labels: map[string]string{types.SwarmStackNamespaceLabel: "example"}},
		TaskTemplate: mobySwarm.TaskSpec{ContainerSpec: &mobySwarm.ContainerSpec{
			Image: "example:latest", Env: []string{"KEEP=unchanged", "PASSWORD=old", "REMOVED=old"}, Labels: map[string]string{"getarcane.app/secret-keys": `["PASSWORD","REMOVED"]`},
		}},
	}
	var updated mobySwarm.ServiceSpec
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/_ping":
			w.Header().Set("API-Version", "1.41")
			w.WriteHeader(http.StatusOK)

		case strings.HasSuffix(r.URL.Path, "/info"):
			assert.NoError(
				t,
				json.MarshalWrite(w, map[string]any{"Swarm": map[string]any{"LocalNodeState": "active", "ControlAvailable": true, "Cluster": map[string]string{"ID": "cluster"}}}),
			)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/services"):
			assert.NoError(t, json.MarshalWrite(w, []mobySwarm.Service{{ID: "service", Spec: spec}}))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/services/service/update"):
			if r.URL.Query().Get("registryAuthFrom") != "spec" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"service does not have a previous spec"}`))
				return
			}
			assert.NoError(t, json.UnmarshalRead(r.Body, &updated))
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected Docker request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	dockerClient, err := mobyClient.New(mobyClient.WithHost(server.URL), mobyClient.WithAPIVersion("1.41"), mobyClient.WithHTTPClient(server.Client()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, dockerClient.Close()) })
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, gormDB.AutoMigrate(&settingsInternal.SettingVariable{}))
	db := &database.DB{DB: gormDB}
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	settingsService, err := settingsInternal.NewSettingsService(settingsInternal.SettingsServiceParams{Ctx: t.Context(), DB: db, Config: &config.Config{}, Env: settingsInternal.Env{}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, settingsService.Stop(context.WithoutCancel(t.Context()))) })
	runtime := &infisicalTestRuntime{resolution: types.SecretResolution{
		Environment: map[string]string{"PASSWORD": "new"}, ServiceEnvironment: map[string]map[string]string{"api": {"TOKEN": "scoped"}}, Hashes: map[string]string{"binding": "version"},
	}}
	service := NewSwarmService(SwarmServiceParams{
		Secrets:         runtime,
		DockerService:   dockerInternal.NewDockerClientService(t.Context(), db, settingsService, dockerInternal.ClientServiceOptions{}).WithClient(dockerClient),
		SettingsService: settingsService,
	})
	require.NoError(t, service.ApplySecretBindings(t.Context(), types.SecretOwner{Kind: "stack", ID: "example"}))
	require.ElementsMatch(t, []string{"KEEP=unchanged", "PASSWORD=new", "TOKEN=scoped"}, updated.TaskTemplate.ContainerSpec.Env)
	require.Equal(t, "example:latest", updated.TaskTemplate.ContainerSpec.Image)
	require.True(t, runtime.recorded)
}

func TestInfisicalStackComposeVariableIsMaskedInServiceEnvironments(t *testing.T) {
	const secret = "synthetic-browserless-token"
	const endpoint = "ws://rsshub_browserless:3000?token="
	const content = `
services:
  browserless:
    image: browserless/chromium
    environment:
      TOKEN: ${BROWSERLESS_TOKEN:?required}
  rsshub:
    image: diygod/rsshub
    environment:
      PLAYWRIGHT_CDP_ENDPOINT: "ws://rsshub_browserless:3000?token=${BROWSERLESS_TOKEN}"
  redis:
    image: redis
`
	resolution := types.SecretResolution{
		ComposeVariables: map[string]string{"BROWSERLESS_TOKEN": secret},
		Hashes:           map[string]string{"binding": "version"},
	}
	dir := t.TempDir()
	model, err := projects.LoadComposeProjectFromContent(t.Context(), types.ComposeContentOptions{
		ComposeContent: content,
		ProjectName:    "rsshub",
		WorkingDir:     dir,
		EnvOverride:    resolution.ComposeVariables,
	})
	require.NoError(t, err)
	expected := map[string]struct {
		keys string
		env  []string
	}{
		"browserless": {env: []string{"TOKEN=" + secret}, keys: `["TOKEN"]`},
		"rsshub":      {env: []string{"PLAYWRIGHT_CDP_ENDPOINT=" + endpoint + secret}, keys: `["PLAYWRIGHT_CDP_ENDPOINT"]`},
		"redis":       {keys: `[]`},
	}
	svc := &SwarmService{}
	for name, service := range model.Services {
		var env []string
		for key, value := range service.Environment {
			if value != nil {
				env = append(env, key+"="+*value)
			}
		}
		spec, prepareErr := svc.prepareSecretSpec(t.Context(), mobySwarm.ServiceSpec{
			Annotations: mobySwarm.Annotations{Name: "rsshub_" + name, Labels: map[string]string{types.SwarmStackNamespaceLabel: "rsshub"}},
			TaskTemplate: mobySwarm.TaskSpec{
				ContainerSpec: &mobySwarm.ContainerSpec{Env: env},
			},
		}, resolution)
		require.NoError(t, prepareErr)
		require.ElementsMatch(t, expected[name].env, spec.TaskTemplate.ContainerSpec.Env)
		require.Equal(t, expected[name].keys, spec.TaskTemplate.ContainerSpec.Labels["getarcane.app/secret-keys"])
	}
}
