CREATE TABLE youtube_rv_tracking (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    yt_video_id TEXT NOT NULL,
    query TEXT NOT NULL DEFAULT '',
    conversation_id UUID NOT NULL REFERENCES chat_conversations(id),
    ready SMALLINT NOT NULL DEFAULT 0,
    start SMALLINT NOT NULL DEFAULT 0,
    q_25 SMALLINT NOT NULL DEFAULT 0,
    q_50 SMALLINT NOT NULL DEFAULT 0,
    q_75 SMALLINT NOT NULL DEFAULT 0,
    complete SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_youtube_rv_tracking UNIQUE (user_id, yt_video_id, conversation_id)
);

CREATE INDEX idx_yrvt_user_updated
    ON youtube_rv_tracking (user_id, updated_at);
