-- The owner's tagging guidance replaces the built-in guidance when not empty.
-- Output-format rules stay in code. The bound matches store.MaxAITagPrompt.
ALTER TABLE ai_tag_settings ADD COLUMN prompt text NOT NULL DEFAULT ''
    CHECK (char_length(prompt) <= 4000);
