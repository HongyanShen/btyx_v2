package database

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
	"time"

	atlas "ariga.io/atlas/sql/schema"
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/migrate"
	_ "baituber.cn/yanxuan/v2/ent/runtime"
	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"baituber.cn/yanxuan/v2/internal/platform/telemetry"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/lib/pq"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
)

//go:embed legacy_operator_grants.sql
var legacyOperatorGrantMigration string

//go:embed legacy_operator_grants.json
var legacyOperatorGrantCatalog string

//go:embed legacy_task_numbers.sql
var legacyTaskNumbers string

//go:embed legacy_counter_names.sql
var legacyCounterNames string

func Open(ctx context.Context, c config.Config) (*sql.DB, *ent.Client, error) {
	db, err := telemetry.OpenPostgres(c.DSN(true))
	if err != nil {
		return nil, nil, err
	}

	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("连接本机 PostgreSQL 失败: %w", err)
	}

	return db, ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db))), nil
}

func Migrate(ctx context.Context, c config.Config) error {
	if !config.SchemaName.MatchString(c.Schema) {
		return fmt.Errorf("invalid schema")
	}

	db, err := telemetry.OpenPostgres(c.DSN(false))
	if err != nil {
		return err
	}

	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}

	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `SELECT pg_advisory_lock(hashtext($1))`, "btyx-migrate:"+c.Schema); err != nil {
		return err
	}

	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, "btyx-migrate:"+c.Schema)
	if _, err = conn.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS "`+c.Schema+`"`); err != nil {
		return err
	}

	legacySoftDeleteTables, err := prepareLegacySoftDeletes(ctx, conn, c.Schema)
	if err != nil {
		return err
	}

	if _, err := conn.ExecContext(ctx, fmt.Sprintf(legacyOperatorGrantMigration, c.Schema, pq.QuoteLiteral(legacyOperatorGrantCatalog))); err != nil {
		return err
	}

	schemaDB, client, err := Open(ctx, c)
	if err != nil {
		return err
	}

	defer client.Close()
	if _, err := schemaDB.ExecContext(ctx, legacyCounterNames); err != nil {
		return err
	}

	if err := migrate.Create(ctx, client.Schema, []*schema.Table{migrate.TaskNumberCountersTable},
		schema.WithHooks(legacyTimeHook(conn, c.Schema))); err != nil {
		return err
	}

	if _, err := schemaDB.ExecContext(ctx, legacyTaskNumbers); err != nil {
		return err
	}

	// Supply an empty account tag list for bindings created before account-level matching.
	if _, err := conn.ExecContext(ctx, "ALTER TABLE IF EXISTS "+pq.QuoteIdentifier(c.Schema)+".distribution_accounts ADD COLUMN IF NOT EXISTS tags jsonb NOT NULL DEFAULT '[]'::jsonb"); err != nil {
		return err
	}

	if err = client.Schema.Create(
		ctx,
		schema.WithDropIndex(true),
		schema.WithDiffHook(keepUnrelatedIndexes),
		schema.WithHooks(legacyTimeHook(conn, c.Schema), userDomainsHook(conn, c.Schema)),
	); err != nil {
		return err
	}

	// Disabled or percentage-only rules have no fixed award to carry forward.
	if _, err := schemaDB.ExecContext(ctx, `
		UPDATE invitations i SET first_order_completed=true WHERE NOT first_order_completed AND EXISTS
		 (SELECT 1 FROM ledger_entries e WHERE e.reference_id=i.invitee_id AND e.user_id=i.inviter_id
		  AND e.business_key LIKE 'invite:video:%' AND e.amount_fen>0);
		UPDATE reward_policies SET rules=(rules - ARRAY['videos','fixed_fen','percent','basis_points','invitee_pays'])
		 || jsonb_build_object('first_order_fen',CASE WHEN (rules->>'videos')::int>0 AND NOT coalesce((rules->>'percent')::boolean,false)
		 THEN coalesce(rules->>'fixed_fen','0') ELSE '0' END) WHERE NOT rules ? 'first_order_fen'
	`); err != nil {
		return err
	}

	// Historical cancellations used the claim date for quotas. The audit stores the actual cancellation instant.
	if _, err := schemaDB.ExecContext(ctx, `
		UPDATE assignments a SET cancel_date = to_char(e.cancelled AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'), quota_key = NULL
		FROM (SELECT reference_id, min(created_at) AS cancelled FROM audit_events
		      WHERE action = 'task.member_cancel' GROUP BY reference_id) e
		WHERE a.id = e.reference_id AND a.member_cancelled AND a.cancel_date IS NULL;
		UPDATE creative_works w SET cancel_date = to_char(e.cancelled AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD')
		FROM (SELECT reference_id, min(created_at) AS cancelled FROM audit_events
		      WHERE action = 'task.member_cancel' GROUP BY reference_id) e
		WHERE w.id = e.reference_id AND w.status = 'cancelled' AND w.cancel_date IS NULL;`); err != nil {
		return err
	}

	// Only previously verified link authors identify the publishing account of a legacy work.
	if _, err := schemaDB.ExecContext(ctx, `
		UPDATE creative_works w SET publishing_accounts = authors.accounts
		FROM (SELECT work_id, jsonb_object_agg(platform, author_account_id) AS accounts
		      FROM creative_links WHERE author_account_id <> '' GROUP BY work_id) authors
		WHERE w.id = authors.work_id AND w.publishing_accounts IS NULL`); err != nil {
		return err
	}

	if err := backfillProjectCodes(ctx, client); err != nil {
		return err
	}

	if err := backfillInviteCodes(ctx, client); err != nil {
		return err
	}

	if err := backfillIdentityReservations(ctx, client, c.EncryptionKey); err != nil {
		return err
	}

	migrator, err := rivermigrate.New(riverdatabasesql.New(schemaDB), &rivermigrate.Config{
		Schema: c.Schema,
		Logger: logging.RiverLogger(ctx),
	})
	if err != nil {
		return err
	}

	if _, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return err
	}

	if err = finishLegacySoftDeletes(ctx, conn, c.Schema, legacySoftDeleteTables); err != nil {
		return err
	}

	// Enforce append-only records at the database boundary as well as in services.
	for _, table := range []string{
		"ledger_entries",
		"creator_months",
		"audit_events",
		"audit_http_responses",
		"task_versions",
		"settlement_lines",
		"settlement_batches",
		"consents",
		"marketing_tag_deletions",
	} {
		statement := fmt.Sprintf(`
CREATE OR REPLACE FUNCTION %[1]s.reject_record_change()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'immutable record: %%', TG_TABLE_NAME;
END $$;

DROP TRIGGER IF EXISTS immutable_record ON %[1]s.%[2]s;

CREATE TRIGGER immutable_record
BEFORE UPDATE OR DELETE ON %[1]s.%[2]s
FOR EACH ROW EXECUTE FUNCTION %[1]s.reject_record_change();
`, c.Schema, table)
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return err
		}
	}

	rewardConstraint := fmt.Sprintf(`
DROP TRIGGER IF EXISTS immutable_credited_reward ON %[1]s.reward_earnings;
CREATE TRIGGER immutable_credited_reward
BEFORE UPDATE OR DELETE ON %[1]s.reward_earnings
FOR EACH ROW WHEN (OLD.batch_id <> '') EXECUTE FUNCTION %[1]s.reject_record_change();
`, c.Schema)
	if _, err := conn.ExecContext(ctx, rewardConstraint); err != nil {
		return err
	}

	walletConstraint := fmt.Sprintf(`
ALTER TABLE %[1]s.wallets DROP CONSTRAINT IF EXISTS wallet_nonnegative;

ALTER TABLE %[1]s.wallets ADD CONSTRAINT wallet_nonnegative
CHECK (
    available_fen >= 0
    AND frozen_fen >= 0
    AND withdrawn_fen >= 0
);
`, c.Schema)

	_, err = conn.ExecContext(ctx, walletConstraint)
	return err
}

func keepUnrelatedIndexes(next schema.Differ) schema.Differ {
	return schema.DiffFunc(func(current, desired *atlas.Schema) ([]atlas.Change, error) {
		changes, err := next.Diff(current, desired)
		if err != nil {
			return nil, err
		}

		for _, change := range changes {
			table, ok := change.(*atlas.ModifyTable)
			if !ok {
				continue
			}

			allowed := table.Changes[:0]
			for _, change := range table.Changes {
				drop, dropping := change.(*atlas.DropIndex)
				if !dropping || retiredIndex(table.T.Name, drop.I.Name) {
					allowed = append(allowed, change)
				}
			}

			table.Changes = allowed
		}

		return changes, nil
	})
}

func retiredIndex(table, name string) bool {
	return table == "creative_works" && name == "creativework_user_id_task_id" ||
		table == "user_enrollments" && name == "user_enrollments_user_id_key" ||
		table == "marketing_tags" && (name == "marketing_tags_name_key" || name == "marketing_tags_key_key") ||
		table == "submissions" && name == "submission_platform_work_key"
}

func DropTest(ctx context.Context, c config.Config) error {
	if !strings.HasPrefix(c.Schema, "btyx_test_") || !config.SchemaName.MatchString(c.Schema) {
		return fmt.Errorf("拒绝清理非测试 schema")
	}

	db, err := sql.Open("postgres", c.DSN(false))
	if err != nil {
		return err
	}

	defer db.Close()
	_, err = db.ExecContext(ctx, `DROP SCHEMA "`+c.Schema+`" CASCADE`)
	return err
}
