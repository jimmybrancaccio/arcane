package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"

	mobySwarm "github.com/moby/moby/api/types/swarm"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/redact"
	"getarcane.dev/types/v3"
)

func (s *SwarmService) resolveSecrets(ctx context.Context, owner types.SecretOwner) (types.SecretResolution, error) {
	info, err := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.SystemInfoResult, error) {
		return c.Info(ctx, mobyClient.InfoOptions{})
	})
	if err != nil {
		return types.SecretResolution{}, err
	}
	owner.ClusterID = kit.FromPtr(info.Info.Swarm.Cluster).ID
	return s.secretRuntime.ResolveSecrets(ctx, owner)
}

func (s *SwarmService) prepareSecretSpec(ctx context.Context, spec mobySwarm.ServiceSpec, resolved types.SecretResolution) (mobySwarm.ServiceSpec, error) {
	if len(resolved.Hashes) == 0 {
		return spec, nil
	}
	container := spec.TaskTemplate.ContainerSpec
	if container == nil {
		return spec, nil
	}
	values := make(map[string]string)
	maps.Copy(values, resolved.Environment)
	serviceName := strings.TrimPrefix(spec.Name, spec.Labels[types.SwarmStackNamespaceLabel]+"_")
	maps.Copy(values, resolved.ServiceEnvironment[serviceName])
	maps.Copy(values, resolved.ServiceEnvironment[spec.Name])
	var previousKeys []string
	_ = json.Unmarshal([]byte(container.Labels["getarcane.app/secret-keys"]), &previousKeys)
	container.Env = slices.DeleteFunc(container.Env, func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		_, found := values[key]
		return found || slices.Contains(previousKeys, key)
	})
	for _, key := range slices.Sorted(maps.Keys(values)) {
		container.Env = append(container.Env, key+"="+values[key])
	}
	labels := make(map[string]string)
	maps.Copy(labels, container.Labels)
	secretKeys := make(map[string]struct{}, len(values))
	mask := redact.NewRedactor(resolved.ComposeVariables)
	for _, entry := range container.Env {
		key, value, _ := strings.Cut(entry, "=")
		if _, injected := values[key]; injected || mask.String(value) != value {
			secretKeys[key] = struct{}{}
		}
	}
	encodedKeys, _ := json.Marshal(slices.Sorted(maps.Keys(secretKeys)))
	labels["getarcane.app/secret-keys"] = string(encodedKeys)
	container.Labels = labels
	var previousFiles []string
	_ = json.Unmarshal([]byte(container.Labels["getarcane.app/secret-files"]), &previousFiles)
	container.Secrets = slices.DeleteFunc(container.Secrets, func(reference *mobySwarm.SecretReference) bool {
		return reference.File != nil && slices.Contains(previousFiles, reference.File.Name)
	})
	providedTargets := make(map[string]bool)
	for _, file := range resolved.Files {
		if file.Service != "" && file.Service != spec.Name && file.Service != serviceName {
			continue
		}
		if file.Version == "" {
			return mobySwarm.ServiceSpec{}, errors.New("secret file version is missing")
		}
		if providedTargets[file.Name] {
			continue
		}
		providedTargets[file.Name] = true
		digest := sha256.Sum256([]byte(file.Version + "/" + file.Key + "/" + file.Name))
		name := "arcane-infisical-" + hex.EncodeToString(digest[:16])
		secret, err := s.secrets.Materialize(
			ctx,
			types.SwarmSecret{Spec: mobySwarm.SecretSpec{Annotations: mobySwarm.Annotations{Name: name, Labels: map[string]string{"getarcane.app/infisical": "true"}}, Data: []byte(file.Value)}},
		)
		if err != nil {
			return mobySwarm.ServiceSpec{}, err
		}
		container.Secrets = slices.DeleteFunc(container.Secrets, func(ref *mobySwarm.SecretReference) bool { return ref.File != nil && ref.File.Name == file.Name })
		container.Secrets = append(
			container.Secrets,
			&mobySwarm.SecretReference{
				SecretID:   secret.ID,
				SecretName: name,
				File:       &mobySwarm.SecretReferenceFileTarget{Name: file.Name, UID: file.UID, GID: file.GID, Mode: fs.FileMode(file.Mode)},
			},
		)
	}
	encodedFiles, _ := json.Marshal(slices.Sorted(maps.Keys(providedTargets)))
	container.Labels["getarcane.app/secret-files"] = string(encodedFiles)
	return spec, nil
}

