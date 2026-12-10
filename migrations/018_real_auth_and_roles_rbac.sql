-- Migration 018: Real Session Auth, Admin Roles & Rights Management, and Server-Side RBAC

ALTER TABLE user_roles ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE user_roles ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0;
ALTER TABLE user_roles ADD COLUMN is_active INTEGER NOT NULL DEFAULT 1;
ALTER TABLE user_roles ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS user_sessions (
    token TEXT PRIMARY KEY,
    user_email TEXT NOT NULL REFERENCES user_roles(email) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_user_sessions_email ON user_sessions(user_email);
CREATE INDEX IF NOT EXISTS idx_user_sessions_exp ON user_sessions(expires_at);

-- Mark Admins per organizational hierarchy
UPDATE user_roles SET is_admin = 1 WHERE lower(email) IN (
    'rimpy@firstpromotional.com',
    'sohail@firstpromotional.com',
    'gm@firstpromotional.com',
    'gm@firstprmotional.com'
);
