package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

const (
	// Fork databases recorded version 118 before the upstream schema hardening.
	v147PostgresRepair = `
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'image_builds'
          AND column_name = 'created_at' AND data_type = 'timestamp without time zone'
    ) THEN
` + v118PostgresUp + `
    END IF;
END;
$$;
`

	legacySecretSchema     = "EXISTS (SELECT 1 FROM legacy_secret_schema)"
	dropLegacySecretSchema = "DROP TABLE legacy_secret_schema;"
	v147SQLiteDetect       = `CREATE TEMP TABLE legacy_secret_schema AS SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'secret_sources';
`
	v147PostgresDetect = `CREATE TEMP TABLE legacy_secret_schema AS SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'secret_sources';
`
	v147Up = `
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
	v147SQLitePermissions = `
CREATE TEMP TABLE prior_permissions(permission TEXT PRIMARY KEY);
INSERT INTO prior_permissions SELECT value FROM json_each('` + v135PriorPermissions + `')
UNION SELECT value FROM json_each('` + v135ProviderPermissions + `');
CREATE TEMP TABLE source_permissions(permission TEXT PRIMARY KEY);
INSERT INTO source_permissions VALUES ('secret-sources:read'),
('secret-sources:manage'),
('secret-sources:use');
UPDATE roles SET permissions = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(roles.permissions) UNION SELECT permission FROM source_permissions))
WHERE (SELECT COUNT(DISTINCT value) FROM json_each(roles.permissions) WHERE value IN (SELECT permission FROM prior_permissions)) =
(SELECT COUNT(*) FROM prior_permissions);
UPDATE roles SET permissions = json_insert(permissions, '$[#]', 'secret-sources:read')
WHERE EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value IN ('secret-sources:manage','secret-sources:use'))
AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'secret-sources:read');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' || substr(hex(randomblob(2)), 2) || '-' || substr('89ab', 1 + (abs(random()) %
4), 1) || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))), admins.api_key_id, source_permissions.permission, NULL, CURRENT_TIMESTAMP
FROM (SELECT api_key_id FROM api_key_permissions WHERE COALESCE(environment_id, '') = '' AND permission IN (SELECT permission FROM prior_permissions)
GROUP BY api_key_id HAVING COUNT(DISTINCT permission) = (SELECT COUNT(*) FROM prior_permissions)) AS admins CROSS JOIN source_permissions
WHERE NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = admins.api_key_id AND existing.permission =
source_permissions.permission AND COALESCE(existing.environment_id, '') = '');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' || substr(hex(randomblob(2)), 2) || '-' || substr('89ab', 1 + (abs(random()) %
4), 1) || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))), source.api_key_id, 'secret-sources:read', source.environment_id,
CURRENT_TIMESTAMP
FROM api_key_permissions AS source WHERE source.permission IN ('secret-sources:manage','secret-sources:use')
AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = source.api_key_id AND existing.permission =
'secret-sources:read' AND COALESCE(existing.environment_id, '') = COALESCE(source.environment_id, ''))
GROUP BY source.api_key_id, source.environment_id;
DROP TABLE prior_permissions;
DROP TABLE source_permissions;
`
	v147PostgresPermissions = `
