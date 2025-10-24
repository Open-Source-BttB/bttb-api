-- Ensure a unique constraint exists for upserts on workout_tracking
ALTER TABLE workout_tracking
    ADD CONSTRAINT workout_tracking_user_workout_video_unique
    UNIQUE (user_id, workout_id, yt_video_id);


