-- per-repository retention policy. max_images = 0 means unlimited for that
-- repo. Repos without a row use the global default (console_setting
-- repo_max_images, 0 = unlimited).
CREATE TABLE IF NOT EXISTS repo_policy (
    repo       TEXT PRIMARY KEY,
    max_images INTEGER NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
