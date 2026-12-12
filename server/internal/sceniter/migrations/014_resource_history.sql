-- Historie vytížení. Součty a počty umožňují započítat i neúplné minuty
-- po restartu a vynechat chybějící údaje jednotlivých měřidel.
CREATE TABLE sc_resource_history (
    scope TEXT NOT NULL,
    step INTEGER NOT NULL,
    bucket INTEGER NOT NULL, -- začátek intervalu v unixových sekundách (UTC)
    cpu REAL NOT NULL, cpu_n INTEGER NOT NULL,
    memory REAL NOT NULL, memory_n INTEGER NOT NULL,
    rx REAL NOT NULL, tx REAL NOT NULL, net_n INTEGER NOT NULL,
    PRIMARY KEY (scope, step, bucket)
) WITHOUT ROWID;
