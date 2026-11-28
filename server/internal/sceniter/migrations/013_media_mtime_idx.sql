-- Řazení podle stáří („added“) bere mtime nejnovějšího souboru místo
-- created_at záznamu v databázi. Pokrývající indexy umožní max(mtime)
-- přečíst přímo z indexu bez čtení řádků sc_media_files; staré indexy
-- nad created_at už výpisy nepoužijí.

DROP INDEX IF EXISTS sc_movies_added_idx;
DROP INDEX IF EXISTS sc_shows_added_idx;
DROP INDEX IF EXISTS sc_media_files_movie_idx;
DROP INDEX IF EXISTS sc_media_files_episode_idx;

CREATE INDEX sc_media_files_movie_idx   ON sc_media_files (movie_id, mtime DESC);
CREATE INDEX sc_media_files_episode_idx ON sc_media_files (episode_id, mtime DESC);
