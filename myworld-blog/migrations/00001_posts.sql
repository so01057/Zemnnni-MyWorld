-- Blog posts read side (design doc §6). Comments come in their own migration later.
-- Keys are ULIDs, flags are Y/N, constraint names carry the table name.

-- +goose Up
CREATE TABLE bl_category (
    category_code VARCHAR(40)  NOT NULL,
    name          VARCHAR(100) NOT NULL,
    sort_order    INTEGER      NOT NULL DEFAULT 0,
    use_yn        CHAR(1)      NOT NULL DEFAULT 'Y',
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_bl_category PRIMARY KEY (category_code)
);

CREATE TABLE bl_series (
    series_code VARCHAR(40)  NOT NULL,
    title       VARCHAR(200) NOT NULL,
    description TEXT,
    use_yn      CHAR(1)      NOT NULL DEFAULT 'Y',
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_series PRIMARY KEY (series_code)
);

CREATE TABLE bl_post (
    post_id         VARCHAR(26)  NOT NULL,
    slug            VARCHAR(120) NOT NULL,
    title           VARCHAR(200) NOT NULL,
    summary         TEXT,
    body_source     TEXT         NOT NULL,
    body_plain      TEXT         NOT NULL,
    body_hash       CHAR(64)     NOT NULL,
    source_dir      VARCHAR(200) NOT NULL,
    category_code   VARCHAR(40)  NOT NULL,
    series_code     VARCHAR(40),
    series_order    INTEGER,
    pr_number       INTEGER,
    reading_minutes INTEGER      NOT NULL DEFAULT 1,
    publish_date    DATE         NOT NULL,
    use_yn          CHAR(1)      NOT NULL DEFAULT 'Y',
    creator         VARCHAR(50),
    create_dt       TIMESTAMP(6),
    modifier        VARCHAR(50),
    modify_dt       TIMESTAMP(6),
    CONSTRAINT pk_bl_post PRIMARY KEY (post_id),
    CONSTRAINT uk_bl_post_slug UNIQUE (slug),
    CONSTRAINT fk_bl_post_category FOREIGN KEY (category_code) REFERENCES bl_category (category_code),
    CONSTRAINT fk_bl_post_series FOREIGN KEY (series_code) REFERENCES bl_series (series_code),
    CONSTRAINT ck_bl_post_use_yn CHECK (use_yn IN ('Y', 'N'))
);

CREATE INDEX idx_bl_post_publish_date ON bl_post (publish_date DESC, post_id DESC);
CREATE INDEX idx_bl_post_category ON bl_post (category_code);
CREATE INDEX idx_bl_post_series ON bl_post (series_code, series_order);

CREATE TABLE bl_tag (
    tag_id    VARCHAR(26) NOT NULL,
    name      VARCHAR(60) NOT NULL,
    creator   VARCHAR(50),
    create_dt TIMESTAMP(6),
    CONSTRAINT pk_bl_tag PRIMARY KEY (tag_id),
    CONSTRAINT uk_bl_tag_name UNIQUE (name)
);

CREATE TABLE bl_post_tag (
    post_id VARCHAR(26) NOT NULL,
    tag_id  VARCHAR(26) NOT NULL,
    CONSTRAINT pk_bl_post_tag PRIMARY KEY (post_id, tag_id),
    CONSTRAINT fk_bl_post_tag_post FOREIGN KEY (post_id) REFERENCES bl_post (post_id) ON DELETE CASCADE,
    CONSTRAINT fk_bl_post_tag_tag FOREIGN KEY (tag_id) REFERENCES bl_tag (tag_id) ON DELETE CASCADE
);

CREATE INDEX idx_bl_post_tag_tag ON bl_post_tag (tag_id);

-- +goose Down
DROP TABLE bl_post_tag;
DROP TABLE bl_tag;
DROP TABLE bl_post;
DROP TABLE bl_series;
DROP TABLE bl_category;
