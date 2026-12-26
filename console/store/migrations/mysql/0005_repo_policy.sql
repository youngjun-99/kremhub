-- MySQL form of ../0005_repo_policy.sql.
CREATE TABLE IF NOT EXISTS repo_policy (
    repo       VARCHAR(255) NOT NULL PRIMARY KEY,
    max_images INTEGER NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
