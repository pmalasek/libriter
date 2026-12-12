-- -------------------------------------------------------------
--  017 – profily trvalého převodu (optimalizace knihovny)
-- -------------------------------------------------------------
--
-- Výchozí profil je v kódu (film 720p, díl 360p). Správce ho může přepsat
-- pro druh titulu celkově, pro knihovnu, nebo pro seriál; přednost má
-- nejužší rozsah (seriál > knihovna > druh). Změna profilu sama žádný
-- převod nespustí – jen změní doporučení na stránce Optimalizace.
--
-- profile_json je optimize.Profile (cíl, rozměry, CRF, preset, stereo).

CREATE TABLE sc_optimize_profiles (
    id           INTEGER  NOT NULL PRIMARY KEY,
    kind         TEXT     NOT NULL CHECK (kind IN ('movie', 'episode')),
    library_id   TEXT     REFERENCES sc_libraries (id) ON DELETE CASCADE,
    show_id      TEXT     REFERENCES sc_shows (id) ON DELETE CASCADE,
    profile_json TEXT     NOT NULL,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (library_id IS NULL OR show_id IS NULL)
);
CREATE UNIQUE INDEX sc_optimize_profiles_scope_idx
    ON sc_optimize_profiles (kind, COALESCE(library_id, ''), COALESCE(show_id, ''));
