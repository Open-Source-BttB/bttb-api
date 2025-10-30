-- Add metadata JSONB column to chat_conversations
ALTER TABLE chat_conversations
ADD COLUMN IF NOT EXISTS metadata JSONB;


