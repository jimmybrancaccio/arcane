package project

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/require"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	testSecretRuntime struct{ result types.SecretResolution }
)

func (fake testSecretRuntime) ResolveSecrets(context.Context, types.SecretOwner) (types.SecretResolution, error) {
	return fake.result, nil
}

func (testSecretRuntime) RecordSecretDeployment(context.Context, types.SecretOwner, types.SecretResolution) error {
	return nil
}

func TestSecretDeploymentMasksProgressAndErrors(t *testing.T) {
	const secret = "secret-value-sentinel"
	const composeSecret = "compose-value-sentinel"
	var output bytes.Buffer
	service := &ProjectService{secrets: testSecretRuntime{result: types.SecretResolution{
		Environment:      map[string]string{"PASSWORD": secret},
		ComposeVariables: map[string]string{"PASSWORD": composeSecret},
	}}}
	ctx := context.WithValue(t.Context(), docker.ProgressWriterKey{}, io.Writer(&output))
	ctx, finish, err := service.beginSecretDeployment(ctx, "app")
	require.NoError(t, err)
	writer := ctx.Value(docker.ProgressWriterKey{}).(io.Writer)
	_, err = io.WriteString(writer, "PASSWORD="+secret[:8])
	require.NoError(t, err)
	_, err = io.WriteString(writer, secret[8:]+"\n"+strings.Repeat("x", 70*1024)+secret)
	require.NoError(t, err)
	deployErr := finish(errors.New("failed with " + secret + " and " + composeSecret))
	require.Error(t, deployErr)
	require.NotContains(t, deployErr.Error(), secret)
	require.NotContains(t, deployErr.Error(), composeSecret)
	require.NotContains(t, output.String(), secret)
	require.Contains(t, output.String(), "[REDACTED]")
}

func TestProjectSecretSuppliesRenamedComposeVariable(t *testing.T) {
	const secret = "test-browserless-value"
	const content = `
services:
  browserless:
    image: browserless/chromium
    environment:
      TOKEN: ${BROWSERLESS_TOKEN:?required}
  cache:
    image: redis
`
	dir := t.TempDir()
	composeFile := filepath.Join(dir, "compose.yaml")
	require.NoError(t, os.WriteFile(composeFile, []byte(content), 0o600))
	runtime := testSecretRuntime{result: types.SecretResolution{
		ComposeVariables: map[string]string{"BROWSERLESS_TOKEN": secret},
		Hashes:           map[string]string{"binding": "version"},
	}}
	svc := &ProjectService{secrets: runtime}
	ctx, finish, err := svc.beginSecretDeployment(t.Context(), "app")
	require.NoError(t, err)
	model, err := projects.LoadComposeProject(ctx, projects.LoadOptions{
		ComposeFile:       composeFile,
		ProjectName:       "app",
		ProjectsDirectory: dir,
		EnvOverride:       projectSecretEnvironment(ctx),
	})
	require.NoError(t, err)
	applyProjectSecrets(ctx, model)
	environment := model.Services["browserless"].Environment
	require.Equal(t, new(secret), environment["TOKEN"])
	require.NotContains(t, environment, "BROWSERLESS_TOKEN")
	require.Equal(t, `["TOKEN"]`, model.Services["browserless"].Labels["getarcane.app/secret-keys"])
	require.Empty(t, model.Services["cache"].Environment)
	require.NotContains(t, finish(errors.New(secret)).Error(), secret)
}

func (testSecretRuntime) SecretVariableNames(context.Context, types.SecretOwner) ([]string, error) {
	return nil, nil
}
