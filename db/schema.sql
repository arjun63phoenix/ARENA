CREATE DATABASE IF NOT EXISTS arena CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
USE arena;
CREATE TABLE IF NOT EXISTS experiments (
 id CHAR(24) PRIMARY KEY,
 scenario VARCHAR(40) NOT NULL,
 started DATETIME(6) NOT NULL,
 duration_ms INT UNSIGNED NOT NULL,
 verdict ENUM('PASS','FAIL','INCONCLUSIVE','ERROR') NOT NULL,
 document JSON NOT NULL,
 INDEX recent (started, verdict)
);
CREATE TABLE IF NOT EXISTS faults (
 experiment CHAR(24) NOT NULL,
 seq INT UNSIGNED NOT NULL,
 at_ms INT UNSIGNED NOT NULL,
 action VARCHAR(24) NOT NULL,
 node TINYINT NOT NULL,
 amount INT NOT NULL,
 PRIMARY KEY (experiment, seq),
 INDEX timeline (experiment, at_ms),
 FOREIGN KEY (experiment) REFERENCES experiments(id)
);
CREATE TABLE IF NOT EXISTS operations (
 experiment CHAR(24) NOT NULL,
 request_id VARCHAR(96) NOT NULL,
 start_ns BIGINT UNSIGNED NOT NULL,
 finish_ns BIGINT UNSIGNED NOT NULL,
 kind ENUM('read','write','cas') NOT NULL,
 command_json JSON NOT NULL,
 result_json JSON NOT NULL,
 known BOOLEAN NOT NULL,
 PRIMARY KEY (experiment, request_id),
 INDEX completion (experiment, finish_ns, known),
 FOREIGN KEY (experiment) REFERENCES experiments(id),
 CHECK (finish_ns >= start_ns)
);
CREATE TABLE IF NOT EXISTS node_metrics (
 experiment CHAR(24) NOT NULL,
 at_ms INT UNSIGNED NOT NULL,
 node TINYINT UNSIGNED NOT NULL,
 up_flag BOOLEAN NOT NULL,
 paused BOOLEAN NOT NULL,
 node_role VARCHAR(16) NOT NULL,
 term BIGINT UNSIGNED NOT NULL,
 commit_idx BIGINT UNSIGNED NOT NULL,
 lag_entries INT UNSIGNED NOT NULL,
 latency_ms DOUBLE NOT NULL,
 PRIMARY KEY (experiment, at_ms, node),
 INDEX per_node (experiment, node, at_ms),
 FOREIGN KEY (experiment) REFERENCES experiments(id)
);
