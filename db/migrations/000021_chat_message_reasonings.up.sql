-- Store per-message reasoning separately to avoid bloating chat_messages.
CREATE TABLE IF NOT EXISTS chat_message_reasonings (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chat_message_id BIGINT NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
    reasoning_text TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    UNIQUE (user_id, chat_message_id)
);

CREATE INDEX IF NOT EXISTS idx_chat_message_reasonings_user_id ON chat_message_reasonings(user_id);
CREATE INDEX IF NOT EXISTS idx_chat_message_reasonings_chat_message_id ON chat_message_reasonings(chat_message_id);
