CREATE TABLE software_upgrade_plan
(
    proposal_id     INTEGER REFERENCES proposal (id) UNIQUE,
    plan_name       TEXT        NOT NULL,
    upgrade_height  BIGINT      NOT NULL,
    info            TEXT        NOT NULL,
    height          BIGINT      NOT NULL
);
CREATE INDEX software_upgrade_plan_proposal_id_index ON software_upgrade_plan (proposal_id);
CREATE INDEX software_upgrade_plan_height_index ON software_upgrade_plan (height);

/* No reference to proposal: an event can be parsed before the block that stores its proposal */
CREATE TABLE fast_upgrade_event
(
    proposal_id     INTEGER NOT NULL,
    type            TEXT    NOT NULL,
    upgrade_height  BIGINT  NOT NULL,
    reason          TEXT    NOT NULL DEFAULT '',
    height          BIGINT  NOT NULL,
    CONSTRAINT unique_fast_upgrade_event UNIQUE (proposal_id, height, type)
);
CREATE INDEX fast_upgrade_event_height_index ON fast_upgrade_event (height);
