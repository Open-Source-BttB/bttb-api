CREATE EXTENSION IF NOT EXISTS vector;

-- YouTube content table for CSV imports
CREATE TABLE IF NOT EXISTS youtube_content (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(255),
    prog_id VARCHAR(255) UNIQUE,
    prog_name VARCHAR(500),
    prog_date DATE[], -- Array of dates
    speakers TEXT[], -- Array of strings
    topics TEXT[], -- Array of strings
    notes TEXT,
    transcript TEXT,
    description TEXT,
    youtube_id VARCHAR(64) UNIQUE,
    scripture TEXT[], -- Array of strings
    respond TEXT,
    prayer TEXT,
    keywords TEXT[], -- Array of strings
    embedding VECTOR(1536),
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Indexes for common queries
CREATE INDEX IF NOT EXISTS idx_youtube_content_youtube_id ON youtube_content(youtube_id);
CREATE INDEX IF NOT EXISTS idx_youtube_content_prog_id ON youtube_content(prog_id);
-- Since prog_date is a DATE[] (array of dates), 
-- a regular btree index is not effective for array column searches.
-- Use a GIN index for efficient array lookups/querying.
CREATE INDEX IF NOT EXISTS idx_youtube_content_prog_date ON youtube_content USING GIN (prog_date);

