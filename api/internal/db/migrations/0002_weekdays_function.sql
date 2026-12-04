-- weekdays_between counts Monday to Friday days in [a, b], inclusive,
-- without generating rows. Full weeks give 5 each. The remainder (0 to 6
-- days) starts on isodow(a); count the ones that are weekdays, wrapping
-- past Sunday at most once. It is a single expression, so the planner can
-- inline it into the report queries.
CREATE FUNCTION weekdays_between(a date, b date) RETURNS integer
LANGUAGE sql IMMUTABLE PARALLEL SAFE
RETURN CASE WHEN b < a THEN 0 ELSE
    ((b - a + 1) / 7) * 5
    + greatest(0, least(extract(isodow FROM a)::int + (b - a + 1) % 7 - 1, 5) - extract(isodow FROM a)::int + 1)
    + greatest(0, least(extract(isodow FROM a)::int + (b - a + 1) % 7 - 1 - 7, 5))
END;
