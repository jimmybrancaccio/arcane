package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

const (
	legacySecretSchema     = "EXISTS (SELECT 1 FROM legacy_secret_schema)"
	dropLegacySecretSchema = "DROP TABLE legacy_secret_schema;"
	v129SQLiteDetect       = `CREATE TEMP TABLE legacy_secret_schema AS SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'secret_sources';
`
	v129PostgresDetect = `CREATE TEMP TABLE legacy_secret_schema AS SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'secret_sources';
`
	v129Up = `
CREATE TABLE IF NOT EXISTS secret_sources (
 id TEXT PRIMARY KEY, created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP,
 name TEXT NOT NULL UNIQUE, settings TEXT NOT NULL, credential TEXT NOT NULL,
 setup_credential TEXT NOT NULL DEFAULT '', is_default BOOLEAN NOT NULL DEFAULT false,
 last_tested_at TIMESTAMP, last_error TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_secret_source_default ON secret_sources(is_default) WHERE is_default = true;
CREATE TABLE IF NOT EXISTS secret_bindings (
 id TEXT PRIMARY KEY, created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP,
 environment_id TEXT NOT NULL, owner_kind TEXT NOT NULL, owner_id TEXT NOT NULL,
 cluster_id TEXT NOT NULL DEFAULT '', source_id TEXT NOT NULL, target TEXT NOT NULL,
 mappings TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0,
 required BOOLEAN NOT NULL DEFAULT true, enabled BOOLEAN NOT NULL DEFAULT true,
 auto_rollout BOOLEAN NOT NULL DEFAULT false, salt TEXT NOT NULL,
 deployed_hash TEXT NOT NULL DEFAULT '', seen_hash TEXT NOT NULL DEFAULT '', attempted_hash TEXT NOT NULL DEFAULT '',
 keys TEXT NOT NULL DEFAULT '[]', deployed_at TIMESTAMP, checked_at TIMESTAMP, last_error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_secret_bindings_environment_id ON secret_bindings(environment_id);
CREATE INDEX IF NOT EXISTS idx_secret_bindings_owner ON secret_bindings(environment_id, owner_kind, owner_id);
CREATE INDEX IF NOT EXISTS idx_secret_bindings_cluster ON secret_bindings(cluster_id, owner_kind, owner_id);
`
	v129SQLitePermissions = `
CREATE TEMP TABLE prior_permissions(permission TEXT PRIMARY KEY);
INSERT INTO prior_permissions VALUES ('users:list'),
('users:read'),
('users:create'),
('users:update'),
('users:delete'),
('roles:list'),
('roles:read'),
('apikeys:list'),
('apikeys:read'),
('apikeys:create'),
('apikeys:update'),
('apikeys:delete'),
('federated:list'),
('federated:read'),
('federated:create'),
('federated:update'),
('federated:delete'),
('settings:read'),
('settings:update'),
('environments:list'),
('environments:read'),
('environments:create'),
('environments:update'),
('environments:delete'),
('environments:pair'),
('environments:sync'),
('environments:restart'),
('registries:list'),
('registries:read'),
('registries:create'),
('registries:update'),
('registries:delete'),
('registries:test'),
('registries:browse'),
('registries:delete-tags'),
('templates:list'),
('templates:read'),
('templates:create'),
('templates:update'),
('templates:delete'),
('variables:list'),
('variables:read'),
('variables:create'),
('variables:update'),
('variables:delete'),
('variables:sync'),
('git-repositories:list'),
('git-repositories:read'),
('git-repositories:create'),
('git-repositories:update'),
('git-repositories:delete'),
('git-repositories:test'),
('git-repositories:sync'),
('s3-destinations:list'),
('s3-destinations:read'),
('s3-destinations:create'),
('s3-destinations:update'),
('s3-destinations:delete'),
('s3-destinations:test'),
('s3-destinations:sync'),
('system-backups:list'),
('system-backups:read'),
('system-backups:create'),
('system-backups:update'),
('system-backups:delete'),
('system-backups:upload'),
('system-backups:restore'),
('system-backups:recovery-key'),
('events:list'),
('events:delete'),
('diagnostics:read'),
('diagnostics:profile'),
('containers:list'),
('containers:read'),
('containers:logs'),
('containers:create'),
('containers:start'),
('containers:stop'),
('containers:restart'),
('containers:redeploy'),
('containers:update'),
('containers:kill'),
('containers:pause'),
('containers:delete'),
('containers:exec'),
('containers:autoupdate'),
('projects:list'),
('projects:read'),
('projects:logs'),
('projects:create'),
('projects:update'),
('projects:deploy'),
('projects:down'),
('projects:restart'),
('projects:delete'),
('projects:archive'),
('images:list'),
('images:read'),
('images:pull'),
('images:push'),
('images:build'),
('images:tag'),
('images:commit'),
('images:prune'),
('images:delete'),
('images:upload'),
('images:patch'),
('volumes:list'),
('volumes:read'),
('volumes:create'),
('volumes:rename'),
('volumes:delete'),
('volumes:prune'),
('volumes:upload'),
('volumes:backup'),
('networks:list'),
('networks:read'),
('networks:create'),
('networks:delete'),
('networks:prune'),
('networks:connect'),
('networks:disconnect'),
('swarm:read'),
('swarm:update'),
('swarm:init'),
('swarm:join'),
('swarm:leave'),
('swarm:unlock'),
('swarm-services:list'),
('swarm-services:read'),
('swarm-services:create'),
('swarm-services:update'),
('swarm-services:delete'),
('swarm-services:logs'),
('swarm-stacks:list'),
('swarm-stacks:read'),
('swarm-stacks:create'),
('swarm-stacks:update'),
('swarm-stacks:delete'),
('swarm-nodes:list'),
('swarm-nodes:read'),
('swarm-nodes:update'),
('swarm-nodes:delete'),
('swarm-nodes:promote'),
('swarm-nodes:demote'),
('swarm-configs:list'),
('swarm-configs:read'),
('swarm-configs:create'),
('swarm-configs:update'),
('swarm-configs:delete'),
('swarm-secrets:list'),
('swarm-secrets:read'),
('swarm-secrets:create'),
('swarm-secrets:update'),
('swarm-secrets:delete'),
('podman:read'),
('podman:autoupdate'),
('podman-pods:list'),
('podman-pods:read'),
('podman-pods:create'),
('podman-pods:delete'),
('podman-pods:prune'),
('podman-pods:start'),
('podman-pods:stop'),
('podman-pods:restart'),
('podman-pods:pause'),
('podman-pods:kill'),
('podman-quadlets:list'),
('podman-quadlets:read'),
('podman-quadlets:create'),
('podman-quadlets:update'),
('podman-quadlets:delete'),
('podman-quadlets:start'),
('podman-quadlets:stop'),
('podman-quadlets:restart'),
('podman-secrets:list'),
('podman-secrets:read'),
('podman-secrets:create'),
('podman-secrets:update'),
('podman-secrets:delete'),
('podman-kube:read'),
('podman-kube:create'),
('podman-kube:delete'),
('gitops:list'),
('gitops:read'),
('gitops:create'),
('gitops:update'),
('gitops:delete'),
('gitops:sync'),
('gitops:lifecycle'),
('gitops:backup'),
('gitops:bidirectional'),
('webhooks:list'),
('webhooks:create'),
('webhooks:update'),
('webhooks:delete'),
('jobs:list'),
('jobs:read'),
('jobs:update'),
('jobs:run'),
('jobs:restart'),
('jobs:retry'),
('jobs:cancel'),
('jobs:ack'),
('notifications:list'),
('notifications:read'),
('notifications:update'),
('notifications:delete'),
('notifications:test'),
('system:read'),
('system:prune'),
('system:upgrade'),
('image-updates:list'),
('image-updates:read'),
('image-updates:check'),
('image-updates:apply'),
('vulnerabilities:list'),
('vulnerabilities:read'),
('vulnerabilities:scan'),
('vulnerabilities:update'),
('build-workspaces:list'),
('build-workspaces:read'),
('build-workspaces:create'),
('build-workspaces:delete'),
('activities:list'),
('activities:read'),
('activities:cancel'),
('activities:delete'),
('environment-settings:read'),
('environment-settings:update');
CREATE TEMP TABLE source_permissions(permission TEXT PRIMARY KEY);
INSERT INTO source_permissions VALUES ('secret-sources:read'),
('secret-sources:manage'),
('secret-sources:use');
UPDATE roles SET permissions = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(roles.permissions) UNION SELECT permission FROM source_permissions))
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema)
AND (SELECT COUNT(DISTINCT value) FROM json_each(roles.permissions) WHERE value IN (SELECT permission FROM prior_permissions)) =
(SELECT COUNT(*) FROM prior_permissions);
UPDATE roles SET permissions = json_insert(permissions, '$[#]', 'secret-sources:read')
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value IN ('secret-sources:manage','secret-sources:use'))
AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'secret-sources:read');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' || substr(hex(randomblob(2)), 2) || '-' || substr('89ab', 1 + (abs(random()) %
4), 1) || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))), admins.api_key_id, source_permissions.permission, NULL, CURRENT_TIMESTAMP
FROM (SELECT api_key_id FROM api_key_permissions WHERE COALESCE(environment_id, '') = '' AND permission IN (SELECT permission FROM prior_permissions)
GROUP BY api_key_id HAVING COUNT(DISTINCT permission) = (SELECT COUNT(*) FROM prior_permissions)) AS admins CROSS JOIN source_permissions
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = admins.api_key_id AND existing.permission =
source_permissions.permission AND COALESCE(existing.environment_id, '') = '');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' || substr(hex(randomblob(2)), 2) || '-' || substr('89ab', 1 + (abs(random()) %
4), 1) || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))), source.api_key_id, 'secret-sources:read', source.environment_id,
CURRENT_TIMESTAMP
FROM api_key_permissions AS source WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND source.permission IN ('secret-sources:manage','secret-sources:use')
AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = source.api_key_id AND existing.permission =
'secret-sources:read' AND COALESCE(existing.environment_id, '') = COALESCE(source.environment_id, ''))
GROUP BY source.api_key_id, source.environment_id;
DROP TABLE prior_permissions;
DROP TABLE source_permissions;
`
	v129PostgresPermissions = `
CREATE TEMP TABLE prior_permissions(permission TEXT PRIMARY KEY);
INSERT INTO prior_permissions VALUES ('users:list'),
('users:read'),
('users:create'),
('users:update'),
('users:delete'),
('roles:list'),
('roles:read'),
('apikeys:list'),
('apikeys:read'),
('apikeys:create'),
('apikeys:update'),
('apikeys:delete'),
('federated:list'),
('federated:read'),
('federated:create'),
('federated:update'),
('federated:delete'),
('settings:read'),
('settings:update'),
('environments:list'),
('environments:read'),
('environments:create'),
('environments:update'),
('environments:delete'),
('environments:pair'),
('environments:sync'),
('environments:restart'),
('registries:list'),
('registries:read'),
('registries:create'),
('registries:update'),
('registries:delete'),
('registries:test'),
('registries:browse'),
('registries:delete-tags'),
('templates:list'),
('templates:read'),
('templates:create'),
('templates:update'),
('templates:delete'),
('variables:list'),
('variables:read'),
('variables:create'),
('variables:update'),
('variables:delete'),
('variables:sync'),
('git-repositories:list'),
('git-repositories:read'),
('git-repositories:create'),
('git-repositories:update'),
('git-repositories:delete'),
('git-repositories:test'),
('git-repositories:sync'),
('s3-destinations:list'),
('s3-destinations:read'),
('s3-destinations:create'),
('s3-destinations:update'),
('s3-destinations:delete'),
('s3-destinations:test'),
('s3-destinations:sync'),
('system-backups:list'),
('system-backups:read'),
('system-backups:create'),
('system-backups:update'),
('system-backups:delete'),
('system-backups:upload'),
('system-backups:restore'),
('system-backups:recovery-key'),
('events:list'),
('events:delete'),
('diagnostics:read'),
('diagnostics:profile'),
('containers:list'),
('containers:read'),
('containers:logs'),
('containers:create'),
('containers:start'),
('containers:stop'),
('containers:restart'),
('containers:redeploy'),
('containers:update'),
('containers:kill'),
('containers:pause'),
('containers:delete'),
('containers:exec'),
('containers:autoupdate'),
('projects:list'),
('projects:read'),
('projects:logs'),
('projects:create'),
('projects:update'),
('projects:deploy'),
('projects:down'),
('projects:restart'),
('projects:delete'),
('projects:archive'),
('images:list'),
('images:read'),
('images:pull'),
('images:push'),
('images:build'),
('images:tag'),
('images:commit'),
('images:prune'),
('images:delete'),
('images:upload'),
('images:patch'),
('volumes:list'),
('volumes:read'),
('volumes:create'),
('volumes:rename'),
('volumes:delete'),
('volumes:prune'),
('volumes:upload'),
('volumes:backup'),
('networks:list'),
('networks:read'),
('networks:create'),
('networks:delete'),
('networks:prune'),
('networks:connect'),
('networks:disconnect'),
('swarm:read'),
('swarm:update'),
('swarm:init'),
('swarm:join'),
('swarm:leave'),
('swarm:unlock'),
('swarm-services:list'),
('swarm-services:read'),
('swarm-services:create'),
('swarm-services:update'),
('swarm-services:delete'),
('swarm-services:logs'),
('swarm-stacks:list'),
('swarm-stacks:read'),
('swarm-stacks:create'),
('swarm-stacks:update'),
('swarm-stacks:delete'),
('swarm-nodes:list'),
('swarm-nodes:read'),
('swarm-nodes:update'),
('swarm-nodes:delete'),
('swarm-nodes:promote'),
('swarm-nodes:demote'),
('swarm-configs:list'),
('swarm-configs:read'),
('swarm-configs:create'),
('swarm-configs:update'),
('swarm-configs:delete'),
('swarm-secrets:list'),
('swarm-secrets:read'),
('swarm-secrets:create'),
('swarm-secrets:update'),
('swarm-secrets:delete'),
('podman:read'),
('podman:autoupdate'),
('podman-pods:list'),
('podman-pods:read'),
('podman-pods:create'),
('podman-pods:delete'),
('podman-pods:prune'),
('podman-pods:start'),
('podman-pods:stop'),
('podman-pods:restart'),
('podman-pods:pause'),
('podman-pods:kill'),
('podman-quadlets:list'),
('podman-quadlets:read'),
('podman-quadlets:create'),
('podman-quadlets:update'),
('podman-quadlets:delete'),
('podman-quadlets:start'),
('podman-quadlets:stop'),
('podman-quadlets:restart'),
('podman-secrets:list'),
('podman-secrets:read'),
('podman-secrets:create'),
('podman-secrets:update'),
('podman-secrets:delete'),
('podman-kube:read'),
('podman-kube:create'),
('podman-kube:delete'),
('gitops:list'),
('gitops:read'),
('gitops:create'),
('gitops:update'),
('gitops:delete'),
('gitops:sync'),
('gitops:lifecycle'),
('gitops:backup'),
('gitops:bidirectional'),
('webhooks:list'),
('webhooks:create'),
('webhooks:update'),
('webhooks:delete'),
('jobs:list'),
('jobs:read'),
('jobs:update'),
('jobs:run'),
('jobs:restart'),
('jobs:retry'),
('jobs:cancel'),
('jobs:ack'),
('notifications:list'),
('notifications:read'),
('notifications:update'),
('notifications:delete'),
('notifications:test'),
('system:read'),
('system:prune'),
('system:upgrade'),
('image-updates:list'),
('image-updates:read'),
('image-updates:check'),
('image-updates:apply'),
('vulnerabilities:list'),
('vulnerabilities:read'),
('vulnerabilities:scan'),
('vulnerabilities:update'),
('build-workspaces:list'),
('build-workspaces:read'),
('build-workspaces:create'),
('build-workspaces:delete'),
('activities:list'),
('activities:read'),
('activities:cancel'),
('activities:delete'),
('environment-settings:read'),
('environment-settings:update');
CREATE TEMP TABLE source_permissions(permission TEXT PRIMARY KEY);
INSERT INTO source_permissions VALUES ('secret-sources:read'),
('secret-sources:manage'),
('secret-sources:use');
UPDATE roles SET permissions = (SELECT jsonb_agg(value) FROM (SELECT value FROM jsonb_array_elements_text(roles.permissions) UNION SELECT permission
FROM source_permissions) AS merged)
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND (SELECT COUNT(DISTINCT value) FROM jsonb_array_elements_text(roles.permissions) WHERE value IN (SELECT permission FROM prior_permissions)) =
(SELECT COUNT(*) FROM prior_permissions);
UPDATE roles SET permissions = permissions || '["secret-sources:read"]'::jsonb
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND (permissions @> '["secret-sources:manage"]'::jsonb OR permissions @> '["secret-sources:use"]'::jsonb)
AND NOT permissions @> '["secret-sources:read"]'::jsonb;
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT gen_random_uuid()::text, admins.api_key_id, source_permissions.permission, NULL, CURRENT_TIMESTAMP
FROM (SELECT api_key_id FROM api_key_permissions WHERE COALESCE(environment_id, '') = '' AND permission IN (SELECT permission FROM prior_permissions)
GROUP BY api_key_id HAVING COUNT(DISTINCT permission) = (SELECT COUNT(*) FROM prior_permissions)) AS admins CROSS JOIN source_permissions
WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = admins.api_key_id AND existing.permission =
source_permissions.permission AND COALESCE(existing.environment_id, '') = '');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT gen_random_uuid()::text, source.api_key_id, 'secret-sources:read', source.environment_id, CURRENT_TIMESTAMP
FROM api_key_permissions AS source WHERE NOT EXISTS (SELECT 1 FROM legacy_secret_schema) AND source.permission IN ('secret-sources:manage','secret-sources:use')
AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = source.api_key_id AND existing.permission =
'secret-sources:read' AND COALESCE(existing.environment_id, '') = COALESCE(source.environment_id, ''))
GROUP BY source.api_key_id, source.environment_id;
DROP TABLE prior_permissions;
DROP TABLE source_permissions;
`
	v129SQLitePermissionsDown = `UPDATE roles SET permissions = (SELECT json_group_array(value) FROM json_each(roles.permissions) WHERE value NOT LIKE 'secret-sources:%');
DELETE FROM api_key_permissions WHERE permission LIKE 'secret-sources:%';`
	v129PostgresPermissionsDown = `UPDATE roles SET permissions = permissions - 'secret-sources:read' - 'secret-sources:manage' - 'secret-sources:use';
DELETE FROM api_key_permissions WHERE permission LIKE 'secret-sources:%';`
	v129Down = `DROP TABLE secret_bindings; DROP TABLE secret_sources;`

	v129SQLiteUniqueAPIKeyIndex   = `SELECT EXISTS (SELECT 1 FROM pragma_index_list('api_keys') WHERE name = 'idx_api_keys_key_hash' AND "unique" = 1)`
	v129PostgresUniqueAPIKeyIndex = `SELECT EXISTS (
		SELECT 1 FROM pg_index
		WHERE indexrelid = to_regclass('idx_api_keys_key_hash') AND indrelid = 'api_keys'::regclass AND indisunique
	)`
	v129PostgresLegacyTimestamps = `SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'image_builds'
		  AND column_name = 'created_at' AND data_type = 'timestamp without time zone'
	)`
)

