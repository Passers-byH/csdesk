-- Decouple app_roles from CS groups: roles no longer own a group.
-- users.group_id / cs_agents.group_id remain the source of group assignment.
ALTER TABLE app_roles
    ALTER COLUMN group_id SET DEFAULT '';

UPDATE app_roles SET group_id = '' WHERE group_id IS NOT NULL;
