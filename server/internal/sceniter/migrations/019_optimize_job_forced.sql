-- -------------------------------------------------------------
--  019 – vynucení a priorita úloh fronty převodů
-- -------------------------------------------------------------
--
-- forced = 1: správce úlohu spustil ručně („Spustit hned“). Převede se i mimo
-- časové okno a při vypnuté frontě; živý převod při přehrávání a vysoká
-- zátěž ji dál pozastaví. Pozastavení, zrušení a opakování příznak smažou.
--
-- score: přínos / cena převodu (optimize.Score) – kolik živé práce serveru
-- soubor ušetří proti odhadované době převodu. Fronta bere vynucené úlohy,
-- pak podle skóre, pak podle času zařazení. Přepočítává se průběžně.

ALTER TABLE sc_optimize_jobs ADD COLUMN forced INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sc_optimize_jobs ADD COLUMN score REAL NOT NULL DEFAULT 0;

CREATE INDEX sc_optimize_jobs_next_idx ON sc_optimize_jobs (state, forced DESC, score DESC, created_at);
CREATE INDEX sc_optimize_jobs_finished_idx ON sc_optimize_jobs (state, finished_at);
