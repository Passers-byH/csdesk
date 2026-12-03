-- Prefer Qwen / DeepSeek over OpenAI defaults when no key has been saved yet.
ALTER TABLE llm_settings
    ADD COLUMN IF NOT EXISTS embed_api_base TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS embed_api_key_enc TEXT NOT NULL DEFAULT '';

UPDATE llm_settings SET
    provider = 'qwen',
    api_base = 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    chat_model = 'qwen-plus',
    embed_model = 'text-embedding-v2',
    embed_dim = 1536
WHERE id = 'default'
  AND api_key_enc = ''
  AND (
      provider = 'openai_compatible'
      OR api_base LIKE '%openai.com%'
      OR chat_model LIKE 'gpt-%'
  );
