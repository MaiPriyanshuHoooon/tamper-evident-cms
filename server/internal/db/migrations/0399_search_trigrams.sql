-- The search of the cases (F5.15) finds a word anywhere in a text. An index of its groups of three characters
-- answers that without reading every case. pg_trgm comes with PostgreSQL. It has a schema of its own, which is in
-- no search path, so none of its names can stand in the place of another. The texts are those of api/search.go.

CREATE SCHEMA trgm;
CREATE EXTENSION pg_trgm SCHEMA trgm;
-- The application's account writes the rows, and so the indexes.
GRANT USAGE ON SCHEMA trgm TO cms_app;

CREATE INDEX cases_search ON cases USING gin
    (lower(case_ref || ' ' || coalesce(fir_no, '') || ' ' || police_station) trgm.gin_trgm_ops);
CREATE INDEX items_search ON items USING gin
    (lower(mark || ' ' || coalesce(make, '') || ' ' || coalesce(model, '') || ' ' || coalesce(serial_no, '') || ' ' ||
        coalesce(imei, '')) trgm.gin_trgm_ops);
