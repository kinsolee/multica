DROP TABLE IF EXISTS github_repository_hook;

ALTER TABLE project_resource
    DROP CONSTRAINT IF EXISTS project_resource_github_review_hook_lease_check,
    DROP CONSTRAINT IF EXISTS project_resource_github_review_hook_intent_check,
    DROP COLUMN IF EXISTS github_review_hook_updated_at,
    DROP COLUMN IF EXISTS github_review_hook_reason_code,
    DROP COLUMN IF EXISTS github_review_hook_lease_expires_at,
    DROP COLUMN IF EXISTS github_review_hook_lease_token,
    DROP COLUMN IF EXISTS github_review_hook_next_attempt_at,
    DROP COLUMN IF EXISTS github_review_hook_last_attempt_at,
    DROP COLUMN IF EXISTS github_review_hook_attempt_count,
    DROP COLUMN IF EXISTS github_review_hook_status,
    DROP COLUMN IF EXISTS github_repository_id,
    DROP COLUMN IF EXISTS github_review_hook_confirmed_at,
    DROP COLUMN IF EXISTS github_review_hook_confirmed_by,
    DROP COLUMN IF EXISTS github_review_hook_trigger_id;

ALTER TABLE project
    DROP CONSTRAINT IF EXISTS project_github_review_hook_opt_in_check,
    DROP COLUMN IF EXISTS github_review_hook_confirmed_at,
    DROP COLUMN IF EXISTS github_review_hook_confirmed_by,
    DROP COLUMN IF EXISTS github_review_hook_enabled,
    DROP COLUMN IF EXISTS github_review_hook_trigger_id;
