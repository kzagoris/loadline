-- People, projects, allocations, time off and public holidays.
-- Allocations and time off are stored as inclusive date ranges.
-- Daily numbers are calculated on read. See docs/adr/0001-capacity-model.md.

CREATE TABLE people (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name          text NOT NULL,
    email         text,
    country_code  char(2) NOT NULL DEFAULT 'CY',
    weekly_hours  numeric(5,2) NOT NULL DEFAULT 40 CHECK (weekly_hours >= 0 AND weekly_hours <= 168),
    archived      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE projects (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL,
    client      text,
    color       text NOT NULL DEFAULT '#6366f1',
    archived    boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE allocations (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    person_id      bigint NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    project_id     bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    start_date     date NOT NULL,
    end_date       date NOT NULL,
    hours_per_day  numeric(4,2) NOT NULL CHECK (hours_per_day > 0 AND hours_per_day <= 24),
    note           text NOT NULL DEFAULT '',
    version        integer NOT NULL DEFAULT 1,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    updated_by     text NOT NULL DEFAULT '',
    CHECK (end_date >= start_date)
);

CREATE TABLE time_off (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    person_id   bigint NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    start_date  date NOT NULL,
    end_date    date NOT NULL,
    reason      text NOT NULL DEFAULT '',
    CHECK (end_date >= start_date)
);

CREATE TABLE holidays (
    country_code  char(2) NOT NULL,
    day           date NOT NULL,
    name          text NOT NULL,
    PRIMARY KEY (country_code, day)
);

-- Foreign key lookups. Report indexes are added in a later migration,
-- after measuring. See docs/performance.md.
CREATE INDEX allocations_project_idx ON allocations (project_id);
CREATE INDEX time_off_person_idx ON time_off (person_id, start_date);
