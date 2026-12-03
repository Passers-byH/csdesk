-- Public vs private knowledge docs; private rows are scoped to a CS group.
ALTER TABLE knowledge_docs
    ADD COLUMN IF NOT EXISTS visibility TEXT NOT NULL DEFAULT 'public',
    ADD COLUMN IF NOT EXISTS group_id TEXT NOT NULL DEFAULT '';

UPDATE knowledge_docs
SET visibility = 'public'
WHERE visibility IS NULL OR visibility = '';

CREATE INDEX IF NOT EXISTS idx_kb_visibility ON knowledge_docs (visibility);
CREATE INDEX IF NOT EXISTS idx_kb_group ON knowledge_docs (group_id);

ALTER TABLE kb_vectors
    ADD COLUMN IF NOT EXISTS visibility TEXT NOT NULL DEFAULT 'public',
    ADD COLUMN IF NOT EXISTS group_id TEXT NOT NULL DEFAULT '';

UPDATE kb_vectors v
SET visibility = COALESCE(NULLIF(d.visibility, ''), 'public'),
    group_id = COALESCE(d.group_id, '')
FROM knowledge_docs d
WHERE v.doc_id = d.id;

CREATE INDEX IF NOT EXISTS idx_kb_vectors_visibility ON kb_vectors (visibility);
CREATE INDEX IF NOT EXISTS idx_kb_vectors_group ON kb_vectors (group_id);
