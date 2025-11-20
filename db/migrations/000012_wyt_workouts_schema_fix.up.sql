ALTER TABLE workout_tracking DROP CONSTRAINT IF EXISTS workout_tracking_yt_video_id_fkey;
ALTER TABLE wyt_playlists ALTER COLUMN ytid DROP NOT NULL;
ALTER TABLE wyt_videos DROP CONSTRAINT IF EXISTS wyt_videos_ytid_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_wyt_videos_ytid_playlist_id_unique
     ON wyt_videos(ytid, playlist_id);