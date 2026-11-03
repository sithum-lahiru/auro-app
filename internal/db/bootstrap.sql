-- Run once per database by an admin, before any migration. It is idempotent,
-- holds no password, and creates no login: login users are the environment's.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_migrate') THEN
    CREATE ROLE auro_migrate NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_registry') THEN
    CREATE ROLE auro_registry NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'auro_authorizer') THEN
    CREATE ROLE auro_authorizer NOLOGIN;
  END IF;
  EXECUTE format('GRANT CREATE ON DATABASE %I TO auro_migrate', current_database());
END
$$;
-- Goose's version table lives here, because Postgres 15 closed `public`.
CREATE SCHEMA IF NOT EXISTS goose AUTHORIZATION auro_migrate;
