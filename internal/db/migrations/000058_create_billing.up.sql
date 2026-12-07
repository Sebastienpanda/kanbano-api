-- Facturation Stripe. Chaque utilisateur a son essai de 14 jours (sans carte,
-- géré ici et non chez Stripe), puis sa propre formule : 'essentiel' (5 €) ou
-- 'pro' (10 €). L'owner d'une organisation en Pro paie en plus ses membres
-- (gratuits jusqu'au 2e, 2 € à partir du 3e) : c'est Stripe qui calcule le
-- montant, l'API ne lui envoie que le nombre de membres.

-- ── users ────────────────────────────────────────────────────
-- L'essai court à partir de l'inscription (trigger sync_user_from_auth) ; les
-- comptes existants ont 14 jours à partir de cette migration.
ALTER TABLE users
    ADD COLUMN trial_ends_at      TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '14 days',
    ADD COLUMN stripe_customer_id VARCHAR(255) UNIQUE;

-- ── subscriptions ────────────────────────────────────────────
-- Copie locale de l'abonnement Stripe d'un utilisateur, tenue à jour par les
-- webhooks : Stripe reste la source de vérité. Chaque webhook relit
-- l'abonnement chez Stripe, donc l'ordre d'arrivée des évènements n'importe
-- pas.
CREATE TABLE subscriptions (
    user_id                UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    stripe_subscription_id VARCHAR(255) NOT NULL UNIQUE,
    plan                   VARCHAR(20)  NOT NULL CHECK (plan IN ('essentiel', 'pro')),
    -- Statut Stripe : active, trialing, past_due, unpaid, canceled, paused...
    status                 VARCHAR(30)  NOT NULL,
    current_period_end     TIMESTAMPTZ,
    cancel_at_period_end   BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- ── stripe_events ────────────────────────────────────────────
-- Webhooks déjà traités : Stripe peut livrer plusieurs fois le même évènement.
CREATE TABLE stripe_events (
    id          VARCHAR(255) PRIMARY KEY,
    type        VARCHAR(100) NOT NULL,
    received_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- ── workspaces.last_activity_at ──────────────────────────────
-- Dernière modification d'un workspace, de ses colonnes ou de ses tâches. Sans
-- formule suffisante, seuls les workspaces modifiés le plus récemment restent
-- modifiables.
ALTER TABLE workspaces
    ADD COLUMN last_activity_at TIMESTAMPTZ;

-- Le remplissage ne doit pas toucher updated_at, que boards_updated_at
-- remettrait à NOW() sur chaque ligne.
ALTER TABLE workspaces DISABLE TRIGGER boards_updated_at;

UPDATE workspaces w
SET last_activity_at = GREATEST(
    w.created_at,
    w.updated_at,
    (SELECT MAX(GREATEST(c.created_at, c.updated_at)) FROM columns c WHERE c.workspace_id = w.id),
    (SELECT MAX(GREATEST(t.created_at, t.updated_at))
     FROM tasks t
     JOIN columns c ON c.id = t.column_id
     WHERE c.workspace_id = w.id)
);

ALTER TABLE workspaces ENABLE TRIGGER boards_updated_at;

ALTER TABLE workspaces
    ALTER COLUMN last_activity_at SET DEFAULT NOW(),
    ALTER COLUMN last_activity_at SET NOT NULL;

CREATE INDEX workspaces_org_activity_idx
    ON workspaces (organisation_id, last_activity_at DESC)
    WHERE deleted_at IS NULL;

CREATE OR REPLACE FUNCTION public.touch_workspace_activity()
    RETURNS TRIGGER
    LANGUAGE plpgsql
AS $$
DECLARE
    v_workspace_id UUID;
BEGIN
    IF TG_TABLE_NAME = 'workspaces' THEN
        NEW.last_activity_at := NOW();
        RETURN NEW;
    END IF;

    IF TG_TABLE_NAME = 'columns' THEN
        v_workspace_id := NEW.workspace_id;
    ELSE
        SELECT c.workspace_id INTO v_workspace_id
        FROM columns c
        WHERE c.id = NEW.column_id;
    END IF;

    UPDATE workspaces
    SET last_activity_at = NOW()
    WHERE id = v_workspace_id
      AND last_activity_at < NOW();

    RETURN NEW;
END;
$$;

CREATE TRIGGER workspaces_touch_activity
    BEFORE UPDATE OF name, description ON workspaces
    FOR EACH ROW
EXECUTE FUNCTION public.touch_workspace_activity();

-- Une tâche ou une colonne modifiée ne change que last_activity_at : le
-- workspace lui-même n'est pas modifié, son updated_at (remis à NOW() par
-- boards_updated_at) est conservé. Les triggers BEFORE s'exécutent par ordre
-- alphabétique : celui-ci passe après boards_updated_at.
CREATE OR REPLACE FUNCTION public.keep_workspace_updated_at()
    RETURNS TRIGGER
    LANGUAGE plpgsql
AS $$
BEGIN
    IF to_jsonb(NEW) - 'updated_at' - 'last_activity_at'
        = to_jsonb(OLD) - 'updated_at' - 'last_activity_at' THEN
        NEW.updated_at := OLD.updated_at;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER workspaces_zz_keep_updated_at
    BEFORE UPDATE ON workspaces
    FOR EACH ROW
EXECUTE FUNCTION public.keep_workspace_updated_at();

CREATE TRIGGER columns_touch_activity
    AFTER INSERT OR UPDATE ON columns
    FOR EACH ROW
EXECUTE FUNCTION public.touch_workspace_activity();

CREATE TRIGGER tasks_touch_activity
    AFTER INSERT OR UPDATE ON tasks
    FOR EACH ROW
EXECUTE FUNCTION public.touch_workspace_activity();
