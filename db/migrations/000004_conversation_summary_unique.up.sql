-- Ensure unique conversation_id in chat_conversation_summaries to support
-- INSERT ... ON CONFLICT (conversation_id) DO UPDATE in the application code.

-- 1) Deduplicate existing rows by conversation_id, keeping the most recent
--    by updated_at, then created_at, then id as a final tiebreaker.
WITH ranked AS (
    SELECT
        id,
        conversation_id,
        ROW_NUMBER() OVER (
            PARTITION BY conversation_id
            ORDER BY updated_at DESC, created_at DESC, id DESC
        ) AS rn
    FROM chat_conversation_summaries
)
DELETE FROM chat_conversation_summaries s
USING ranked r
WHERE s.id = r.id AND r.rn > 1;

-- 2) Add the unique constraint
ALTER TABLE chat_conversation_summaries
ADD CONSTRAINT uq_chat_conversation_summaries_conversation_id UNIQUE (conversation_id);