// ApplySecretBindings redeploys saved stacks when Compose interpolation is needed.
func (s *SwarmService) ApplySecretBindings(ctx context.Context, owner types.SecretOwner) error {
	if err := s.ensureSwarmManager(ctx); err != nil {
		return err
	}
	resolved, err := s.resolveSecrets(ctx, owner)
	if err != nil {
		return err
	}
	var services []mobySwarm.Service
	if owner.Kind == "stack" {
		listed, listErr := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.ServiceListResult, error) {
			return c.ServiceList(ctx, mobyClient.ServiceListOptions{Filters: make(mobyClient.Filters).Add("label", types.SwarmStackNamespaceLabel+"="+owner.ID)})
		})
		if listErr != nil {
			return listErr
		}
		services = listed.Items
		if len(services) == 0 || len(resolved.ComposeVariables) > 0 {
			source, sourceErr := s.stacks.GetStackSource(ctx, "0", owner.ID)
			if sourceErr != nil {
				return sourceErr
			}
			_, deployErr := s.stacks.DeployStack(ctx, "0", types.SwarmStackDeployRequest{
				Name:             owner.ID,
				ComposeContent:   source.ComposeContent,
				OverrideContent:  source.OverrideContent,
				EnvContent:       source.EnvContent,
				Files:            source.Files,
				WithRegistryAuth: true,
			})
			return deployErr
		}
	} else {
		inspected, inspectErr := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.ServiceInspectResult, error) {
			return c.ServiceInspect(ctx, owner.ID, mobyClient.ServiceInspectOptions{})
		})
		if inspectErr != nil {
			return inspectErr
		}
		services = append(services, inspected.Service)
	}
	for _, service := range services {
		spec, prepareErr := s.prepareSecretSpec(ctx, service.Spec, resolved)
		if prepareErr != nil {
			return prepareErr
		}
		if _, updateErr := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.ServiceUpdateResult, error) {
			return c.ServiceUpdate(ctx, service.ID, mobyClient.ServiceUpdateOptions{Spec: spec, Version: service.Version, RegistryAuthFrom: mobySwarm.RegistryAuthFromSpec})
		}); updateErr != nil {
			return updateErr
		}
	}
	return s.secretRuntime.RecordSecretDeployment(ctx, owner, resolved)
}

func (s *SwarmService) SecretWorkloadRunning(ctx context.Context, owner types.SecretOwner) (bool, error) {
	filter := make(mobyClient.Filters)
	if owner.Kind == "stack" {
		services, err := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.ServiceListResult, error) {
			return c.ServiceList(ctx, mobyClient.ServiceListOptions{Filters: make(mobyClient.Filters).Add("label", types.SwarmStackNamespaceLabel+"="+owner.ID)})
		})
		if err != nil {
			return false, err
		}
		if len(services.Items) == 0 {
			return false, nil
		}
		for _, service := range services.Items {
			filter = filter.Add("service", service.ID)
		}
	} else {
		filter = filter.Add("service", owner.ID)
	}
	tasks, err := s.dockerService.Call(ctx, dockerInternal.TimeoutSwarm, func(ctx context.Context, c *mobyClient.Client) (mobyClient.TaskListResult, error) {
		return c.TaskList(ctx, mobyClient.TaskListOptions{Filters: filter})
	})
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(tasks.Items, func(task mobySwarm.Task) bool { return task.Status.State == mobySwarm.TaskStateRunning }), nil
}
