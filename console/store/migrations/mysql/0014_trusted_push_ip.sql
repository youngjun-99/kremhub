-- MySQL form of ../0014_trusted_push_ip.sql.

CREATE TABLE trusted_push_ip (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    cidr VARCHAR(64) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT (''),
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
