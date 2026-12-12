-- -------------------------------------------------------------
--  016 – podrobnější údaje z ffprobe pro optimalizaci knihovny
-- -------------------------------------------------------------
--
-- Analýza „co převést“ potřebuje vědět víc, než stačí přehrávači:
-- poměr pixelů (anamorfní zdroje), HDR (přenosová funkce), otočení,
-- snímkovou frekvenci, prokládání, rozložení kanálů a druh zvukové stopy (komentář,
-- audiopopis). probe_version 2 = soubor má tyto údaje; starší záznamy se
-- doplní při dalším průzkumu souboru (skener, převod), hromadně se NAS nečte.

ALTER TABLE sc_media_files ADD COLUMN probe_version  INTEGER NOT NULL DEFAULT 1;
ALTER TABLE sc_media_files ADD COLUMN sample_aspect  TEXT;    -- „1:1“, „64:45“ …
ALTER TABLE sc_media_files ADD COLUMN color_transfer TEXT;    -- smpte2084 / arib-std-b67 = HDR
ALTER TABLE sc_media_files ADD COLUMN rotation       INTEGER; -- stupně (90, -90, 180)
ALTER TABLE sc_media_files ADD COLUMN frame_rate     TEXT;    -- „25/1“, „24000/1001“
ALTER TABLE sc_media_files ADD COLUMN field_order    TEXT;    -- progressive | tt | bb | tb | bt

ALTER TABLE sc_streams ADD COLUMN profile            TEXT;    -- „DTS-HD MA“, „Dolby Digital Plus + Dolby Atmos“
ALTER TABLE sc_streams ADD COLUMN channel_layout     TEXT;    -- „5.1(side)“, „stereo“
ALTER TABLE sc_streams ADD COLUMN is_comment         INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sc_streams ADD COLUMN is_visual_impaired INTEGER NOT NULL DEFAULT 0;
