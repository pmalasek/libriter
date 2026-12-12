-- -------------------------------------------------------------
--  018 – fronta trvalého převodu souborů (optimalizace knihovny)
-- -------------------------------------------------------------
--
-- Úloha převede jeden soubor podle plánu z optimize.Analyze do cílového
-- formátu a výsledek vymění za původní soubor. Plán a profil se uloží při
-- zařazení; verze zdroje (velikost a čas změny) se před převodem i před
-- výměnou ověří – změněný soubor se nepřevede.
--
-- Stavy:
--   queued     čeká ve frontě
--   running    převádí se (ffmpeg); mimo noční okno nebo při živém
--              převodu obrazu stojí, stav zůstává
--   verifying  kontrola výstupu (ffprobe, kontrolní dekódování)
--   ready      připraveno k výměně (čeká, až se soubor nepřehrává)
--   swapping   výměna souborů – moves_json je deník přesunů; po pádu
--              serveru se před startem skeneru vrátí zpět
--   done       hotovo; originál leží v backup_path (.originals)
--   restoring  obnova originálu (deník jako u výměny)
--   restored   originál vrácen na místo
--   paused     pozastaveno správcem
--   error      chyba (error), soubory na původním místě
--   cancelled  zrušeno správcem
--
-- media_file_id přežije výměnu (stejný řádek sc_media_files s novou
-- cestou), takže párování, historie i rozkoukanost zůstanou.

CREATE TABLE sc_optimize_jobs (
    id            TEXT     NOT NULL PRIMARY KEY,
    media_file_id TEXT     REFERENCES sc_media_files (id) ON DELETE SET NULL,
    kind          TEXT     NOT NULL CHECK (kind IN ('movie', 'episode')),
    title         TEXT     NOT NULL,
    source_path   TEXT     NOT NULL,  -- relativní k VIDEO_ROOT při zařazení
    source_size   INTEGER  NOT NULL,
    source_mtime  INTEGER,            -- unix čas
    profile_json  TEXT     NOT NULL,
    plan_json     TEXT     NOT NULL,
    state         TEXT     NOT NULL DEFAULT 'queued',
    progress      REAL     NOT NULL DEFAULT 0,  -- 0–1
    speed         REAL,                          -- násobek rychlosti přehrávání
    eta_seconds   INTEGER,
    work_dir      TEXT,     -- skrytá pracovní složka (relativní)
    target_path   TEXT,     -- výsledný soubor (relativní)
    backup_path   TEXT,     -- originál v .originals (relativní)
    moves_json    TEXT,     -- deník přesunů výměny / obnovy
    result_size   INTEGER,
    backup_size   INTEGER,  -- originál + přesunuté titulky
    error         TEXT,
    created_by    TEXT,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at    DATETIME,
    finished_at   DATETIME,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Jedna rozpracovaná úloha na soubor.
CREATE UNIQUE INDEX sc_optimize_jobs_active_idx ON sc_optimize_jobs (media_file_id)
    WHERE state IN ('queued', 'running', 'verifying', 'ready', 'swapping', 'restoring', 'paused');
CREATE INDEX sc_optimize_jobs_state_idx ON sc_optimize_jobs (state, created_at);
