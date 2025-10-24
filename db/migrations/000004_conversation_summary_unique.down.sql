-- Drop unique constraint on chat_conversation_summaries.conversation_id
ALTER TABLE chat_conversation_summaries
DROP CONSTRAINT IF EXISTS uq_chat_conversation_summaries_conversation_id;


