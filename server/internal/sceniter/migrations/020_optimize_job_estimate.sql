-- -------------------------------------------------------------
--  020 – odhad doby převodu úlohy
-- -------------------------------------------------------------
--
-- est_seconds: odhad doby trvalého převodu (optimize.EstimateCost) podle
-- plánu, délky souboru a rychlosti změřené na hotových převodech. Spočítá se
-- při zařazení a přepočítá s priority; souhrn fronty („zbývá ~N h / M nocí“)
-- ho sečte dotazem bez čtení plánů.

ALTER TABLE sc_optimize_jobs ADD COLUMN est_seconds REAL NOT NULL DEFAULT 0;