CREATE TEMP TABLE prior_permissions(permission TEXT PRIMARY KEY);
INSERT INTO prior_permissions SELECT value FROM jsonb_array_elements_text('` + v135PriorPermissions + `'::jsonb)
UNION SELECT value FROM jsonb_array_elements_text('` + v135ProviderPermissions + `'::jsonb);
CREATE TEMP TABLE source_permissions(permission TEXT PRIMARY KEY);
INSERT INTO source_permissions VALUES ('secret-sources:read'),
('secret-sources:manage'),
('secret-sources:use');
UPDATE roles SET permissions = (SELECT jsonb_agg(value) FROM (SELECT value FROM jsonb_array_elements_text(roles.permissions) UNION SELECT permission
FROM source_permissions) AS merged)
WHERE (SELECT COUNT(DISTINCT value) FROM jsonb_array_elements_text(roles.permissions) WHERE value IN (SELECT permission FROM prior_permissions)) =
(SELECT COUNT(*) FROM prior_permissions);
UPDATE roles SET permissions = permissions || '["secret-sources:read"]'::jsonb
WHERE (permissions @> '["secret-sources:manage"]'::jsonb OR permissions @> '["secret-sources:use"]'::jsonb)
AND NOT permissions @> '["secret-sources:read"]'::jsonb;
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT gen_random_uuid()::text, admins.api_key_id, source_permissions.permission, NULL, CURRENT_TIMESTAMP
FROM (SELECT api_key_id FROM api_key_permissions WHERE COALESCE(environment_id, '') = '' AND permission IN (SELECT permission FROM prior_permissions)
GROUP BY api_key_id HAVING COUNT(DISTINCT permission) = (SELECT COUNT(*) FROM prior_permissions)) AS admins CROSS JOIN source_permissions
WHERE NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = admins.api_key_id AND existing.permission =
source_permissions.permission AND COALESCE(existing.environment_id, '') = '');
INSERT INTO api_key_permissions(id, api_key_id, permission, environment_id, created_at)
SELECT gen_random_uuid()::text, source.api_key_id, 'secret-sources:read', source.environment_id, CURRENT_TIMESTAMP
FROM api_key_permissions AS source WHERE source.permission IN ('secret-sources:manage','secret-sources:use')
AND NOT EXISTS (SELECT 1 FROM api_key_permissions AS existing WHERE existing.api_key_id = source.api_key_id AND existing.permission =
'secret-sources:read' AND COALESCE(existing.environment_id, '') = COALESCE(source.environment_id, ''))
GROUP BY source.api_key_id, source.environment_id;
DROP TABLE prior_permissions;
DROP TABLE source_permissions;
`
	v147SQLitePermissionsDown = `UPDATE roles SET permissions = (SELECT json_group_array(value) FROM json_each(roles.permissions) WHERE value NOT LIKE 'secret-sources:%');
DELETE FROM api_key_permissions WHERE permission LIKE 'secret-sources:%';`
	v147PostgresPermissionsDown = `UPDATE roles SET permissions = permissions - 'secret-sources:read' - 'secret-sources:manage' - 'secret-sources:use';
DELETE FROM api_key_permissions WHERE permission LIKE 'secret-sources:%';`
	v147Down = `DROP TABLE secret_bindings; DROP TABLE secret_sources;`

	v147SQLiteHasRedeployPolicy   = `SELECT EXISTS (SELECT 1 FROM pragma_table_info('gitops_syncs') WHERE name = 'redeploy_policy')`
	v147PostgresHasRedeployPolicy = `SELECT EXISTS (SELECT 1 FROM information_schema.columns
 WHERE table_schema = current_schema() AND table_name = 'gitops_syncs' AND column_name = 'redeploy_policy')`
)

func init() {
	goose.AddMigrationContext(upSecretSources, run(v147SQLitePermissionsDown+v147Down, v147PostgresPermissionsDown+v147Down))
}

func upSecretSources(ctx context.Context, tx *sql.Tx) error {
	// The patched v3.2.1 used version 129 for secrets before upstream added the redeploy policy.
	query := v147SQLiteHasRedeployPolicy
	if Dialect == goose.DialectPostgres {
		query = v147PostgresHasRedeployPolicy
	}
	var hasRedeployPolicy bool
	if err := tx.QueryRowContext(ctx, query).Scan(&hasRedeployPolicy); err != nil {
		return err
	}
	if !hasRedeployPolicy {
		if err := run(v129SQLiteUp, v129PostgresUp)(ctx, tx); err != nil {
			return err
		}
	}

	// Patched v3.4.1 recorded version 143 before upstream added the email index.
	// Fork databases that used version 117 for secrets still need the upstream job grants.
	return run(
		v143Up+v118SQLiteUp+v147SQLiteDetect+v147Up+v147SQLitePermissions+v117SQLiteGrantJobsRunIf("WHERE "+legacySecretSchema+" AND ")+dropLegacySecretSchema,
		v143Up+v147PostgresRepair+v147PostgresDetect+v147Up+v147PostgresPermissions+v117PostgresGrantJobsRunIf("WHERE "+legacySecretSchema+" AND ")+dropLegacySecretSchema,
	)(ctx, tx)
}
