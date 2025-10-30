-- Remove metadata column from chat_conversations
ALTER TABLE chat_conversations
DROP COLUMN IF EXISTS metadata;


