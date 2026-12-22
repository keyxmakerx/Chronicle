-- testdata/restore-drill/good_new_site.sql -- a healthy site with one account
-- and no campaigns, pages or calendar events yet. Proves an empty table alone
-- does not fail the drill.
SET FOREIGN_KEY_CHECKS=0;

CREATE TABLE schema_migrations (version bigint NOT NULL, dirty boolean NOT NULL);
INSERT INTO schema_migrations (version, dirty) VALUES (30, 0);

CREATE TABLE users (id CHAR(36) PRIMARY KEY, email VARCHAR(255) NOT NULL);
INSERT INTO users (id, email) VALUES ('11111111-1111-1111-1111-111111111111', 'gm@example.test');

CREATE TABLE campaigns (id CHAR(36) PRIMARY KEY, name VARCHAR(255) NOT NULL);
-- intentionally no rows inserted

CREATE TABLE entities (
    id CHAR(36) PRIMARY KEY,
    campaign_id CHAR(36) NOT NULL,
    name VARCHAR(255) NOT NULL,
    CONSTRAINT fk_entities_campaign FOREIGN KEY (campaign_id) REFERENCES campaigns(id)
);

CREATE TABLE calendar_events (id CHAR(36) PRIMARY KEY);

SET FOREIGN_KEY_CHECKS=1;

-- Dump completed on 2026-01-01  0:00:00
