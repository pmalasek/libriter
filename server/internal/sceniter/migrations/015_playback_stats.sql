-- -------------------------------------------------------------
--  015 – statistiky přehrávání podle klientů a režimů
-- -------------------------------------------------------------
--
-- Jedno spuštění titulu v přehrávači = jeden řádek sc_playback. ID přehrání
-- vytváří klient; změna stopy, přetočení i opakování po chybě ho zachovají,
-- další díl dostane nové. Starší klienti ID neposílají – za ně se založí
-- jedno přehrání na uživatele, soubor a den (klient „unknown“).
--
-- file_size a file_mtime jsou verze souboru v době přehrání. Po převodu
-- souboru se statistiky staré verze nepočítají jako potíže té nové.
--
-- Sekundy se přičítají ve stejné transakci jako sc_watch_log
-- (storage.SaveProgress) a jen jednou: dávka z offline zařízení má event_id.
-- Přednačtení rozhodnutí o přehrávání, pauza, přetočení ani ruční
-- „označit jako zhlédnuté“ čas nepřidají.

CREATE TABLE sc_playback (
    play_id        TEXT     NOT NULL PRIMARY KEY,
    user_id        TEXT     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    media_file_id  TEXT     REFERENCES sc_media_files (id) ON DELETE SET NULL,
    movie_id       TEXT     REFERENCES sc_movies (id) ON DELETE CASCADE,
    episode_id     TEXT     REFERENCES sc_episodes (id) ON DELETE CASCADE,
    file_size      INTEGER,
    file_mtime     DATETIME,
    -- google_tv | android | apple_tv | ios | web_chrome | web_edge |
    -- web_firefox | web_safari | web_other | unknown
    client         TEXT     NOT NULL,
    client_version TEXT,
    started_at     DATETIME NOT NULL,
    last_at        DATETIME NOT NULL,
    -- Přechody na dražší režim po chybě přehrávače a nezdařená přehrání.
    escalations    INTEGER  NOT NULL DEFAULT 0,
    failures       INTEGER  NOT NULL DEFAULT 0,
    last_error     TEXT,
    last_error_mode TEXT
);
CREATE INDEX sc_playback_started_idx ON sc_playback (started_at);
CREATE INDEX sc_playback_media_idx   ON sc_playback (media_file_id);
CREATE INDEX sc_playback_user_idx    ON sc_playback (user_id);

-- Odkoukané sekundy jednoho přehrání po dnech (UTC), režimech a stopách.
-- reason: server (rozhodl server) | client_error (přehrávač po chybě
-- vyžádal dražší režim) | unknown (starší klient).
-- source_* je zvuková stopa souboru, delivered_* zvuk, který dostal klient.
-- Z doručení 5.1 nejde poznat, co skutečně hrály reproduktory.
CREATE TABLE sc_playback_seconds (
    play_id            TEXT    NOT NULL REFERENCES sc_playback (play_id) ON DELETE CASCADE,
    day                TEXT    NOT NULL,
    mode               TEXT    NOT NULL,
    reason             TEXT    NOT NULL,
    audio_index        INTEGER NOT NULL DEFAULT -1,
    source_codec       TEXT,
    source_channels    INTEGER,
    delivered_codec    TEXT,
    delivered_channels INTEGER,
    seconds            INTEGER NOT NULL DEFAULT 0 CHECK (seconds >= 0),
    PRIMARY KEY (play_id, day, mode, reason, audio_index)
) WITHOUT ROWID;
CREATE INDEX sc_playback_seconds_day_idx ON sc_playback_seconds (day);
