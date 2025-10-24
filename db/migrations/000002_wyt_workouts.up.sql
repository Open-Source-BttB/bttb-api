-- YouTube workouts feature tables

-- Ensure UUID generation is available
-- CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Playlists table
CREATE TABLE IF NOT EXISTS wyt_playlists (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ytid VARCHAR(64) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    description TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Videos table
CREATE TABLE IF NOT EXISTS wyt_videos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ytid VARCHAR(64) NOT NULL UNIQUE,
    playlist_id UUID NULL REFERENCES wyt_playlists(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    description TEXT,
    thumbnail_url VARCHAR(512),
    duration INT,
    plevel INT DEFAULT 0,
    order_index INT NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Workouts table (one per day)
CREATE TABLE IF NOT EXISTS workouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    uname VARCHAR(255) NOT NULL,
    day DATE NOT NULL UNIQUE,
    description TEXT,
    playlist_id UUID REFERENCES wyt_playlists(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Workout progress tracking per user/video
CREATE TABLE IF NOT EXISTS workout_tracking (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id UUID NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    yt_video_id VARCHAR(64) NOT NULL REFERENCES wyt_videos(ytid) ON DELETE CASCADE,
    start INT DEFAULT 0,
    q_25 INT DEFAULT 0,
    q_50 INT DEFAULT 0,
    q_75 INT DEFAULT 0,
    complete INT DEFAULT 0,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);


