// internal/helper/schema.go
package helper

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"

	"charon/config"
	"charon/database"
)

// execInTx runs a DDL block inside a transaction so partial failures roll back
// cleanly rather than leaving the schema in an inconsistent state.
func execInTx(db *sql.DB, stmt string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if _, err := tx.Exec(stmt); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// mustExec applies a required DDL block in a transaction. A failure here means
// the process cannot serve requests, so it aborts startup.
func mustExec(db *sql.DB, stmt, what string) {
	if err := execInTx(db, stmt); err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}

// tryExec applies a best-effort migration. These are safe to skip on a database
// that already has the change, so a failure only warns.
func tryExec(db *sql.DB, stmt, what, okMsg string) {
	if _, err := db.Exec(stmt); err != nil {
		log.Printf("⚠️ Warning: %s: %v", what, err)
		return
	}
	log.Printf("✅ %s", okMsg)
}

func InitCustomSchema() {
	db := database.AppDB

	baseSchema := `
        CREATE TABLE IF NOT EXISTS instances (
            id                  SERIAL PRIMARY KEY,
            instance_id         VARCHAR(255) UNIQUE NOT NULL,
            phone_number        VARCHAR(50),
            jid                 VARCHAR(255),
            status              VARCHAR(50) NOT NULL DEFAULT 'disconnected',
            is_connected        BOOLEAN NOT NULL DEFAULT false,
            name                VARCHAR(255),
            profile_picture     TEXT,
            about               TEXT,
            platform            VARCHAR(50),
            battery_level       INT,
            battery_charging    BOOLEAN,
            qr_code             TEXT,
            qr_expires_at       TIMESTAMP,
            created_at          TIMESTAMP NOT NULL DEFAULT NOW(),
            connected_at        TIMESTAMP,
            disconnected_at     TIMESTAMP,
            last_seen           TIMESTAMP,

            session_data        BYTEA
        );

        CREATE INDEX IF NOT EXISTS idx_instances_instance_id ON instances(instance_id);
        CREATE INDEX IF NOT EXISTS idx_instances_phone_number ON instances(phone_number);
        CREATE INDEX IF NOT EXISTS idx_instances_status ON instances(status);
    `
	mustExec(db, baseSchema, "failed to init base schema")

	alterSchema := `
        ALTER TABLE instances
        ADD COLUMN IF NOT EXISTS circle VARCHAR(255);

        ALTER TABLE instances
        ADD COLUMN IF NOT EXISTS webhook_url TEXT,
        ADD COLUMN IF NOT EXISTS webhook_secret TEXT;

        ALTER TABLE instances
        ADD COLUMN IF NOT EXISTS used BOOLEAN NOT NULL DEFAULT true,
        ADD COLUMN IF NOT EXISTS description TEXT;

        CREATE INDEX IF NOT EXISTS idx_instances_circle ON instances(circle);
        CREATE INDEX IF NOT EXISTS idx_instances_used ON instances(used);
    `
	mustExec(db, alterSchema, "failed to alter schema")

	// WhatsApp Warming System Schema
	warmingSchema := `
        -- =====================================================
        -- Table: warming_scripts
        -- Purpose: Header/template for conversation scripts
        -- =====================================================
        CREATE TABLE IF NOT EXISTS warming_scripts (
            id              SERIAL PRIMARY KEY,
            title           VARCHAR(255) NOT NULL,
            description     TEXT,
            category        VARCHAR(100),
            created_at      TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW(),
            updated_at      TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW()
        );

        COMMENT ON TABLE warming_scripts IS 'Header/template for warming conversation scripts';
        COMMENT ON COLUMN warming_scripts.title IS 'Script title, e.g.: Motorcycle Buy-Sell Conversation';
        COMMENT ON COLUMN warming_scripts.description IS 'Brief description of the script';
        COMMENT ON COLUMN warming_scripts.category IS 'Script category for grouping, e.g.: casual, business';

        -- =====================================================
        -- Table: warming_script_lines
        -- Purpose: Conversation dialog sequence for each script
        -- =====================================================
        CREATE TABLE IF NOT EXISTS warming_script_lines (
            id                      SERIAL PRIMARY KEY,
            script_id               INT NOT NULL,
            sequence_order          INT NOT NULL,
            actor_role              VARCHAR(20) NOT NULL CHECK (actor_role IN ('ACTOR_A', 'ACTOR_B')),
            message_content         TEXT NOT NULL,
            typing_duration_sec     INT NOT NULL DEFAULT 3,
            created_at              TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW(),
            
            CONSTRAINT fk_lines_script 
                FOREIGN KEY (script_id) 
                REFERENCES warming_scripts(id) 
                ON DELETE CASCADE,
            
            CONSTRAINT unique_script_sequence 
                UNIQUE (script_id, sequence_order)
        );

        COMMENT ON TABLE warming_script_lines IS 'Conversation dialog sequence for each script';
        COMMENT ON COLUMN warming_script_lines.script_id IS 'Reference to warming_scripts';
        COMMENT ON COLUMN warming_script_lines.sequence_order IS 'Dialog sequence order (1, 2, 3, ...)';
        COMMENT ON COLUMN warming_script_lines.actor_role IS 'Actor role: ACTOR_A (sender) or ACTOR_B (receiver)';
        COMMENT ON COLUMN warming_script_lines.message_content IS 'Spintax formatted text, e.g.: {Hello|Morning}, is the item {ready|available}?';
        COMMENT ON COLUMN warming_script_lines.typing_duration_sec IS 'Simulated duration of "typing..." indicator before message is sent';

        CREATE INDEX IF NOT EXISTS idx_script_lines_script_id ON warming_script_lines(script_id);
        CREATE INDEX IF NOT EXISTS idx_script_lines_script_sequence ON warming_script_lines(script_id, sequence_order);

        -- =====================================================
        -- Table: warming_rooms
        -- Purpose: Execution container that pairs 2 instances
        -- =====================================================
        CREATE TABLE IF NOT EXISTS warming_rooms (
            id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
            name                    VARCHAR(255) NOT NULL,
            sender_instance_id      VARCHAR(255) NOT NULL,
            receiver_instance_id    VARCHAR(255) NOT NULL,
            script_id               INT NOT NULL,
            current_sequence        INT NOT NULL DEFAULT 0,
            status                  VARCHAR(20) NOT NULL DEFAULT 'STOPPED' 
                                    CHECK (status IN ('STOPPED', 'ACTIVE', 'PAUSED', 'FINISHED')),
            interval_min_seconds    INT NOT NULL DEFAULT 5,
            interval_max_seconds    INT NOT NULL DEFAULT 15,
            next_run_at             TIMESTAMP(6) WITH TIME ZONE,
            last_run_at             TIMESTAMP(6) WITH TIME ZONE,
            created_at              TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW(),
            
            CONSTRAINT fk_rooms_script 
                FOREIGN KEY (script_id) 
                REFERENCES warming_scripts(id) 
                ON DELETE RESTRICT,
            
            CONSTRAINT check_interval_range 
                CHECK (interval_max_seconds >= interval_min_seconds)
        );

        COMMENT ON TABLE warming_rooms IS 'Execution container that pairs 2 instances to run a specific script';
        COMMENT ON COLUMN warming_rooms.id IS 'UUID for room ID';
        COMMENT ON COLUMN warming_rooms.name IS 'Room name for easy identification';
        COMMENT ON COLUMN warming_rooms.sender_instance_id IS 'Sender instance ID (ACTOR_A)';
        COMMENT ON COLUMN warming_rooms.receiver_instance_id IS 'Receiver instance ID (ACTOR_B)';
        COMMENT ON COLUMN warming_rooms.script_id IS 'Reference to warming_scripts to be executed';
        COMMENT ON COLUMN warming_rooms.current_sequence IS 'Last executed sequence (for resuming)';
        COMMENT ON COLUMN warming_rooms.status IS 'Status room: STOPPED, ACTIVE, PAUSED, FINISHED';
        COMMENT ON COLUMN warming_rooms.interval_min_seconds IS 'Minimum interval between messages (seconds)';
        COMMENT ON COLUMN warming_rooms.interval_max_seconds IS 'Maximum interval between messages (seconds)';
        COMMENT ON COLUMN warming_rooms.next_run_at IS 'Next scheduled execution time (important for Cron/Worker)';

        -- Indexes for worker query performance
        CREATE INDEX IF NOT EXISTS idx_rooms_status ON warming_rooms(status);
        CREATE INDEX IF NOT EXISTS idx_rooms_next_run ON warming_rooms(next_run_at);
        
        -- Composite index for worker query: WHERE status = 'ACTIVE' AND next_run_at <= NOW()
        CREATE INDEX IF NOT EXISTS idx_rooms_status_next_run ON warming_rooms(status, next_run_at);
        
        CREATE INDEX IF NOT EXISTS idx_rooms_script_id ON warming_rooms(script_id);
        CREATE INDEX IF NOT EXISTS idx_rooms_sender_instance ON warming_rooms(sender_instance_id);
        CREATE INDEX IF NOT EXISTS idx_rooms_receiver_instance ON warming_rooms(receiver_instance_id);

        -- =====================================================
        -- Table: warming_logs
        -- Purpose: Warming execution history for audit trail
        -- =====================================================
        CREATE TABLE IF NOT EXISTS warming_logs (
            id                      BIGSERIAL PRIMARY KEY,
            room_id                 UUID NOT NULL,
            script_line_id          INT,
            sender_instance_id      VARCHAR(255) NOT NULL,
            receiver_instance_id    VARCHAR(255) NOT NULL,
            message_content         TEXT NOT NULL,
            status                  VARCHAR(20) NOT NULL CHECK (status IN ('SUCCESS', 'FAILED')),
            error_message           TEXT,
            executed_at             TIMESTAMP(6) WITH TIME ZONE NOT NULL DEFAULT NOW(),
            
            CONSTRAINT fk_logs_room 
                FOREIGN KEY (room_id) 
                REFERENCES warming_rooms(id) 
                ON DELETE CASCADE,
            
            CONSTRAINT fk_logs_script_line 
                FOREIGN KEY (script_line_id) 
                REFERENCES warming_script_lines(id) 
                ON DELETE SET NULL
        );

        COMMENT ON TABLE warming_logs IS 'Warming execution history for audit trail and debugging';
        COMMENT ON COLUMN warming_logs.room_id IS 'Reference to the room that performed the execution';
        COMMENT ON COLUMN warming_logs.script_line_id IS 'Reference to the script line that was executed (nullable if the line has been deleted)';
        COMMENT ON COLUMN warming_logs.sender_instance_id IS 'Sender ID snapshot at execution time';
        COMMENT ON COLUMN warming_logs.receiver_instance_id IS 'Receiver ID snapshot at execution time';
        COMMENT ON COLUMN warming_logs.message_content IS 'Final message that was sent (Spintax render result)';
        COMMENT ON COLUMN warming_logs.status IS 'Execution status: SUCCESS or FAILED';
        COMMENT ON COLUMN warming_logs.error_message IS 'Error details if status is FAILED';

        -- Indexes for history query and monitoring
        CREATE INDEX IF NOT EXISTS idx_logs_room_id ON warming_logs(room_id);
        CREATE INDEX IF NOT EXISTS idx_logs_executed_at ON warming_logs(executed_at);
        CREATE INDEX IF NOT EXISTS idx_logs_status ON warming_logs(status);
        
        -- Composite index for monitoring query: WHERE room_id = ? ORDER BY executed_at DESC
        CREATE INDEX IF NOT EXISTS idx_logs_room_executed ON warming_logs(room_id, executed_at DESC);
    `
	mustExec(db, warmingSchema, "failed to init warming schema")

	// Add send_real_message column if not exists (migration for existing tables)
	alterWarmingSchema := `
		ALTER TABLE warming_rooms 
		ADD COLUMN IF NOT EXISTS send_real_message BOOLEAN NOT NULL DEFAULT false;

		COMMENT ON COLUMN warming_rooms.send_real_message IS 'true = send real WA message, false = simulation only (dry-run mode)';
		
		-- HUMAN_VS_BOT feature columns
		ALTER TABLE warming_rooms
		ADD COLUMN IF NOT EXISTS room_type VARCHAR(20) NOT NULL DEFAULT 'BOT_VS_BOT'
			CHECK (room_type IN ('BOT_VS_BOT', 'HUMAN_VS_BOT')),
		ADD COLUMN IF NOT EXISTS whitelisted_number VARCHAR(50),
		ADD COLUMN IF NOT EXISTS reply_delay_min INT NOT NULL DEFAULT 10,
		ADD COLUMN IF NOT EXISTS reply_delay_max INT NOT NULL DEFAULT 60;
		
		COMMENT ON COLUMN warming_rooms.room_type IS 'BOT_VS_BOT: automated script exchange, HUMAN_VS_BOT: auto-reply to human';
		COMMENT ON COLUMN warming_rooms.whitelisted_number IS 'Number allowed to trigger auto-reply, in bare E.164 form without a leading + (any country), or a raw LID when LID-to-phone resolution failed';
		COMMENT ON COLUMN warming_rooms.reply_delay_min IS 'Minimum delay in seconds before replying (HUMAN_VS_BOT mode)';
		COMMENT ON COLUMN warming_rooms.reply_delay_max IS 'Maximum delay in seconds before replying (HUMAN_VS_BOT mode)';
		
		-- Indexes for HUMAN_VS_BOT queries
		CREATE INDEX IF NOT EXISTS idx_rooms_type ON warming_rooms(room_type);
		CREATE INDEX IF NOT EXISTS idx_rooms_whitelist ON warming_rooms(whitelisted_number);
	`
	mustExec(db, alterWarmingSchema, "failed to alter warming schema")

	// Warming Templates (Dynamic Templates)
	templatesSchema := `
		CREATE TABLE IF NOT EXISTS warming_templates (
			id SERIAL PRIMARY KEY,
			category VARCHAR(100) NOT NULL,
			name VARCHAR(255) NOT NULL,
			structure JSONB NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_warming_templates_category ON warming_templates(category);
		COMMENT ON TABLE warming_templates IS 'Dynamic conversation templates for auto-generating dialog';
		COMMENT ON COLUMN warming_templates.category IS 'Template category: casual, business, customer_service';
		COMMENT ON COLUMN warming_templates.structure IS 'JSON array of dialog lines with message options';
	`
	mustExec(db, templatesSchema, "failed to create warming_templates table")

	// Auto-seed initial templates if table is empty
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM warming_templates").Scan(&count); err != nil {
		log.Printf("Warning: failed to check warming_templates count: %v", err)
	} else if count == 0 {
		log.Println("Seeding initial warming templates...")
		seedInitialTemplates(db)
	}

	// Older versions installed templates without messageType, which the API requires in
	// every line of an update.
	tryExec(db, `
		UPDATE warming_templates t SET structure = (
			SELECT jsonb_agg('{"messageType": "STATEMENT"}' || line ORDER BY position)
			FROM jsonb_array_elements(t.structure) WITH ORDINALITY AS lines(line, position)
		)
		WHERE EXISTS (
			SELECT 1 FROM jsonb_array_elements(CASE jsonb_typeof(t.structure) WHEN 'array' THEN t.structure ELSE '[]' END) line
			WHERE jsonb_typeof(line) = 'object' AND NOT line ? 'messageType'
		)
	`, "Could not complete the lines of old warming templates", "Lines of old warming templates checked")

	// Add AI configuration fields to warming_rooms (if not exists)
	tryExec(db, `
		ALTER TABLE warming_rooms 
		ADD COLUMN IF NOT EXISTS ai_enabled BOOLEAN DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS ai_provider VARCHAR(20) DEFAULT 'gemini',
		ADD COLUMN IF NOT EXISTS ai_model VARCHAR(50) DEFAULT 'gemini-flash-latest',
		ADD COLUMN IF NOT EXISTS ai_system_prompt TEXT DEFAULT 'You are a helpful customer service assistant. Be friendly, concise, and professional.',
		ADD COLUMN IF NOT EXISTS ai_temperature DECIMAL(3,2) DEFAULT 0.7,
		ADD COLUMN IF NOT EXISTS ai_max_tokens INT DEFAULT 150,
		ADD COLUMN IF NOT EXISTS fallback_to_script BOOLEAN DEFAULT TRUE
	`, "Could not add AI fields to warming_rooms", "AI configuration fields added to warming_rooms")

	// Older versions stored any provider and always asked Gemini.
	tryExec(db, `UPDATE warming_rooms SET ai_provider = 'gemini' WHERE ai_provider IS DISTINCT FROM 'gemini'`,
		"Could not correct the AI provider of warming rooms", "AI provider of warming rooms checked")

	// Add sender_type field to warming_logs for AI context tracking
	tryExec(db, `
		ALTER TABLE warming_logs 
		ADD COLUMN IF NOT EXISTS sender_type VARCHAR(10) DEFAULT 'bot'
	`, "Could not add sender_type to warming_logs", "sender_type field added to warming_logs (for AI context)")

	// =====================================================
	// USER MANAGEMENT SYSTEM SCHEMA (MUST BE BEFORE RBAC)
	// =====================================================
	userManagementSchema := `
		-- =====================================================
		-- Table: users
		-- Purpose: User accounts for authentication & authorization
		-- =====================================================
		CREATE TABLE IF NOT EXISTS users (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			email VARCHAR(255) UNIQUE NOT NULL,
			password_hash VARCHAR(255),  -- Nullable for OAuth users
			full_name VARCHAR(100),
			avatar_url VARCHAR(500),  -- Profile picture from OAuth provider
			auth_provider VARCHAR(20) NOT NULL DEFAULT 'local',  -- 'local' or 'google'
			oauth_provider_id VARCHAR(255),  -- Google user ID
			role VARCHAR(20) NOT NULL DEFAULT 'user',
			is_active BOOLEAN DEFAULT true,
			email_verified BOOLEAN DEFAULT false,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			last_login_at TIMESTAMP WITH TIME ZONE,
			CONSTRAINT chk_role CHECK (role IN ('admin', 'user', 'viewer')),
			CONSTRAINT chk_auth_provider CHECK (auth_provider IN ('local', 'google'))
		);

		CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
		CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
		CREATE INDEX IF NOT EXISTS idx_users_role ON users(role);
		CREATE INDEX IF NOT EXISTS idx_users_auth_provider ON users(auth_provider);
		CREATE INDEX IF NOT EXISTS idx_users_oauth_provider_id ON users(oauth_provider_id);

		COMMENT ON TABLE users IS 'User accounts for authentication and authorization';
		COMMENT ON COLUMN users.username IS 'Unique username for login';
		COMMENT ON COLUMN users.email IS 'Unique email address';
		COMMENT ON COLUMN users.password_hash IS 'Bcrypt hashed password (NULL for OAuth users)';
		COMMENT ON COLUMN users.auth_provider IS 'Authentication provider: local (password) or google (OAuth)';
		COMMENT ON COLUMN users.oauth_provider_id IS 'External provider user ID (e.g., Google user ID)';
		COMMENT ON COLUMN users.role IS 'User role: admin (full access), user (standard), viewer (read-only)';

		-- =====================================================
		-- Table: user_instances
		-- Purpose: User-instance access control (Admin/User model)
		-- =====================================================
		CREATE TABLE IF NOT EXISTS user_instances (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			instance_id VARCHAR(255) NOT NULL REFERENCES instances(instance_id) ON DELETE CASCADE,
			permission_level VARCHAR(20) NOT NULL DEFAULT 'access',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			UNIQUE(user_id, instance_id)
		);

		CREATE INDEX IF NOT EXISTS idx_user_instances_user_id ON user_instances(user_id);
		CREATE INDEX IF NOT EXISTS idx_user_instances_instance_id ON user_instances(instance_id);

		COMMENT ON TABLE user_instances IS 'User-instance access control (presence = authorized)';
		COMMENT ON COLUMN user_instances.permission_level IS 'Legacy field, not used for authorization (kept for compatibility)';

		-- =====================================================
		-- Table: audit_logs
		-- Purpose: Audit trail for security and compliance
		-- =====================================================
		CREATE TABLE IF NOT EXISTS audit_logs (
			id BIGSERIAL PRIMARY KEY,
			user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
			action VARCHAR(50) NOT NULL,
			resource_type VARCHAR(50),
			resource_id VARCHAR(255),
			details JSONB,
			ip_address VARCHAR(45),
			user_agent TEXT,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
		);

		CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON audit_logs(user_id);
		CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs(action);
		CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at);
		CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON audit_logs(resource_type, resource_id);

		COMMENT ON TABLE audit_logs IS 'Audit trail for all sensitive user actions';
		COMMENT ON COLUMN audit_logs.action IS 'Action performed: user.login, user.register, instance.create, message.send, etc.';
		COMMENT ON COLUMN audit_logs.details IS 'Additional context as JSON';
	`
	mustExec(db, userManagementSchema, "failed to init user management schema")

	// Add created_by column to instances table (for user-instance relationship)
	alterInstancesSchema := `
		ALTER TABLE instances
		ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;

		CREATE INDEX IF NOT EXISTS idx_instances_created_by ON instances(created_by);

		COMMENT ON COLUMN instances.created_by IS 'User ID who created this instance';
	`
	tryExec(db, alterInstancesSchema, "Could not add created_by to instances", "created_by field added to instances table")

	// =====================================================
	// SYSTEM SETTINGS TABLE
	// =====================================================
	systemSettingsSchema := `
		CREATE TABLE IF NOT EXISTS system_settings (
			id SERIAL PRIMARY KEY,
			key VARCHAR(100) UNIQUE NOT NULL,
			value JSONB NOT NULL,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
		);

		CREATE INDEX IF NOT EXISTS idx_system_settings_key ON system_settings(key);
		
		COMMENT ON TABLE system_settings IS 'Global system settings and configurations';
	`
	tryExec(db, systemSettingsSchema, "Could not create system_settings table", "System settings table created successfully")

	// Once: until now a stored 0 meant "use the default", because a room that was
	// created without a temperature got 0. Now 0 means 0.
	if _, err := db.Exec(`
		WITH claimed AS (
			INSERT INTO system_settings (key, value) VALUES ('ai_temperature_zero_v1', 'true')
			ON CONFLICT (key) DO NOTHING RETURNING id
		)
		UPDATE warming_rooms SET ai_temperature = $1
		WHERE ai_temperature = 0 AND EXISTS (SELECT 1 FROM claimed)
	`, config.AIDefaultTemperature); err != nil {
		log.Printf("⚠️ Warning: Could not set the temperature of old warming rooms: %v", err)
	}

	log.Println("✅ User management schema created successfully")

	// =====================================================
	// CLEANUP: drop dead JWT-era tables (refresh_tokens, token_blacklist, ws_tickets)
	// =====================================================
	dropLegacyAuthTables := `
		DROP TABLE IF EXISTS refresh_tokens CASCADE;
		DROP TABLE IF EXISTS token_blacklist CASCADE;
		DROP TABLE IF EXISTS ws_tickets CASCADE;
	`
	tryExec(db, dropLegacyAuthTables, "Could not drop legacy auth tables", "Legacy JWT tables cleanup completed")

	// =====================================================
	// AUTH SESSIONS TABLE (cookie-based session auth)
	// =====================================================
	authSessionsSchema := `
		CREATE TABLE IF NOT EXISTS sessions (
			id BIGSERIAL PRIMARY KEY,
			session_id VARCHAR(64) UNIQUE NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			username VARCHAR(100) NOT NULL,
			role VARCHAR(20) NOT NULL,
			ip_address VARCHAR(45),
			user_agent TEXT,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
			absolute_expires_at TIMESTAMP WITH TIME ZONE,
			last_active_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
		);
		ALTER TABLE sessions ADD COLUMN IF NOT EXISTS absolute_expires_at TIMESTAMP WITH TIME ZONE;
		ALTER TABLE sessions ADD COLUMN IF NOT EXISTS sso_issuer TEXT;
		ALTER TABLE sessions ADD COLUMN IF NOT EXISTS sso_session_id TEXT;
		ALTER TABLE sessions ADD COLUMN IF NOT EXISTS sso_id_token TEXT;
		CREATE INDEX IF NOT EXISTS idx_sessions_session_id ON sessions(session_id);
		CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
		CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);
	`
	tryExec(db, authSessionsSchema, "Could not create sessions table", "Auth sessions table created successfully")

	// Add created_by columns to warming tables for RBAC (NOW users table exists)
	tryExec(db, `
		-- Add created_by to warming_scripts
		ALTER TABLE warming_scripts 
		ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
		
		CREATE INDEX IF NOT EXISTS idx_warming_scripts_created_by ON warming_scripts(created_by);
		COMMENT ON COLUMN warming_scripts.created_by IS 'User ID who created this script';

		-- Add created_by to warming_templates
		ALTER TABLE warming_templates 
		ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
		
		CREATE INDEX IF NOT EXISTS idx_warming_templates_created_by ON warming_templates(created_by);
		COMMENT ON COLUMN warming_templates.created_by IS 'User ID who created this template';

		-- A name belongs to its owner. Shared templates have no owner and count as 0.
		ALTER TABLE warming_templates DROP CONSTRAINT IF EXISTS unique_category_name;
		CREATE UNIQUE INDEX IF NOT EXISTS unique_category_name_per_owner ON warming_templates (COALESCE(created_by, 0), category, name);

		-- Add created_by to warming_rooms
		ALTER TABLE warming_rooms 
		ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
		
		CREATE INDEX IF NOT EXISTS idx_warming_rooms_created_by ON warming_rooms(created_by);
		COMMENT ON COLUMN warming_rooms.created_by IS 'User ID who created this room';

		-- Add created_by to warming_logs
		ALTER TABLE warming_logs 
		ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
		
		CREATE INDEX IF NOT EXISTS idx_warming_logs_created_by ON warming_logs(created_by);
		COMMENT ON COLUMN warming_logs.created_by IS 'User ID who owns the room that generated this log';
	`, "Could not add created_by to warming tables", "created_by field added to warming tables for RBAC")

	// One active HUMAN_VS_BOT room answers a number on a WhatsApp account. The old
	// index covered all accounts, so one user blocked the number for the others.
	tryExec(db, `
		CREATE UNIQUE INDEX IF NOT EXISTS idx_unique_active_human_room_per_instance
		ON warming_rooms (sender_instance_id, whitelisted_number)
		WHERE status = 'ACTIVE' AND room_type = 'HUMAN_VS_BOT' AND whitelisted_number IS NOT NULL;

		DROP INDEX IF EXISTS idx_unique_active_human_room;
	`, "Could not create unique index for whitelisted_number", "Unique constraint added: One active HUMAN_VS_BOT room per whitelisted number and instance")

	// Wrong passwords of each client. They replace users.failed_login_count and
	// users.locked_until, which let anybody lock an account for its owner. An older
	// database keeps these columns, but nothing uses them.
	tryExec(db, `
		CREATE TABLE IF NOT EXISTS login_failures (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client VARCHAR(64) NOT NULL,
			failures INTEGER NOT NULL,
			expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
			PRIMARY KEY (user_id, client)
		);
	`, "Could not create login_failures table", "User management schema created successfully")

	// Single sign-on. An issuer and its user ID together name one person. The check is
	// replaced once, because CREATE TABLE changes nothing on an older database.
	tryExec(db, `
		ALTER TABLE users ADD COLUMN IF NOT EXISTS oauth_issuer TEXT;
		CREATE UNIQUE INDEX IF NOT EXISTS idx_users_sso_identity ON users(oauth_issuer, oauth_provider_id);
		DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1 FROM pg_constraint
				WHERE conrelid = 'users'::regclass AND conname = 'chk_auth_provider' AND pg_get_constraintdef(oid) LIKE '%oidc%'
			) THEN
				ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_auth_provider;
				ALTER TABLE users ADD CONSTRAINT chk_auth_provider CHECK (auth_provider IN ('local', 'google', 'oidc'));
			END IF;
		END $$;
		COMMENT ON COLUMN users.auth_provider IS 'local: has a password. oidc: created by SSO, without a password';
		COMMENT ON COLUMN users.oauth_provider_id IS 'ID of the user at the SSO provider in oauth_issuer';
	`, "Could not prepare the users table for SSO", "SSO columns ensured")

	// Webhook deliveries without a result. Package webhooks reads and deletes them.
	tryExec(db, `
		CREATE TABLE IF NOT EXISTS webhook_deliveries (
			id BIGSERIAL PRIMARY KEY,
			kind VARCHAR(20) NOT NULL,
			source VARCHAR(255) NOT NULL,
			body TEXT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			held_until TIMESTAMP WITH TIME ZONE NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_due ON webhook_deliveries(kind, held_until);
	`, "Could not create webhook_deliveries table", "Webhook deliveries table ensured")

	// Per-user phone region preference. It only preselects the country in the
	// web phone field; the parser uses the deployment-wide value.
	tryExec(db, `
		ALTER TABLE users
		ADD COLUMN IF NOT EXISTS phone_default_region VARCHAR(2);

		COMMENT ON COLUMN users.phone_default_region IS 'ISO 3166-1 alpha-2 code preselected in the web phone field. NULL means follow the system default.';
	`, "Could not add phone_default_region to users", "Per-user phone region column ensured")

	// =====================================================
	// WORKER BLAST OUTBOX SCHEMA
	// =====================================================
	workerConfigSchema := `
		CREATE TABLE IF NOT EXISTS outbox_worker_config (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			worker_name VARCHAR(100) NOT NULL,
			circle VARCHAR(255) NOT NULL,
			application VARCHAR(100) NOT NULL,
			message_type VARCHAR(20) DEFAULT 'direct' NOT NULL CHECK (message_type IN ('direct', 'group')),
			interval_seconds INTEGER DEFAULT 10 NOT NULL,
			enabled BOOLEAN DEFAULT true NOT NULL,
			webhook_url VARCHAR(255),
			webhook_secret VARCHAR(255),
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			CONSTRAINT unique_user_worker UNIQUE (user_id, worker_name)
		);

		CREATE INDEX IF NOT EXISTS idx_worker_config_user_id ON outbox_worker_config(user_id);
		CREATE INDEX IF NOT EXISTS idx_worker_config_circle ON outbox_worker_config(circle);
		CREATE INDEX IF NOT EXISTS idx_worker_config_enabled ON outbox_worker_config(enabled);
		CREATE INDEX IF NOT EXISTS idx_worker_config_application ON outbox_worker_config(application);

		COMMENT ON TABLE outbox_worker_config IS 'Database-driven worker configuration for dynamic blast outbox processing';
	`
	tryExec(db, workerConfigSchema, "Could not create outbox_worker_config table", "Worker blast outbox configuration table ensured")

	// As long as the circle of an instance.
	tryExec(db, `ALTER TABLE outbox_worker_config ALTER COLUMN circle TYPE VARCHAR(255)`,
		"Could not widen the circle of outbox_worker_config", "Circle of outbox_worker_config holds 255 characters")

	// Nothing read this table and it only grew. The log of the worker has the same lines.
	tryExec(db, `DROP TABLE IF EXISTS worker_system_logs`,
		"Could not drop the unused table worker_system_logs", "Unused table worker_system_logs removed")

	log.Println("✅ Worker blast outbox configuration schema finalized")

	// =====================================================
	// ADDING MISSING COLUMNS (FOR EXISTING TABLES)
	// =====================================================
	// Postgres doesn't have "ADD COLUMN IF NOT EXISTS" directly in older versions,
	// so we use a DO block for safety.
	addColumnLogic := `
		DO $$ 
		BEGIN 
			BEGIN
				ALTER TABLE outbox_worker_config ADD COLUMN webhook_url VARCHAR(255);
			EXCEPTION
				WHEN duplicate_column THEN RAISE NOTICE 'column webhook_url already exists, skipping';
			END;
			BEGIN
				ALTER TABLE outbox_worker_config ADD COLUMN webhook_secret VARCHAR(255);
			EXCEPTION
				WHEN duplicate_column THEN RAISE NOTICE 'column webhook_secret already exists, skipping';
			END;
			BEGIN
				ALTER TABLE outbox_worker_config ADD COLUMN allow_media BOOLEAN DEFAULT false NOT NULL;
			EXCEPTION
				WHEN duplicate_column THEN RAISE NOTICE 'column allow_media already exists, skipping';
			END;
			BEGIN
				ALTER TABLE outbox_worker_config ADD COLUMN interval_max_seconds INTEGER DEFAULT 0;
			EXCEPTION
				WHEN duplicate_column THEN RAISE NOTICE 'column interval_max_seconds already exists, skipping';
			END;
		END $$;
	`
	if _, err := db.Exec(addColumnLogic); err != nil {
		log.Printf("⚠️ Warning: Could not add missing columns: %v", err)
	} else {
		log.Println("✅ Missing columns checked/added")
	}

	// Expand application column to TEXT for multi-application support
	expandApplicationColumn := `
		ALTER TABLE outbox_worker_config 
		ALTER COLUMN application TYPE TEXT;
	`
	tryExec(db, expandApplicationColumn, "Could not expand application column", "Application column expanded to TEXT for multi-application support")

	// =====================================================
	// OUTBOX QUEUE SCHEMA (For Message Blasting)
	// =====================================================
	outboxTableSchema := `
		CREATE TABLE IF NOT EXISTS outbox (
			id_outbox SERIAL PRIMARY KEY,
			type INTEGER DEFAULT 1,
			from_number VARCHAR(20),
			client_id INTEGER,
			destination VARCHAR(100) NOT NULL,
			messages TEXT NOT NULL,
			status INTEGER DEFAULT 0,
			priority INTEGER DEFAULT 0,
			application VARCHAR(100),
			sendingDateTime TIMESTAMP WITH TIME ZONE,
			insertDateTime TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			table_id VARCHAR(100),
			file TEXT,
			error_count INTEGER DEFAULT 0,
			msg_error TEXT
		);

		CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox(status);
		CREATE INDEX IF NOT EXISTS idx_outbox_application ON outbox(application);
		CREATE INDEX IF NOT EXISTS idx_outbox_insert_dt ON outbox(insertDateTime);

		COMMENT ON TABLE outbox IS 'Queue table for outgoing WhatsApp messages';
	`
	tryExec(db, outboxTableSchema, "Could not create outbox table", "Outbox queue table ensured")

	// Ensure table_id exists in outbox (for older installations)
	addOutboxColumnLogic := `
		DO $$
		BEGIN
			BEGIN
				ALTER TABLE outbox ADD COLUMN table_id VARCHAR(100);
			EXCEPTION
				WHEN duplicate_column THEN RAISE NOTICE 'column table_id already exists, skipping';
			END;
		END $$;
	`
	_, _ = db.Exec(addOutboxColumnLogic)

	// Older tables limit the URL of a file to 255 characters, and a signed
	// download URL is often longer.
	tryExec(db, `ALTER TABLE outbox ALTER COLUMN file TYPE TEXT`, "Could not expand the file column of outbox", "Outbox file column expanded to TEXT")

	// Ensure claimed_at exists so a reaper can recycle status=3 rows whose worker crashed mid-cycle.
	_, _ = db.Exec(`ALTER TABLE outbox ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMP WITH TIME ZONE`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_outbox_claimed_at ON outbox(claimed_at) WHERE status = 3`)

	// ─── API KEYS TABLE ─────────────────────────────────
	// The literal is DDL. The key_hash and key_prefix names are column names,
	// not credentials.
	// #nosec G101
	apiKeysSchema := `
		CREATE TABLE IF NOT EXISTS api_keys (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			key_hash VARCHAR(64) NOT NULL UNIQUE,
			key_prefix VARCHAR(8) NOT NULL,
			name VARCHAR(100) NOT NULL,
			application VARCHAR(100),
			enabled BOOLEAN DEFAULT true NOT NULL,
			last_used_at TIMESTAMP WITH TIME ZONE,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_api_keys_hash ON api_keys(key_hash);
		CREATE INDEX IF NOT EXISTS idx_api_keys_user ON api_keys(user_id);
	`
	tryExec(db, apiKeysSchema, "Could not create api_keys table", "API keys table ensured")
}

// seedInitialTemplates populates warming_templates with initial conversation templates
func seedInitialTemplates(db *sql.DB) {
	type templateLine struct {
		ActorRole      string   `json:"actorRole"`
		MessageType    string   `json:"messageType"`
		MessageOptions []string `json:"messageOptions"`
	}

	templates := []struct {
		Category string
		Name     string
		Lines    []templateLine
	}{
		{
			Category: "casual",
			Name:     "Casual Chat 1",
			Lines: []templateLine{
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Hello|Hi|Morning|Afternoon|Evening} {buddy|mate|friend|pal}",
					"{How's it going|What's up} {man|buddy|mate}?",
					"Are you {busy|free} {right now|today|at the moment}?",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Hello|Hi} to you too, {doing well|all good|fine} here",
					"{Just chilling|Nothing much} {really|man|buddy}",
					"I'm {free|available|not busy} {right now|at the moment}",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Great|Awesome|Good} to hear",
					"{Oh|Wow} {nice|cool|sweet} then",
					"{Good|Awesome} {stuff|news|to know}",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Yeah|Yep|That's right} {man|buddy|mate}",
					"{How about|What about} {you|yourself}?",
					"What are you {doing|up to} {now|today}?",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Good|Fine|Doing well} {here|too|thanks}",
					"I'm {working|at the office|working from home} {right now|today}",
					"{Same old|Nothing special} {really|here|buddy}",
				}},
			},
		},
		{
			Category: "business",
			Name:     "Product Buy and Sell",
			Lines: []templateLine{
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Hello|Hi|Excuse me}, I'd like to {ask|inquire} about something",
					"{Excuse me|Sorry} to {bother|interrupt}",
					"{Hello|Hi}, is the {item|product|stock} {available|ready}?",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Hello|Hi}, {yes|sure} we {have it|do}",
					"{Yes|Sure}, what are you {looking for|interested in}?",
					"{Go ahead|Please}, what would you like to {ask|know}?",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"I'm {looking for|interested in} product {A|B|C}",
					"Is {stock|the item} {available|in stock}?",
					"What's the {price|cost} for {this|that} {product|item}?",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Available|In stock|Ready} for you",
					"The {price|cost} is {around|approximately} {100|200|300}",
					"How {many|much} would you like to {order|get}?",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"I'll {take|order|get} {1|2|3} {for now|please}",
					"{Ok|Sure|Got it}, where do I {send|transfer} payment?",
					"Can I pay by {COD|cash|transfer}?",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Sure|Of course}, {COD|transfer} {works|is fine}",
					"{Ok|Sure}, the {total|total amount} is {around|about} {100|200|300}",
					"What's your {address|location}?",
				}},
			},
		},
		{
			Category: "customer_service",
			Name:     "Customer Support",
			Lines: []templateLine{
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Hello|Hi} {admin|support|there}, I'd like to {ask|inquire} about something",
					"{Excuse me|Sorry}, can you {help|assist} me?",
					"{Hello|Hi}, I {need|want} some {info|information}",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{Hello|Hi}, how can {we help|I assist} you?",
					"Good {morning|afternoon|evening}, {please go ahead|how can I help}?",
					"{Yes|Sure}, what {help|info} do you need?",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"I'd like to {ask|inquire} about your {product|service}",
					"How do I {order|place an order}?",
					"What's the {shipping cost|delivery fee} to {Jakarta|Bandung|Surabaya}?",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"For our {product|service}, we {have|offer} {A|B|C}",
					"To {order|place an order}, you can {chat|contact} {us|our admin}",
					"The {shipping cost|delivery fee} is around {10|20|30}",
				}},
				{ActorRole: "ACTOR_A", MessageOptions: []string{
					"{Oh|Ah} {I see|got it}, {ok|sure|alright} then",
					"{Great|Ok}, {thank you|thanks} {so much|a lot}",
					"{Sure|Ok}, I'll {order|place an order} {later|soon}",
				}},
				{ActorRole: "ACTOR_B", MessageOptions: []string{
					"{You're welcome|No problem|Happy to help}",
					"{Sure|Alright}, we {look forward to|await} your order",
					"{Glad|Happy} to {help|assist} you",
				}},
			},
		},
	}

	for _, tmpl := range templates {
		for i := range tmpl.Lines {
			tmpl.Lines[i].MessageType = "STATEMENT"
		}
		structureJSON, err := json.Marshal(tmpl.Lines)
		if err != nil {
			log.Printf("Failed to marshal template %s: %v", tmpl.Name, err)
			continue
		}

		_, err = db.Exec(
			"INSERT INTO warming_templates (category, name, structure) VALUES ($1, $2, $3)",
			tmpl.Category,
			tmpl.Name,
			structureJSON,
		)
		if err != nil {
			log.Printf("Failed to insert template %s: %v", tmpl.Name, err)
		} else {
			log.Printf("  ✓ Seeded template: %s (%s)", tmpl.Name, tmpl.Category)
		}
	}

	log.Println("Initial templates seeded successfully")
}
