# Sceniter – filmy a seriály

Sceniter je druhý produkt na stejném serveru jako Libriter. Sdílí s ním účty,
přihlášení, role, administraci uživatelů a nasazení (jedna binárka, jedna
databáze, jeden Docker image nebo balíček `.deb`). Má vlastní webové rozhraní na vlastní doméně
a vlastní API pod `/api/v1/sceniter/`.

## Zapnutí

Sceniter je vypnutý, dokud není nastavený `VIDEO_ROOT`. Minimální konfigurace
v `.env` (Docker: v adresáři instance, balíček: `/etc/libriter/libriter.env`,
vývoj: `server/.env`):

```bash
VIDEO_ROOT=/srv/video                 # adresář s filmy a seriály (stačí čtení)
SCENITER_HOST=video.helpdesk24.works  # host, na kterém se ukáže web Sceniteru
LIBRITER_HOST=audiobooks.helpdesk24.works
TMDB_API_KEY=…                        # nepovinné, výchozí klíč pluginu TMDB
```

Po změně `sudo systemctl restart libriter`. Při startu server aplikuje migrace
modulu `sceniter` (tabulky `sc_*`). Pak admin v **Administrace → Knihovny**
vybere podsložky `VIDEO_ROOT`, které se mají procházet (viz
[Knihovny](#knihovny)).

Všechny proměnné:

| Proměnná | Výchozí | Význam |
|---|---|---|
| `VIDEO_ROOT` | – | Kořen videoknihovny. Prázdný = Sceniter vypnutý. |
| `SCENITER_IMAGE_ROOT` | vedle `COVER_ROOT`: `sceniter-images` | Plakáty a obrázky ze zdrojů metadat. |
| `SCENITER_RESCAN_MINUTES` | `0` | Pravidelný průchod knihovnou (síťové disky). |
| `TMDB_API_KEY` | – | Výchozí klíč pluginu TMDB (v3 nebo čtecí token v4); klíč uložený v administraci má přednost. |
| `PLUGIN_DIR` | `plugins/` vedle binárky, jinak `/usr/lib/mediater/plugins` | Pluginy metadat, viz [plugins.md](plugins.md). |
| `TRANSCODE_ROOT` | dočasný adresář | Pracovní adresář převodů (balíček: `/var/cache/libriter/transcode`). |
| `TRANSCODE_MAX_SESSIONS` | `2` | Kolik videí se smí najednou plně převádět (převod obrazu, vytíží CPU). |
| `TRANSCODE_MAX_LIGHT_SESSIONS` | `8` | Kolik přebalení a převodů samotného zvuku smí běžet najednou (obraz se jen kopíruje). Má vlastní strop, aby lehká přehrání neblokovala plný převod a naopak. |
| `TRANSCODE_IDLE_SECONDS` | `60` | Převod, na který nikdo nesáhl, se ukončí a smaže. |
| `TRANSCODE_MAX_HEIGHT` | `1080` | Strop výšky obrazu při plném převodu. |
| `OPTIMIZE_NICE` | `19` | Priorita procesu FFmpeg fronty (`nice`). |
| `OPTIMIZE_THREADS` | `0` | Vlákna x264 pro frontu; `0` = automaticky. |
| `OPTIMIZE_MAX_LOAD` | `0` | Pozastavit frontu při zátěži (load average na jádro) nad touto hodnotou; `0` = nehlídat. |

Zapnutí fronty převodů a její rozvrh po dnech se nastavují v administraci
(**Optimalizace → Fronta převodů**), ne v `.env`; viz
[Fronta převodů](#fronta-převodů). Dřívější `OPTIMIZE_ENABLED`
a `OPTIMIZE_WINDOW` server ignoruje a při startu na ně upozorní.
| `LIBRITER_HOST`, `SCENITER_HOST` | – | Hosty webů (čárkou oddělené). |
| `DEFAULT_PRODUCT` | `libriter` | Web pro ostatní hosty (IP adresa, localhost). |

`VIDEO_ROOT` nesmí ležet pod `/home` – služba běží s `ProtectHome=true`. Leží-li
na síťovém disku, přidejte do služby `RequiresMountsFor=` (viz komentář
v `libriter.service`) a zapněte `SCENITER_RESCAN_MINUTES`, protože sledování
změn (fsnotify) na NFS a SMB nefunguje. Když `VIDEO_ROOT` nebo složka knihovny
při průchodu chybí (disk není připojený, složka přejmenovaná), scanner v ní
nic nemaže.

## Knihovny

Knihovna je podsložka přímo pod `VIDEO_ROOT`. Nastavuje ji admin v
**Administrace → Knihovny** (platí pro všechny uživatele):

| Vlastnost | Význam |
|---|---|
| Složka | Podsložka `VIDEO_ROOT`; nabízejí se jen ty, které knihovnou ještě nejsou. |
| Typ | Filmy, nebo seriály – určuje, jak scanner soubory zařadí. Po založení ho nejde změnit. |
| Zobrazovaný název | Položka v menu a nadpis řádku na domovské stránce. |
| Ikona | Ikona v menu a na dlaždici v *Procházet*; bez volby podle typu (filmový pás / televize). |
| Jazyk metadat | Jazyk, ve kterém zdroj vrací názvy a popisy (ISO 639-1). |
| Výchozí zdroj metadat | Plugin, se kterým se tituly párují automaticky; bez zdroje se nepárují. |
| Zapnutá | Vypnutá knihovna se neprochází ani nezobrazuje, data zůstávají. |

Například:

| Složka | Typ | Zdroj |
|---|---|---|
| Filmy | filmy | ČSFD |
| Dokumenty | filmy | ČSFD |
| Seriály | seriály | TMDB |
| Dokumentární cykly | seriály | ČSFD |

Pořadí knihoven (šipky) je pořadí v menu a na domovské stránce. Smazání
knihovny smaže z databáze její tituly včetně rozkoukanosti a hodnocení;
soubory na disku zůstávají. Soubory mimo knihovny scanner ignoruje.

### Web: domovská stránka a Procházet

Domovská stránka začíná bannerem doporučených titulů – nejnovějších s obrázkem
pozadí, střídavě z knihoven (nejvýš pět, samy se střídají). Pod ním jsou police
*Pokračovat ve sledování*, nově přidané v každé knihovně a *Chci vidět*.
„Nově přidané“ i řazení **Přidáno** se řídí časem změny (mtime) nejnovějšího
souboru titulu – u seriálu přes soubory všech dílů – ne datem, kdy titul
vznikl v databázi (pole `latest_file_at` u filmu, `latest_episode_at`
u seriálu). Štítek **Nové** dostane titul, jehož nejnovější soubor je mladší
14 dní, **4K** titul, jehož největší soubor má obraz 4K.

Na telefonu vede spodní lišta na Domů, **Procházet**, Hledat a Chci vidět;
Procházet ukazuje knihovny jako dlaždice s obrázkem z jejich obsahu (pozadí
nejlépe hodnoceného titulu), ikonou a počtem titulů. Na širší obrazovce jsou
knihovny přímo v levém panelu.

## Uspořádání souborů

Scanner zařazuje podle typu knihovny, ne podle obsahu:

```
VIDEO_ROOT/
├── Filmy/                                                    → knihovna typu „filmy“
│   ├── 21 gramů (2003 - Alejandro González Iñárritu).avi    → „21 gramů“, 2003
│   ├── Křídla vášně - The Wings of the Dove (1997).avi      → „Křídla vášně“ / „The Wings of the Dove“, 1997
│   ├── Křídla vášně - The Wings of the Dove (1997).srt      → titulky k filmu výš
│   ├── 22.míle.2018.Mile.22.BRRip.720p.x264.AC3.CZ.mkv      → „22 míle“, 2018
│   ├── Pelíšky (1999).cd1.avi, Pelíšky (1999).cd2.avi         → jeden film „Pelíšky“, 1999 (dva díly)
│   └── Divadelní hry/Lakomec.avi                              → „Lakomec“; podsložka jen třídí
└── Seriály/                                                  → knihovna typu „seriály“
    └── Docent/                                               → seriál „Docent“
        ├── S01/Docent - 01x02 - Preso s mlíčkem.mkv          → 1. řada, 2. díl „Preso s mlíčkem“
        └── S03/Docent - 02. díl - Příliš mnoho podezřelých.mkv → 3. řada (z adresáře), 2. díl
```

- **Knihovna filmů**: každý soubor je film sám, i v podsložce. Podsložky
  („Divadelní hry“, „Detektivky Hany Proškové“) jen třídí a do názvu ani
  roku nevstupují. Díly jednoho filmu ve stejné složce (`cd1`/`cd2`,
  `part1`, `disk1`) jsou jeden film. Název končí
  rokem v závorce nebo prvním rokem či značkou vydání (`720p`, `BRRip`,
  `x264`, `CZ`, `Dabing`…). „Český název - Original Title“ se rozdělí na název
  a původní název. Úvodní značky (`!(Dokument)-`, `[CZ]`) se zahodí a název
  bez mezer s pomlčkami (`Nigel-Marven-a-Invaze`) se rozdělí na slova.
- **Knihovna seriálů**: první podadresář je seriál (pořadové číslo
  `02. ` na začátku se zahodí), další úroveň řada (`S03`, `Season 3`,
  `Série 3`, `3. řada`). Díl se pozná podle `S01E02`, `1x02`, `e01`,
  `02. díl` nebo `Díl 2`; díl bez čísla dostane pořadí podle názvu souboru.
  Díl ležící přímo v knihovně patří seriálu podle textu před číslem dílu
  (`Show.Name.S02E05.mkv`). Rok seriálu se vezme z adresáře, jinak z názvu dílu.
- **Titulky** vedle videa se stejným začátkem názvu: `Film.srt`, `Film.cs.srt`,
  `Film.forced.cze.srt`. Formáty SRT, VTT, ASS/SSA. České titulky ve
  Windows-1250 se převedou správně.
- Přeskakuje se `@eaDir`, `#recycle`, `.vsmeta` (Synology), `*.part`, skryté
  soubory a ukázky (`sample`).

Ručně opravený název (editor, tlačítko Upravit) scanner nepřepíše; soubor,
který už v knihovně je, se nepřeřadí jinam. Výjimkou jsou filmy založené
starší verzí podle podsložky: ty se při průchodu rozdělí na filmy podle
souborů (film s jediným souborem si nechá metadata, sdružený se páruje znovu).

## Metadata

Metadata dodávají **pluginy** – samostatné programy, které server spouští pro
každý dotaz (protokol: [plugins.md](plugins.md)). Balíček obsahuje:

| Plugin | Filmy | Seriály | Poznámka |
|---|---|---|---|
| `csfd` | ✓ | ✓ | ČSFD, česky; scraping webu (odstup 2 s), řady a názvy dílů, hodnocení v %. |
| `tmdb` | ✓ | ✓ | The Movie Database, libovolný jazyk; potřebuje API klíč. Dává i IMDb ID. |
| `tvmaze` | – | ✓ | TVmaze, anglicky, bez klíče; dává IMDb a TheTVDB ID. |

IMDb samostatný zdroj nemá: oficiální API je placené a web blokuje scraping.
ID z IMDb ukládají `tmdb` a `tvmaze`, detail titulu na něj (a na ostatní
databáze) odkazuje. Klíče a nastavení pluginů jsou v **Administrace → Zdroje
metadat**; tam jde i znovu načíst adresář pluginů bez restartu serveru.

Po každém průchodu knihovnou se nespárované tituly zkusí spárovat se zdrojem
knihovny v jejím jazyce. Když zdroj knihovny jistou shodu nenajde, zkusí se
postupně ostatní nainstalované zdroje, které daný druh umí (zdroj, který
právě odmítá požadavky, titul jen odloží). Automaticky se párují jen jisté shody: stejný rok
(±1) a stejný název bez diakritiky, nebo jediný výsledek se shodným názvem.
Zbytek zůstane „nespárovaný“ a admin ho spáruje ručně v **Administrace →
Párování** (nebo editor tlačítkem *Spárovat se zdrojem metadat* v detailu),
přičemž může zvolit i jiný zdroj, než má knihovna. Titul, pro který žádný zdroj
jistou shodu nenašel (v administraci „nenalezeno“), se automaticky znovu hledá až po 7 dnech (šetří
požadavky na zdroj); hned ho zkusí **Spárovat vše** v administraci nebo
vrácení titulu do stavu „nespárovaný“. Dvě verze téhož filmu ve
stejné knihovně se po spárování sloučí do jednoho titulu. *Nepárovat* titul
vyřadí z automatického párování.

**Obsazení a štáb** se ukládají jako osoby: klik na herce nebo režiséra v
detailu titulu otevře jeho stránku s filmy a seriály z knihovny. TMDB a
TVmaze dodávají i fotky osob (soubory `person-<zdroj>-<id>` v
`SCENITER_IMAGE_ROOT`), ČSFD jen ID tvůrce. Osoby se stejným jménem z
různých zdrojů sdílejí stránku i fotku. Po přechodu na verzi s osobami mají
dříve spárované tituly obsazení jen podle jmen a bez fotek – doplní je
**Administrace → Přehled → Obnovit metadata**, která znovu načte všechny
spárované tituly z jejich zdroje (u ČSFD s odstupem 2 s na dotaz). Obnova
přepíše ruční úpravy názvu a popisu, stejně jako nové spárování.

**Velké knihovny** (tisíce titulů): pro první párování nastavte knihovnám
zdroj `tmdb` – oficiální API se štědrým limitem. ČSFD je scraping webu
s ochranou proti botům; párování probíhá po jednom titulu s odstupem 2 s,
seriál stojí stránku za každý díl na disku. Když zdroj začne odmítat
požadavky, server ho pozastaví (1 až 30 minut, viz [plugins.md](plugins.md))
a párování pak samo pokračuje; v logu je to hláška *zdroj odmítá požadavky*.
ČSFD je vhodné spíš na ruční dopárování jednotlivých titulů.

Podmínky TMDB vyžadují uvést zdroj – web to dělá v patičce stránek, pokud je
plugin TMDB nainstalovaný.

## Přehrávání

Statistiky přehrávání a převod knihovny do formátu, který klienti přehrají
přímo, popisuje [Optimalizace knihovny](#optimalizace-knihovny); postup a stav
prací je v [plánu](sceniter-optimalizace-plan.md).

Klient pošle svůj profil (`web` pro Chrome, Firefox a Edge, `safari` pro
Safari, `tvos` pro Apple TV, `androidtv` pro Google TV) a server zvolí
nejlevnější režim:

| Režim | Kdy | Zátěž serveru |
|---|---|---|
| přímé přehrání | MP4/WebM s kodeky, které prohlížeč umí | žádná (soubor s Range) |
| přebalení (remux) | MKV s H.264 a AAC (např. díly Docenta) | nízká (ffmpeg `-c copy`) |
| převod zvuku | obraz v pořádku, zvuk AC3/DTS (CZ dabing v Chrome) | nízká |
| plný převod | AVI/Xvid, MPEG-4, HEVC mimo Safari, 10bit H.264 | vysoká (libx264) |

Převody běží jako HLS (fMP4 segmenty po 6 s) v `TRANSCODE_ROOT`. Plný převod má
playlist s celou délkou filmu: přehrávač zná délku a skok dopředu restartuje
převod od zvoleného místa. U přebalení a převodu zvuku playlist během převodu
roste a přibývá rychlostí čtení disku (celý film obvykle za desítky sekund).
Skok mimo už převedenou část (i pokračování v rozkoukaném) spustí převod znovu
od klíčového snímku před cílem: klient (web i TV) pošle `start=` v adrese master
playlistu a čas skutečného začátku si přečte z `#EXT-X-SESSION-DATA`
`cz.sceniter.start` (nula časové osy nového playlistu). Když přímé přehrání v
prohlížeči selže, přehrávač sám zkusí přebalení a pak plný převod.

Zvukové stopy se přepínají v přehrávači (nový převod od stejného místa).
Bez ruční volby server vybere stopu takto: preferovaný jazyk (poslední ručně
zvolený jazyk zvuku na zařízení, jinak jazyk výchozí stopy), v něm nejlepší
stopa, kterou klient umí – kvůli 5.1 nikdy nepřepne dabing na jiný jazyk.
Komentáře a audiopopis přeskočí. **Zvuk 5.1** dostanou Apple TV (pokud
v Nastavení není *Vynutit stereo*) a Google TV se zapnutým prostorovým zvukem:
podporovaná 5.1 stopa (AC3, E-AC3, AAC) se kopíruje i při plném převodu
obrazu, DTS se pro ně převede na AC3 5.1 640 kb/s. Web a telefony dostávají
AAC stereo. Když přehrání s 5.1 selže, přehrávač nejdřív zkusí stereo
(důvod `audio_fallback` ve statistikách) a teprve pak dražší režim.
Poměr stran jde v přehrávači přepnout ručně (Automaticky / 4:3 / 16:9) pro
soubory, které ho mají zapsaný špatně (např. 4:3 obraz uložený jako 768×432
se čtvercovými pixely). Volba se uloží k filmu či seriálu a platí pro všechny.
Titulky: textové vložené stopy i soubory vedle videa se převádějí do WebVTT;
obrázkové (PGS, VobSub – vložené i `.sup` / `.sub` vedle videa) zobrazit
nejdou a přehrávač je nenabízí.

Běžící převody vidí admin v **Administrace → Převody** – titul (film, nebo seriál
s dílem), uživatele, režim a čas – a může je ukončit.

Rozkoukanost se ukládá každých 10 s, při pauze a při odchodu ze stránky.
Platí novější záznam (`recorded_at`), takže starší událost z jiného zařízení
novější pozici nepřepíše. Dokoukáno je od 90 % délky nebo méně než 3 minuty
před koncem.

## Vytížení a převody v administraci

Na `/admin` jsou grafy CPU, využité paměti a rychlosti příjmu a odesílání dat.
V Dockeru s cgroup v2 ukazují společný kontejner Libriteru a Sceniteru včetně
FFmpegu. Sto procent CPU odpovídá celé dostupné kapacitě včetně případné
kvóty. Od paměti se odečítá neaktivní souborová cache. Mimo kontejner se
na Linuxu měří celý stroj. Síť nezahrnuje loopback.

| Období | Jeden bod |
|---|---|
| Živě (posledních 5 minut) | měření každých 5 sekund |
| Dnes od půlnoci podle prohlížeče | průměr za 5 minut |
| Posledních 7 dní | hodinový průměr |
| Posledních 30 dní | průměr za 3 hodiny |
| Posledních 365 dní | denní průměr (UTC) |

Živá řada je v paměti. Server průběžně ukládá souhrny do SQLite i při
zavřené administraci, zpravidla jednou za minutu. Historie začíná nasazením
této verze. Neúplné intervaly obsahují průměr jen z dostupných měření.

Na `/admin/transcode` je u každého titulu vidět přebalení, převod samotného
zvuku nebo převod obrazu, včetně vybrané zvukové stopy a cílových formátů
(i výstupního zvuku, např. „AC-3 5.1 · 640 kb/s“).
Stav „Hotovo“ znamená, že FFmpeg doběhl, ale přehrávač může dál číst segmenty.

## Optimalizace knihovny

Cíl: aby co nejvíc souborů hrály všechny klienty přímo nebo jen přebalením
a server nemusel převádět za běhu.

### Statistiky přehrávání

Klienti posílají s každou pozicí (`PUT /progress`, `/progress/sync`) ID
přehrání, druh klienta (`web_chrome`, `web_edge`, `web_firefox`, `web_safari`,
`google_tv`, `android`, `apple_tv`, `ios`…), verzi, režim, důvod změny režimu
a stopu. Server přičte uznané sekundy právě jednou (`sc_playback`,
`sc_playback_seconds`) po dnech UTC, souboru a jeho verzi (velikost + mtime).
Chyby před první sekundou hlásí přehrávač zvlášť (`POST /playback/error`).
Starší klienti bez těchto polí se počítají jako `unknown`. Přehled je
v **Administrace → Sledování → Zařízení**: hodiny a podíl režimů podle
klienta, rozhodnutí serveru × přechod na dražší režim po chybě a soubory,
které server nejčastěji převádí. Data přibývají od nasazení, zpětně se
nedopočítávají.

### Cílový formát

| Vrstva | Hodnota |
|---|---|
| Kontejner | MP4, `+faststart` |
| Obraz | H.264 High, 8 bitů, `yuv420p`, x264 `slow`, CRF 21 film / 23 díl; nejvýš 1280×720 film / 640×360 díl, nikdy nezvětšovat, čtvercové pixely, prokládaný obraz `bwdif`; HDR (HDR10, HLG) → SDR BT.709 tone mappingem (`zscale` + `tonemap=hable`) |
| Zvuk | první a výchozí AAC stereo (160 kb/s film / 128 kb/s díl) pro každý jazyk; původní AC3 / E-AC3 / AAC 5.1 beze změny jako další stopa, DTS → AC3 5.1 640 kb/s |
| Titulky | vložené textové (SRT, WebVTT) a externí `.srt` / `.vtt` vedle videa → do MP4 jako `mov_text`; ASS/SSA → vyjmout vedle videa jako `Film.<jazyk>.ass`; obrázkové PGS/VobSub → k ruční kontrole, soubor zůstane MKV (s „Převést i tak“ PGS vedle videa jako `Film.<jazyk>.sup`, VobSub se zahodí) |
| Ostatní | kapitoly, jazyky, názvy stop, příznaky výchozí / vynucené |

Zásah je vždy nejmenší možný: vyhovující soubor zůstane, kvůli obalu, zvuku
nebo titulkům se jen přebalí (obraz se kopíruje), obraz se překóduje jen při
nekompatibilním kodeku (Xvid, MPEG-2, 10bit…) nebo rozměrech nad cílem.
HEVC v cílové velikosti se nepřevádí automaticky (H.264 by soubor zvětšil),
seznam ukáže dopad na web. HDR se vždy překóduje na SDR – přímo ho hraje jen
HDR televize, jinde má vybledlé barvy; HDR vzhled se tím ztratí. Dolby Vision
profil 5 (bez HDR10 vrstvy) tone mapping správně nepřevede – výsledek
zkontrolujte. 7.1 / Atmos, obrázkové titulky a soubory bez údajů z ffprobe
jsou k ruční kontrole.

**Převést i tak.** U souboru k ruční kontrole kvůli obrázkovým titulkům nebo
zvuku nad 5.1 ukáže seznam náhled převodu se souhlasem se ztrátou
a tlačítko **Převést i tak** (ve filtru *K ruční kontrole* i hromadně).
Potvrzení vypíše, co se ztratí:

- titulky PGS se beze změny vyjmou vedle videa jako `.sup` (Sceniter je
  neukazuje, Kodi, VLC či Plex ano; obnova originálu je smaže), titulky DVD
  (VobSub) se zahodí – ffmpeg je neumí zapsat jako `.idx`/`.sub`,
- zvuk 7.1, TrueHD a Atmos se převede na AC3 5.1 a přibude AAC stereo
  (E-AC3 5.1 s Atmos se jen zkopíruje),
- obraz se převede jako u běžného převodu, je-li třeba.

Originál zůstane v `.originals`, převod jde vrátit. Soubor bez údajů
z ffprobe vynutit nejde.

### Stránka Optimalizace

**Administrace → Optimalizace** (`/admin/optimization`) má tři pohledy:

- **Doporučení** – soubory s důvodem, navrženým výstupem, režimem přehrávání
  pro jednotlivé klienty před a po převodu, minutami převodu za 90 dní
  a velikostí. Cíl *Kompatibilita i místo* (výchozí), *Jen kompatibilita*
  nebo *Jen úspora místa*; filtry knihovna, druh, doporučení, operace,
  priorita, klient, 5.1 a hledání. Řazení: k převodu podle **priority**
  (viz [Priorita převodů](#priorita-převodů)), pak k ruční kontrole, nakonec
  vyhovující. Zaškrtnuté soubory nebo všechny podle filtru jde **zařadit do
  fronty**; uloží se plán, profil a priorita platné v tu chvíli. Soubory
  k ruční kontrole, bez potřeby převodu, už zařazené nebo v knihovně bez
  zápisu se přeskočí (souhrn ukáže proč). Soubor s úlohou ve frontě mezi
  doporučeními není – seznam jen řekne, kolik jich ve frontě je, a odkáže
  na ni; po zrušení nebo obnově se vrátí, pokud ho analýza dál doporučuje.
  Soubory se staršími údaji z ffprobe (před `probe_version` 2) se po každé
  kontrole knihovny samy na pozadí znovu prozkoumají – soubor po souboru,
  s přestávkou během průchodu knihovnou; poznámka nad seznamem ukáže počet,
  průběh a tlačítka **Prozkoumat teď** a **Zastavit** (ručně zastavené se
  samo znovu nespustí). Pohled **Podle seriálu** sečte
  díly po seriálech (díly k převodu, ve frontě, velikost, minuty převodu,
  součet priorit); **Zařadit** zařadí celý seriál, kliknutí na název ukáže
  jeho díly.
- **Fronta převodů** – nastavení fronty (zapnutí a rozvrh po dnech), stav
  (proč stojí), počty podle stavu a odhad: kolik souborů čeká, jak dlouho
  převod zabere a kdy podle rozvrhu skončí. Úlohy po stránkách s filtrem stavu
  a hledáním, s prioritou, odhadem doby, postupem, rychlostí a chybou. Akce
  spustit hned, pozastavit, pokračovat, zrušit, zkusit znovu, obnovit
  originál – u jedné úlohy i hromadně. **Vyčistit dokončené** smaže z fronty
  zrušené, chybné, obnovené a hotové úlohy bez originálu; hotové
  s originálem zůstanou kvůli obnově.
- **Originály** – nahrazené originály po stránkách s hledáním, součty za
  celý filtr a skutečně volné místo v každé knihovně; obnovit, nebo smazat
  (nevratné) – jednotlivě i hromadně. Nic se nemaže samo.

Hromadné akce: zaškrtnout úlohy, celou stránku, nebo **vybrat vše podle
filtru** (i na dalších stránkách). Dávku provádí server na pozadí – obnova
stovek originálů přesouvá soubory a trvá déle, než vydrží jeden požadavek.
Naráz běží jedna dávka; nad seznamem je vidět postup, přeskočené úlohy
(mezitím v jiném stavu), prvních 20 chyb a tlačítko **Zastavit**, které
dávku ukončí po rozpracované položce. Obnova, mazání originálů a zrušení
se potvrzují; mazání ukáže počet a velikost.

Tlačítko **Profily převodu** upraví cílové rozměry, CRF, rychlost x264
a datový tok sterea pro filmy a díly, celkově nebo pro jednu knihovnu.
Změna profilu nic nespustí, platí pro soubory zařazené později.

### Fronta převodů

Fronta (`sc_optimize_jobs`) převádí jeden soubor najednou s nízkou prioritou.
**Zapnutí a rozvrh po dnech v týdnu** se nastavují nahoře v pohledu
Fronta převodů a platí hned, bez restartu. Každý den jde vypnout, nebo mu
dát okno od–do (místní čas serveru) či **Celý den** – třeba všední dny
v noci a víkend celý. Okno přes půlnoc patří ke dni, kdy začíná (pátek
22:00–06:00 převádí i v sobotu do 6:00); stejné časy od i do = celý den.
**Všem dnům jako pondělí** zkopíruje první řádek. Rozvrh se ukládá do
společné tabulky `settings` pod klíčem `sceniter.optimize_queue`; bez
záznamu platí vypnuto a každý den 00:00–06:00. Dříve uložené jedno okno se
načte pro všechny dny. Vypnutá fronta úlohy přijme, ale nespustí.

FFmpeg se pozastaví (SIGSTOP) mimo okno, při vypnutí fronty, při živém plném
převodu pro přehrávání nebo při zátěži nad `OPTIMIZE_MAX_LOAD`. Rozběhnutý
převod se po konci okna pozastaví a v dalším okně pokračuje.

**Spustit hned** (vynucení) převede úlohu i mimo okno a při vypnuté frontě;
vynucené úlohy jdou na řadu první a hotovou vynucenou úlohu fronta vymění
i při vypnutí. Živý převod při přehrávání a zátěž ji dál pozastaví.
Pozastavení, zrušení a opakování vynucení zruší.

Pořadí: vynucené, pak podle priority, pak podle času zařazení.

Postup úlohy:

1. ověří, že se zdroj nezměnil (cesta, velikost, mtime) a do složky jde zapsat,
2. převede do skryté pracovní složky `<knihovna>/.optimize/<úloha>` (stejný
   souborový systém, skener ji přeskakuje); externí titulky nejdřív do UTF-8,
3. ověří výstup: ffprobe (délka, stopy, jazyky, kanály, rozměry) a kontrolní
   dekódování začátku a konce; při cíli *jen úspora* nesmí být výstup větší.
   Délka smí se zdrojem nesedět o 2 s nebo 1 %; když nesedí, změří se
   skutečná délka originálu jeho přečtením bez převodu (hlavička AVI bývá
   špatně) a výstup se porovná s ní,
4. počká, dokud se soubor přehrává,
5. pod zámkem skeneru zapíše plán přesunů do úlohy, originál a vložené externí
   titulky přesune do `<knihovna>/.originals/…`, výstup na místo
   (`Film.mkv` → `Film.mp4`, kolize cílové cesty úlohu zastaví) a v jedné
   transakci aktualizuje stávající řádek `sc_media_files` – ID souboru,
   párování, rozkoukanost a historie zůstanou. Běžící HLS relace souboru
   se ukončí.

Po pádu serveru se před startem skeneru nedokončené výměny vrátí podle
zapsaných kroků; rozpracované převody začnou znovu. Obnova originálu jde
stejnou cestou: převedený soubor a vyjmuté titulky do koše `.trash`, originál
zpět, soubor se znovu načte. Pozastavení běžící úlohy převod zahodí a po
pokračování začne od začátku.

Postup nasazení: po nasazení je fronta vypnutá (statistiky, doporučení a 5.1
fungují hned), ověřit 5.1 na skutečné Google TV i Apple TV, pak frontu zapnout
v administraci a převést pilotní desítky souborů. Návrat při potížích:
vypnout frontu přepínačem (bez restartu) – běžící převod se pozastaví;
nedokončené výměny se po restartu vrátí, originály zůstávají v `.originals`
a jde je hromadně obnovit.

### Priorita převodů

Každý soubor k převodu má **prioritu = přínos / cena** (číslo v seznamu
a ve frontě, v popisku rozpad):

- **Přínos** – kolik živé práce serveru převod ušetří, ve vážených
  sekundách:
  - historie přehrávání za 90 dní: převod obrazu × 1, převod zvuku × 0,2,
    přebalení × 0,05,
  - zájem bez historie – odhad jednoho zhlédnutí v nejdražším dnešním
    režimu: rozkoukaný titul (nebo seriál sledovaný za 60 dní) × 1,
    v seznamu „Chci vidět“ × 0,6, přidaný za 30 dní × 0,4,
  - technický základ podle počtu klientů, kteří soubor nehrají přímo,
  - nakonec malá váha za ušetřené místo.
- **Cena** – odhad doby převodu: délka / rychlost; nové kódování obrazu podle
  počtu pixelů výstupu, přebalení a zvuk zlomek. Rychlosti se kalibrují
  z dokončených úloh (medián, od tří převodů), do té doby platí výchozí
  (1,2× pro 720p, 40× bez kódování obrazu).

Rychlé výhry (přebalení nebo zvuk často převáděného titulu) tak jdou první,
úspora místa nakonec. Priorita a odhad doby se uloží při zařazení a fronta je
každých 30 minut přepočítá podle aktuálních statistik (plán úlohy zůstává).
Stejné odhady dávají souhrn fronty „čeká N souborů, převod ~X“ a podle
rozvrhu dnů i odhad, kdy bude hotovo.

Výkon pro velké knihovny: analýza celé knihovny se drží v paměti (pro každý
cíl) a zneplatní ji změna knihovny, uložení profilu nebo výměna či obnova
souboru; statistiky a zájem se obnoví nejpozději po 10 minutách. Filtry,
řazení a stránkování běží nad ní. Fronta a Originály se stránkují
v databázi, výpis fronty neposílá plány, zařazení zapisuje po dávkách
v transakcích a zápis do knihovny ověří jednou. Orientačně při 10 000
souborech: první analýza ~0,2 s, stránka z cache ~10 ms, stránka fronty
s 9 000 úlohami ~10 ms.

## API

Vše pod `/api/v1/sceniter`. Přehrávací cesty nesou streamovací token v adrese
(`?t=`, vydává ho `GET /auth/stream-token` nebo rovnou `/playback`).

| Metoda a cesta | Role | Popis |
|---|---|---|
| `GET /config` | přihlášený | Je Sceniter zapnutý, zdroje metadat, převody |
| `GET /home` | reader | Pokračovat, nově přidané po knihovnách, seznam |
| `GET /libraries` | reader | Zapnuté knihovny v pořadí (menu) |
| `GET /movies`, `/shows` | reader | Výpis (`?library=&q=&genre=&sort=title\|year\|added\|rating`; `added` = čas nejnovějšího souboru) |
| `GET /movies/{id}`, `/shows/{id}`, `/episodes/{id}` | reader | Detail se soubory, obsazením a stavem uživatele |
| `GET /movies/{id}/similar`, `/shows/{id}/similar` | reader | Podobné tituly (stejná knihovna, společné žánry) |
| `GET /people/{id}` | reader | Osoba a její filmy a seriály v knihovně |
| `GET /genres`, `/search?q=` | reader | Žánry, hledání (tituly i osoby) |
| `GET /media/{id}/playback?profile=&audio=&mode=&surround=&stereo=&lang=` | reader | Rozhodnutí o přehrávání a adresy (`surround=1` povolí AC3/E-AC3 u `androidtv`, `stereo=1` vynutí stereo, `lang` = preferovaný jazyk zvuku) |
| `GET /media/{id}/stream?t=` | token | Soubor tak, jak je (Range) |
| `GET /media/{id}/hls/master.m3u8?t=&mode=&audio=&aout=` | token | Spustí převod, master playlist (`aout` = výstupní zvuk `copy`/`aac`/`ac3`, adresu skládá `/playback`) |
| `GET /hls/{session}/{file}?t=` | token | Media playlist, `init.mp4`, segmenty |
| `DELETE /hls/{session}?t=`, `POST /hls/{session}/stop?t=` | token | Ukončí převod |
| `GET /media/{id}/subtitles/{key}.vtt?t=` | token | Titulky ve WebVTT (`s<index>` / `x<uuid>`) |
| `GET /images/{name}` | veřejné | Plakát nebo obrázek |
| `GET /progress`, `PUT /progress` | reader | Rozkoukanost; 409 = na serveru je novější. Volitelně `play_id`, `client`, `client_version`, `mode`, `mode_reason`, `audio_index` pro statistiky |
| `POST /playback/error` | reader | Chyba přehrávače (`play_id`, titul, soubor, klient, režim, kód) do statistik |
| `POST /progress/sync` | reader | Dávka s `event_id` (offline klienti) |
| `PUT /progress/{movie\|episode}/{id}/watched`, `DELETE /progress/…` | reader | Zhlédnuto / nezhlédnuto |
| `GET /watchlist`, `PUT\|DELETE /watchlist/{movie\|show}/{id}` | reader | Seznam „chci vidět“ |
| `PUT /ratings/{movie\|show}/{id}` | reader | Hodnocení 1–10 nebo `null` |
| `PUT /aspect/{movie\|show}/{id}` | reader | Ruční poměr stran pro přehrávač `4:3` / `16:9` nebo `null` (zpět na výchozí); platí jen pro volajícího uživatele |
| `PATCH /movies/{id}`, `/shows/{id}` | editor | Ruční úprava názvu, roku, popisu |
| `GET /metadata/providers` | editor | Zdroje video metadat (pluginy) |
| `GET /metadata/search?kind=&q=&year=&provider=&language=&title=` | editor | Hledání u zdroje; bez `provider` zdroj knihovny titulu |
| `PUT /movies/{id}/match` `{"provider","id"}`, `DELETE …/match`, `PUT …/ignore` (i `shows`) | editor | Párování se zdrojem |
| `GET\|POST /admin/libraries`, `PATCH\|DELETE /admin/libraries/{id}` | admin | Správa knihoven |
| `GET /admin/libraries/candidates`, `PUT /admin/libraries/order` | admin | Volné složky `VIDEO_ROOT`, pořadí knihoven |
| `GET /admin/scanner`, `POST /admin/scanner/rescan` | admin | Stav a spuštění průchodu |
| `POST /admin/scanner/reprobe`, `POST /admin/scanner/reprobe/cancel` | admin | Znovuprozkoumání souborů se staršími údaji z ffprobe; průběh v `reprobe` stavu scanneru |
| `POST /admin/metadata/match-all`, `GET /admin/metadata/match` | admin | Automatické párování, jeho průběh |
| `POST /admin/metadata/refresh-all`, `GET /admin/metadata/refresh` | admin | Obnova metadat spárovaných titulů, její průběh |
| `GET /admin/library/unmatched`, `GET /admin/stats` | admin | Nespárované tituly, statistiky |
| `GET /admin/resources?period=live\|today\|week\|month\|year` | admin | Vytížení, pro dnešek volitelně `midnight` v unixových milisekundách |
| `GET /admin/transcode`, `DELETE /admin/transcode/{session}` | admin | Převody, vstupní stopy a stav FFmpegu |
| `GET /admin/watching` | admin | Přehled sledování po uživatelích: celkový čas, počet titulů, poslední sledování |
| `GET /admin/playback-stats?days=30&library=` | admin | Statistiky přehrávání podle klienta a režimu, nejčastěji převáděné soubory |
| `GET /admin/optimization?goal=&library=&kind=&action=&operation=&priority=&client=&surround=&q=&page=` | admin | Doporučení převodu s počty (jen čtení) |
| `GET\|PUT /admin/optimization/profiles` | admin | Profily převodu; `PUT {kind, library_id?, show_id?, profile}`, `profile: null` přepis smaže |
| `GET /admin/optimization/shows?<filtry>&page=` | admin | Doporučení po seriálech (díly, k převodu, ve frontě, velikost, priorita) |
| `GET /admin/optimization/jobs?state=&q=&page=&per_page=`, `POST /admin/optimization/jobs?<filtry>` `{media_ids, all, accept_loss}` | admin | Stránka fronty bez plánů, stav (`status`, i `bulk`), počty, odhad (`summary`) a `clearable`; zařazení vybraných nebo všech podle filtru, s `accept_loss` i souborů k ruční kontrole s plánem „Převést i tak“ (`force_plan` v seznamu) (503 = fronta není k dispozici) |
| `PUT /admin/optimization/settings` `{enabled, days: [{on, start, end}] ×7}` | admin | Zapnutí fronty a okna po dnech od pondělí (`HH:MM`); platí hned |
| `POST /admin/optimization/jobs/bulk` `{action, job_ids}` nebo `{action, filter: {state, q, originals}}` | admin | Hromadná akce na pozadí → 202 `{total}`; průběh ve `status.bulk`; 409 = jiná dávka běží |
| `POST /admin/optimization/jobs/bulk/cancel` | admin | Zastaví hromadnou akci po rozpracované položce |
| `POST /admin/optimization/jobs/{id}/{pause\|resume\|cancel\|retry\|force\|restore\|delete_original}` | admin | Akce nad úlohou (409 = v tomto stavu nejde) |
| `POST /admin/optimization/jobs/clear` | admin | Smaže dokončené úlohy (zrušené, chybné, obnovené, hotové bez originálu) → `{removed}` |
| `GET /admin/optimization/originals?q=&page=&per_page=` | admin | Stránka originálů, součty za filtr, volné místo po knihovnách, poslední hromadná akce |
| `GET /admin/watching/{userId}?days=90` | admin | Sledování jednoho uživatele po dnech: titul (u epizody seriál, řada a díl), sekundy, první a poslední čas |

Poměr stran nastavený uživatelem se ukládá zvlášť pro každého
(`sc_user_aspect`); bez vlastní volby platí sdílená hodnota titulu, jinak
poměr podle souboru. Tvar API se tím nezměnil.

Statistika sledování (`sc_watch_history`) se zapisuje s každým uložením
pozice – titul × den se součtem sekund a časem prvního a posledního
sledování. Zpětně se nedopočítává; data přibývají až od verze, která ji
přidala. „Označit jako nezhlédnuté“ historii nemaže, smazání uživatele ano.

Chyby mají stejný tvar jako v Libriteru: `{"error": "…", "code": "sceniter.disabled"}`.

## TV a mobilní aplikace (Apple TV, Google TV, iPhone, iPad, Android)

Jen přehrávač – prohlížení knihoven, detail, hledání a přehrávání, žádné úpravy.
Zdroj je v `sceniter-tv/` (Expo + react-native-tvos + expo-video, jedna
codebase pro všechny platformy). Nejde o npm workspace: fork React Native by se
v jednom stromu pobil s mobilem Libriteru, proto má vlastní `node_modules`
a `package-lock.json`; `sceniter-shared` a `core-shared` bere Metro přímo ze
zdrojů. Recepty: `just tv-start`, `tv-android`, `tv-ios`, `phone-ios`, `tv-apk`,
`tv-aab`, `tv-ipa`, `phone-ipa`, `tv-testflight`, `phone-testflight`, `tv-release`.

**Jedna aplikace pro televizi i telefon.** Identita je společná
(`cz.sceniter.tv`, jeden záznam v Google Play i App Store, společná verze).
Na Androidu je to jedno AAB s `LAUNCHER` i `LEANBACK_LAUNCHER`; televizní nebo
dotykové rozhraní se volí za běhu podle `Platform.isTV` (`src/lib/device.ts`),
proto se nepoužívají soubory `*.tv.tsx`, ale větvení v kódu. iOS a tvOS jsou
dvě SDK – `ios/` se generuje pro jeden cíl (`ios/.target`) a při změně se
vygeneruje znovu, takže střídání `tv-ios` a `phone-ios` prodlouží build.
Telefonní obrazovky jsou v `src/phone/` a vzhledem vycházejí z mobilního
Libriteru (spodní lišta Domů · Procházet · Hledat · Nastavení, karty, spodní
panely pro výběr). Na výšku se obsah skládá do mřížek, vodorovné rolování
je jen na šířku. Telefon se přihlašuje heslem (`/auth/login` →
`/auth/mobile-token`, stejně jako mobil Libriteru); párování kódem zůstává
jako druhá možnost. Přehrávač se na telefonu zamkne na šířku a skryje stavový
řádek (`expo-screen-orientation`, na tvOS ho autolinking vynechá – podspec
tvOS nepodporuje). Ovládání: ťuknutí ukáže lištu, dvojité ťuknutí vlevo /
vpravo přetočí o 10 s, časová osa jde táhnout, zvuk a titulky ve spodním
panelu. Obraz v obraze ani přehrávání na pozadí aplikace nemá.

**Ovládání.** Boční menu má Hledat, Domů, každou knihovnu zvlášť (název
a ikona z administrace, pořadí jako na webu) a Nastavení. Výpis knihovny má
jediné tlačítko řazení; volba se pamatuje v televizi pro každou knihovnu.
OK v menu otevře sekci a předá fokus do ní. Zpět hluboko v sekci (Domů,
knihovna) nejdřív odroluje nahoru na první položku, odtud zaměří menu, z menu
vede na Domů, z Domů ven z aplikace.

**Vzhled.** Televize je vždy tmavá; barevné téma (Midnight, Emerald, Burgundy)
se volí v Nastavení → Vzhled a pamatuje se v televizi. Bez volby převezme
téma Sceniteru spárovaného účtu. Barvy se načítají při startu, proto změna
tématu aplikaci znovu načte.

**Přehrávač.** Fokus drží posuvník: každý stisk šipky vlevo/vpravo přetočí
o 10 s (video skočí po chvíli bez stisku), držení posouvá posuvník plynule
a zrychluje s délkou držení (10 → 30 → 60 s za 0,2 s), video skočí hned po
puštění. Přetáčet jde po celé délce, i do části, kterou server ještě
nepřevedl. OK pozastaví. Dolů vede na tlačítka Zvuk a titulky, Od
začátku a Další díl. Zpět nejdřív skryje lištu, pak přehrávač zavře. V poslední
minutě dílu se nabídne další díl, po dohrání běží odpočet. React Native tvOS
posílá na Androidu do JS jen uvolnění klávesy, Přehrát/Pauzu obslouží media
session přehrávače.

**Adresa serveru.** Posledních pět serverů se pamatuje a nabízí jako
tlačítka. Kterým protokolem se televize připojí, záleží na zadání:

| Zadání | Co se zkusí |
|---|---|
| bez schématu, adresa v místní síti (privátní IPv4/IPv6, `.local`, `.lan`, `.home.arpa`, jednoslovný název) | `https://`, když selže, `http://` |
| bez schématu, veřejná doména nebo IP | jen `https://`; když selže, hláška poradí napsat `http://` výslovně |
| `https://…` | jen HTTPS |
| `http://…` | jen HTTP – přijme se, ale televize ukazuje varování o nešifrovaném spojení (i u uloženého serveru) |

Bez HTTPS putuje heslo i token čitelně po síti; doma za routerem je to
přijatelné, přes internet ne. Proto veřejná adresa nikdy nepřejde na HTTP
potichu. Cleartext v `app.json` zůstává povolený – Android neumí povolit jen
rozsahy místních IP. Mobilní aplikace Libriteru doplní k adrese bez schématu
`https://`, `http://` k veřejné adrese přijme až po potvrzení varování.

**Párování.** Televize se nepřihlašuje heslem. Po zadání adresy serveru ukáže
kód a QR; uživatel ho na telefonu nebo počítači potvrdí na stránce `/link`
(web Sceniteru i Libriteru) a televize dostane token se scope `tv` (platí jako
mobilní token, 365 dní). Stránka `/link` upozorňuje, ať uživatel párování
schválí jen tehdy, když kód vidí na své televizi – kdo kód podstrčí, dostal
by jinak přístup k účtu. Kód platí 10 minut a leží v databázi (tabulka
`device_codes`, jen hash `device_code`), takže párování přežije restart
serveru; prošlý kód televize sama nahradí novým.

Token televize smí jen to, co čtenář (i u účtu admina), a je to relace
zařízení: uživatel ji vidí ve webovém **Profilu → Zařízení** pod názvem
z párování a může ji odvolat, stejně jako **Odhlásit všude** nebo změna hesla.
Odvolaná televize dostane `401` a musí se spárovat znovu.

| Metoda a cesta | Role | Popis |
|---|---|---|
| `POST /api/v1/auth/device/start` `{"device_name"}` | veřejné | `device_code`, `user_code` (ABCD-EFGH), `verification_path`, `interval`; nejvýš 10 za 10 minut na IP |
| `POST /api/v1/auth/device/token` `{"device_code"}` | veřejné | 428 `auth.device_pending`, 429 `auth.device_slow_down`, 410 `auth.device_expired`, jinak `{token, user}`; nejvýš 60 za minutu na IP |
| `GET /api/v1/auth/device/{user_code}` | webová relace | Které zařízení se páruje |
| `POST /api/v1/auth/device/approve` `{"user_code"}` | webová relace | Schválí párování |

„Webová relace“ je přihlášení z prohlížeče; token mobilu nebo televize tu
dostane `403` `auth.web_session_required`, aby si zařízení nemohlo samo
schválit další token. Překročení limitu na IP vrací `429` `auth.rate_limited`
s `Retry-After`.

**Přehrávání** sdílí pravidla s webem (`sceniter-shared/src/playback.ts`):
eskalace režimu při chybě, keepalive převodu, ukládání pozice. U přebalení
čeká televize s pokračováním, až playlist k místu dojede. Titulky vykresluje
aplikace sama z WebVTT (AVPlayer externí titulky k přímo přehrávanému souboru
neumí), takže vypadají na obou platformách stejně. Na Android TV lze v
Nastavení zapnout **Prostorový zvuk (AC3 / E-AC3)** (výchozí vypnuto), který
pošle `surround=1` a pustí Dolby Digital 5.1 přímo do TV či receiveru bez
převodu na stereo. Apple TV bere 5.1 automaticky; v Nastavení jde **vynutit
stereo** (sestava bez Dolby). iPhone a iPad dostávají vždy stereo. Ručně
zvolený jazyk zvuku si aplikace pamatuje a posílá ho jako `lang`.

## Nasazení na helpdesk24.works

Libriter i Sceniter běží v jednom Docker kontejneru na serveru 172.24.0.46,
produkce i demo každé zvlášť. Nginx s TLS běží na tomtéž serveru a proxuje
na backend přes `127.0.0.1` (weby Libriteru) i `172.24.0.46` (weby Sceniteru
přes upstream); compose proto publikuje port na obou adresách:

| Instance | Adresář na serveru | Port (127.0.0.1 a 172.24.0.46) | Domény |
|---|---|---|---|
| produkce | `/opt/libriter` | `8081` | Libriter a Sceniter na helpdesk24.works a pem-tech.eu (seznam v hlavičce compose) |
| demo | `/opt/libriter-demo` | `8082` | libriter.demo.helpdesk24.works, sceniter.demo.helpdesk24.works |

V adresáři instance je `compose.yaml` (vzor
[docker/compose.prod.yaml](../docker/compose.prod.yaml), resp.
[compose.demo.yaml](../docker/compose.demo.yaml)), `.env` a `data/`
(databáze, obálky, obrázky, import). Compose, `.env` ani nginx se při nasazení
**nekopírují** – po změně vzoru v repozitáři je upravte na serveru ručně.
Novou verzi nasadí z vývojového stroje:

```bash
just docker-deploy demo    # nejdřív demo
just docker-deploy prod    # pak produkce (zeptá se na potvrzení)
```

Recept sestaví image, přenese ho na server (`MEDIATER_DOCKER_HOST`, výchozí
172.24.0.46), spustí `docker compose up -d` a počká na healthcheck. Podrobně
v [README – Nasazení v Dockeru](../README.md#5-nasazení-v-dockeru).

### `.env` instance

Kromě cest a hostů (`LIBRITER_HOST`, `SCENITER_HOST`, `VIDEO_ROOT`, …) musí
`.env` obsahovat:

- **`SERVER_PORT`** – `8081` (produkce), `8082` (demo); musí sedět s `ports`
  v compose.
- **`JWT_SECRET`** – aspoň 32 bajtů (`openssl rand -hex 32`). Image běží se
  `SERVER_ENV=production`, takže s krátkou nebo vzorovou hodnotou
  (`change-me-before-production`) kontejner nenastartuje.
- **`TRUSTED_PROXIES`** – adresa, ze které kontejner vidí spojení od nginxu:
  vnitřní IP nginx stroje (na něm `ip route get 172.24.0.46`, údaj `src`).
  Bez ní server bere za IP klienta adresu nginxu a limity přihlášení sdílejí
  všichni uživatelé – jeden útočník by zablokoval přihlášení všem.

### nginx

Konfigurace je v [deploy/nginx/](../deploy/nginx/):

- `libriter-upstream.conf` → `/etc/nginx/conf.d/` – upstream na
  `172.24.0.46:8081`, formát logu bez query stringu (`mediater_noquery`)
  a zóna limitu pro `/api/v1/auth/`; vše sdílí oba virtuální servery.
- `audiobooks.helpdesk24.works.conf`, `video.helpdesk24.works.conf` →
  `/etc/nginx/sites-available/` (symlink do `sites-enabled/`).

```bash
sudo cp deploy/nginx/libriter-upstream.conf /etc/nginx/conf.d/
sudo cp deploy/nginx/audiobooks.helpdesk24.works.conf deploy/nginx/video.helpdesk24.works.conf /etc/nginx/sites-available/
sudo nginx -t && sudo systemctl reload nginx
```

Co konfigurace dělá:

- **Logy bez tokenů.** Přehrávání nese token v adrese (`?t=`); formát
  `mediater_noquery` zapisuje jen cestu (`$uri`), takže token v logu nezůstane
  na žádné cestě ani doméně – i když přes doménu Sceniteru přijde požadavek
  na audio Libriteru.
- **Limit `/api/v1/auth/`** 10 požadavků za minutu na IP (burst 20), mimo
  `stream-token`, `config` a `device/token`, které klienti volají často.
  Backend má navíc vlastní limity na IP a přihlašovací jméno.
- **Hlavičky k backendu:** `X-Real-IP`, `X-Forwarded-*`; `True-Client-IP` se
  maže, aby ji klient nepodvrhl.
- **HSTS** posílá nginx (`max-age` 2 roky, `includeSubDomains`), ostatní
  bezpečnostní hlavičky (CSP, `X-Frame-Options`, …) backend. `add_header`
  uvnitř `location` ruší hlavičky ze `server` bloku – žádná location ho
  proto nemá.

Soubory jsou záměrně jen HTTP; blok `:443` a přesměrování doplní
`sudo certbot --nginx -d <doména>`. Certbot zapisuje do souboru
v `sites-available/` – při kopírování nové verze z repozitáře se jeho blok
`:443` přepíše, proto po kopírování spusťte certbot pro dotčené domény znovu
(nebo blok přeneste ručně). Když `nginx -t` hlásí neznámý upstream, chybí
`libriter-upstream.conf` v `conf.d/`; když duplicitu, je upstream definovaný
ještě v jiném souboru.

### Ověření po nasazení

```bash
curl -sI https://video.helpdesk24.works/ | grep -iE 'strict-transport|content-security|x-frame'
ssh 172.24.0.46 'ss -ltnp | grep -E ":808[12]"'      # jen 127.0.0.1 a 172.24.0.46 na :8081 / :8082
ssh 172.24.0.46 'ls -l /opt/libriter/data/libriter.db*'  # -rw------- (0600)
sudo grep -c '?t=' /var/log/nginx/video.access.log /var/log/nginx/audiobooks.access.log  # na nginx stroji – po nasazení nepřibývá
```

Dál přihlášení stejným účtem do Libriteru i Sceniteru, přehrání filmu
a kapitoly, mobilní aplikace (přihlášení, přehrání, synchronizace pozice)
a spárování televize.

### Dopady aktualizace se zabezpečením

- **Registrace** se na instancích, kde ji admin nikdy neuložil, po
  aktualizaci zavře (nově výchozí stav). Na demu ji případně zapněte
  v **Administrace → Registrace**.
- **`JWT_SECRET`** zkontrolujte v `/opt/libriter/.env` i
  `/opt/libriter-demo/.env` ještě před nasazením (viz výš).
- **`TRUSTED_PROXIES`** nastavte a po nasazení ověřte, že se limit přihlášení
  počítá na klienta (několik chybných přihlášení z jedné IP nesmí zablokovat
  jinou).
- **Staré tokeny** (vydané před verzí s relacemi zařízení) zůstávají platné
  a nejdou odvolat jednotlivě; zneplatní je změna hesla nebo **Odhlásit
  všude** v profilu. U admin účtů to po nasazení doporučujeme udělat.
- **Práva souborů:** databáze se při startu sama nastaví na `0600`; importy
  nově vznikají `0644`, takže ostatní klienti NAS do nahraných knih nemohou
  zapisovat (číst ano).
- **Mobilní a TV aplikace** fungují dál bez aktualizace; nové sestavení je
  potřeba jen kvůli novému zacházení s adresou serveru (viz výš).

## Omezení

- Obrázkové titulky (PGS, VobSub) se nezobrazí.
- Převedený soubor má stereo jako první stopu a 5.1 jako druhou; TV s 5.1
  si druhou stopu neumí vybrat při přímém přehrání, proto ji dostane
  přebalením (`-c copy`, nízká zátěž).
- Odhad velikosti po překódování obrazu není („neznámé“); odhad z krátkých
  vzorků zatím chybí.
- Pozastavená běžící úloha fronty začne po pokračování od začátku.
- Plný převod je softwarový (libx264, `veryfast`); na serveru bez GPU zvládne
  jen několik současných převodů – proto `TRANSCODE_MAX_SESSIONS`. Přebalení
  a převod zvuku se do něj nepočítají, mají vlastní `TRANSCODE_MAX_LIGHT_SESSIONS`.
- Při přebalení (MKV → HLS) se seká jen na klíčových snímcích, segmenty proto
  nemají přesně 6 s; prohlížeče to zvládají.
- Přihlášení je na každé doméně zvlášť (vlastní úložiště prohlížeče), účet je
  ale stejný.
- Uživatele, registraci a audit spravuje administrace kteréhokoli z obou webů
  (účty jsou společné).
- TV aplikace (Apple TV, Google TV) jsou v `sceniter-tv/` (viz výše).