func init() {
	goose.AddMigrationContext(upSecretSources, run(v129SQLitePermissionsDown+v129Down, v129PostgresPermissionsDown+v129Down))
}

func upSecretSources(ctx context.Context, tx *sql.Tx) error {
	// Fork 3.1.1 used migration 118 for secrets, so Goose may have skipped upstream schema hardening.
	indexQuery := v129SQLiteUniqueAPIKeyIndex
	if Dialect == goose.DialectPostgres {
		indexQuery = v129PostgresUniqueAPIKeyIndex
	}
	var unique bool
	if err := tx.QueryRowContext(ctx, indexQuery).Scan(&unique); err != nil {
		return err
	}
	if !unique {
		if _, err := tx.ExecContext(ctx, v118SQLiteUp); err != nil {
			return err
		}
	}
	if Dialect == goose.DialectPostgres {
		var legacyTimestamps bool
		if err := tx.QueryRowContext(ctx, v129PostgresLegacyTimestamps).Scan(&legacyTimestamps); err != nil {
			return err
		}
		if legacyTimestamps {
			if _, err := tx.ExecContext(ctx, v118PostgresTimestampsUp); err != nil {
				return err
			}
		}
	}

	// Older fork databases that used version 117 for secrets still need the upstream job grants.
	return run(
		v129SQLiteDetect+v129Up+v129SQLitePermissions+v117SQLiteGrantJobsRunIf("WHERE "+legacySecretSchema+" AND ")+dropLegacySecretSchema,
		v129PostgresDetect+v129Up+v129PostgresPermissions+v117PostgresGrantJobsRunIf("WHERE "+legacySecretSchema+" AND ")+dropLegacySecretSchema,
	)(ctx, tx)
}
