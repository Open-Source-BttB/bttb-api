UPDATE ai_models
SET model_id = 'gemini-3-pro-preview',
    updated_at = NOW()
WHERE model_id = 'gemini-3.1-pro-preview';
