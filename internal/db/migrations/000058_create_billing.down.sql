DROP TRIGGER IF EXISTS tasks_touch_activity ON tasks;
DROP TRIGGER IF EXISTS columns_touch_activity ON columns;
DROP TRIGGER IF EXISTS workspaces_zz_keep_updated_at ON workspaces;
DROP FUNCTION IF EXISTS public.keep_workspace_updated_at();
DROP TRIGGER IF EXISTS workspaces_touch_activity ON workspaces;
DROP FUNCTION IF EXISTS public.touch_workspace_activity();

DROP INDEX IF EXISTS workspaces_org_activity_idx;
ALTER TABLE workspaces
    DROP COLUMN IF EXISTS last_activity_at;

DROP TABLE IF EXISTS stripe_events;
DROP TABLE IF EXISTS subscriptions;

ALTER TABLE users
    DROP COLUMN IF EXISTS stripe_customer_id,
    DROP COLUMN IF EXISTS trial_ends_at;
