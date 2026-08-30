-- Non-sensitive durable state for opt-in GitHub review Hook reconciliation.
ALTER TABLE project
    ADD COLUMN github_review_hook_trigger_id UUID,
    ADD COLUMN github_review_hook_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN github_review_hook_confirmed_by UUID,
    ADD COLUMN github_review_hook_confirmed_at TIMESTAMPTZ,
    ADD CONSTRAINT project_github_review_hook_opt_in_check CHECK (
        (github_review_hook_confirmed_by IS NULL) = (github_review_hook_confirmed_at IS NULL)
        AND (github_review_hook_confirmed_at IS NULL OR github_review_hook_trigger_id IS NOT NULL)
        AND (NOT github_review_hook_enabled OR github_review_hook_confirmed_at IS NOT NULL)
    );

-- A NULL status means this resource has no Hook intent. New opted-in GitHub
-- resources copy the confirmed Trigger snapshot and pending state at INSERT.
ALTER TABLE project_resource
    ADD COLUMN github_review_hook_trigger_id UUID,
    ADD COLUMN github_review_hook_confirmed_by UUID,
    ADD COLUMN github_review_hook_confirmed_at TIMESTAMPTZ,
    ADD COLUMN github_repository_id BIGINT
        CHECK (github_repository_id IS NULL OR github_repository_id > 0),
    ADD COLUMN github_review_hook_status TEXT CHECK (github_review_hook_status IN (
        'pending',
        'running',
        'active',
        'skipped_permission',
        'retryable_failed',
        'permanent_failed',
        'cleanup_pending',
        'cleanup_running',
        'cleanup_failed',
        'cleaned'
    )),
    ADD COLUMN github_review_hook_attempt_count INTEGER NOT NULL DEFAULT 0
        CHECK (github_review_hook_attempt_count >= 0),
    ADD COLUMN github_review_hook_last_attempt_at TIMESTAMPTZ,
    ADD COLUMN github_review_hook_next_attempt_at TIMESTAMPTZ,
    ADD COLUMN github_review_hook_lease_token UUID,
    ADD COLUMN github_review_hook_lease_expires_at TIMESTAMPTZ,
    ADD COLUMN github_review_hook_reason_code TEXT CHECK (
        github_review_hook_reason_code IS NULL
        OR github_review_hook_reason_code ~ '^[a-z0-9][a-z0-9_]{0,63}$'
    ),
    ADD COLUMN github_review_hook_updated_at TIMESTAMPTZ,
    ADD CONSTRAINT project_resource_github_review_hook_intent_check CHECK (
        (
            github_review_hook_status IS NULL
            AND github_review_hook_trigger_id IS NULL
            AND github_review_hook_confirmed_by IS NULL
            AND github_review_hook_confirmed_at IS NULL
        ) OR (
            github_review_hook_status IS NOT NULL
            AND github_review_hook_trigger_id IS NOT NULL
            AND github_review_hook_confirmed_by IS NOT NULL
            AND github_review_hook_confirmed_at IS NOT NULL
        )
    ),
    ADD CONSTRAINT project_resource_github_review_hook_lease_check CHECK (
        (github_review_hook_lease_token IS NULL) = (github_review_hook_lease_expires_at IS NULL)
    );

-- KSL-106 adds the concurrent natural-key and claim indexes separately.
CREATE TABLE github_repository_hook (
    workspace_id UUID NOT NULL,
    repository_id BIGINT NOT NULL CHECK (repository_id > 0),
    trigger_id UUID NOT NULL,
    repository_owner TEXT NOT NULL CHECK (char_length(repository_owner) BETWEEN 1 AND 255),
    repository_name TEXT NOT NULL CHECK (char_length(repository_name) BETWEEN 1 AND 255),
    trigger_updated_at TIMESTAMPTZ NOT NULL,
    hook_id BIGINT CHECK (hook_id > 0),
    ownership TEXT CHECK (ownership IN ('created', 'adopted')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending',
        'running',
        'active',
        'skipped_permission',
        'retryable_failed',
        'permanent_failed',
        'cleanup_pending',
        'cleanup_running',
        'cleanup_failed',
        'cleaned'
    )),
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ DEFAULT now(),
    lease_token UUID,
    lease_expires_at TIMESTAMPTZ,
    reason_code TEXT CHECK (
        reason_code IS NULL OR reason_code ~ '^[a-z0-9][a-z0-9_]{0,63}$'
    ),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((hook_id IS NULL) = (ownership IS NULL)),
    CHECK ((lease_token IS NULL) = (lease_expires_at IS NULL))
);
