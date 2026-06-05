-- Google retired gemini-3-pro-preview (March 2026); replacement is gemini-3.1-pro-preview.
UPDATE ai_models
SET model_id = 'gemini-3.1-pro-preview',
    updated_at = NOW()
WHERE model_id = 'gemini-3-pro-preview';
