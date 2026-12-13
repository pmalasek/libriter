# Sceniter – plán statistik přehrávání a optimalizace knihovny

Stav k 13. 12. 2026 – etapy 1–5 jsou v kódu (popis provozu
v [sceniter.md](sceniter.md#optimalizace-knihovny)). Fronta převodů je po
nasazení vypnutá a zapne se v administraci (zapnutí a rozvrh po dnech už nejsou
v `.env`) až po ověření zvuku 5.1 na skutečných TV a pilotu na kopiích.
Nezaškrtnuté body níže zbývají.

Doplněno 13. 12. 2026 pro knihovny s tisíci soubory: priorita převodu
přínos / cena (živá práce serveru, kterou převod ušetří, proti odhadu doby
převodu – [popis](sceniter.md#priorita-převodů)), vynucení úlohy mimo okno,
hromadné obnovení a mazání originálů a hromadné akce ve frontě (dávka na
pozadí), stránkování a cache analýzy, pohled po seriálech, vyčištění
dokončených úloh a převod HDR na SDR tone mappingem.

Rozhodnutí z 12. 12. 2026:

- výchozí cíl je **Obojí** (kompatibilita i úspora místa) – zmenšuje se vše
  nad cílové rozměry, i soubory, které dnes hrají přímo,
- originály zůstávají v `.originals/` do ručního smazání,
- titulky: vložené textové (SRT, WebVTT) i externí `.srt` / `.vtt` vedle
  videa jdou do MP4 jako `mov_text`; ASS/SSA se vyjmou vedle videa jako
  `Film.<jazyk>.ass`; obrázkové PGS/VobSub znamenají ruční kontrolu
  a soubor zůstane MKV.

## Co má správce získat

- Přehled, na čem se přehrává a u kterých souborů musí server opakovaně
  převádět obraz nebo zvuk.
- Seznam s konkrétním důvodem, navrženou změnou, očekávaným přínosem
  a možností vybrat soubory, cílový profil a čas převodu.
- Přehrávání původního 5.1 na Google TV a Apple TV s příslušnou zvukovou
  sestavou. Stereo zůstane dostupné pro web, telefony a ostatní sestavy.

Hlavním měřítkem bude podíl sledovaných minut s převodem obrazu podle
platformy. Vedle něj sledovat podíl přímého přehrání, přebalení, převodu
samotného zvuku, chyb a použití 5.1 u titulů, kde je k dispozici.
Minuty sledování nejsou měřením času CPU. Úsporu na disku vyhodnocovat zvlášť.

## 1. Statistiky skutečného přehrávání

- [x] Oddělit druh klienta od profilu kodeků. V aplikaci použít systém
  a `isTV` pro Google TV / Android TV, Android, Apple TV a iOS / iPadOS.
  Na webu rozlišit Chrome, Edge, Firefox, Safari, ostatní a neznámé.
  Dnešní profily `androidtv`, `tvos`, `web` a `safari` ponechat kompatibilní.
- [x] Ve webovém a nativním přehrávači vytvořit ID přehrání při spuštění
  titulu. Změna stopy, přetočení nebo opakování po chybě zachová stejné ID.
  Další díl dostane nové ID. Přednačtení `GET /playback` se nezapočítá.
- [x] Rozšířit `PUT /progress` a dávkovou synchronizaci o volitelný kontext.
  Posílat ID přehrání a události, platformu, verzi aplikace, použitý režim,
  důvod změny režimu a vybranou stopu. Před změnou režimu uzavřít interval.
  Kodek, jazyk a kanály přiřadit podle souboru a stopy. Rozlišit zdrojovou
  a doručenou stopu. Z doručení 5.1 nelze odvodit výstup reproduktorů.
- [x] V migraci Sceniteru přidat záznam přehrání a součty sekund po dni UTC,
  souboru, verzi souboru, přehrání, režimu a stopě. Ve stejné transakci jako
  `storage.SaveProgress` přičíst uznané sekundy právě jednou. Počet přehrání
  počítat z unikátních ID s kladným časem. Chyby před první sekundou evidovat
  samostatně, aby byly vidět i neúspěšné starty.
- [x] Starší klienty přijmout bez nových polí. Neznámé údaje uvést zvlášť,
  historické platformy neodhadovat. Ověřit vazbu souboru k titulu a uživateli,
  ukládat omezené kódy důvodů bez URL, tokenů a plného User-Agentu.
  Při smazání účtu odstranit jeho záznamy jako u historie sledování.
- [x] V administraci rozšířit Sledování o kartu **Zařízení** s obdobím,
  filtrem knihovny, počty, hodinami, rozdělením režimů a odkazy na soubory.
  Umožnit rozlišit rozhodnutí serveru od přechodu na dražší režim po chybě.

**Ověření.** Jedno spuštění, 20 s přímo a 40 s po přechodu na převod znamená
jedno přehrání a 60 s celkem. Opakované odeslání události součet nezmění.
Pauza, přetočení, otevření detailu a ruční označení za zhlédnuté čas nepřidají.

## 2. Analýza a stránka Optimalizace

Etapa může běžet souběžně s etapou 1. Začít nad `sc_media_files`,
`sc_streams` a titulky. Použít stejnou rozhodovací logiku jako přehrávač
v [stream/decision.go](../server/internal/sceniter/stream/decision.go).
Chybějící či neúplná data označit k doplnění přes `ffprobe`. Hromadně
nečíst znovu všechny soubory z NAS.

- [x] Nabídnout cíle **Kompatibilita**, **Úspora místa** a **Obojí**
  (výchozí **Obojí**).
  U kompatibility ponechat vyšší rozlišení, pokud se obraz přehrává přímo
  a stačí úprava obalu nebo zvuku. Při novém kódování použít cílový strop.
  U úspory místa nabídnout zmenšení i pro přímo přehratelný zdroj.
- [x] Pro každý soubor a zvolený jazyk vyhodnotit režim před změnou a po ní
  pro jednotlivé klienty včetně Google TV se zapnutým i vypnutým 5.1.
  Doporučit nejmenší potřebný zásah podle tabulky. Kombinace operací povolit.

| Příklad zdroje | Doporučený zásah |
|---|---|
| MP4, H.264, AAC v cílové velikosti, bez potíží | Ponechat |
| MKV, kompatibilní obraz i zvuk, web vyžaduje přebalení | Přebalit do MP4, kopírovat stopy |
| H.264, jen AC3 5.1, web převádí zvuk | Ponechat obraz i AC3, doplnit AAC stereo |
| HEVC přehrávané přímo na TV | Ponechat při cíli kompatibility, ukázat dopad na web |
| Často převáděné Xvid nebo HEVC na webu | Převést obraz do H.264, zvuk posoudit samostatně |
| Neznámé stopy, nepřenositelné titulky | Ruční kontrola, vyřadit z dávky |
| HDR (HDR10, HLG) | Překódovat na SDR tone mappingem (`zscale` + `tonemap=hable`) |

- [x] Na `/admin/optimization` zobrazit počty a stránkovaný seznam. Uvést
  titul, díl, soubor, velikost, rozlišení, stopy, důvod, navržený výstup,
  minuty převodu a odhad změny velikosti. Filtrovat podle knihovny, druhu
  pořadu, kodeku, rozlišení, operace, 5.1, platformy a priority.
- [x] Pro kompatibilitu řadit podle minut převodu obrazu, které by změna
  odstranila, poté podle převodu zvuku a přebalení. Bez historie zobrazit
  samostatný technický odhad. U úspory řadit podle odhadovaných bajtů.
  Započítat nové stopy i případné zvětšení. Po změně zdroje statistiky staré
  verze nepoužívat jako důkaz potíží nové verze.
- [ ] U CRF nabídnout odhad velikosti z krátkých vzorků na vyžádání
  (zatím se uvádí „neznámé“).
- [x] Přidat náhled výběru pro soubor, seriál, knihovnu i všechny filtrované
  výsledky napříč stránkami (zaškrtnutí, nebo „vše podle filtru“; seriál přes
  hledání). Uložit přesný seznam ID, verze zdrojů a profil
  platný při potvrzení. Frontu zpřístupnit až v etapě 5.

**Ověření.** Výsledky odpovídají rozhodnutí přehrávače. Správce rozezná,
zda změna sníží zátěž, ušetří místo, nebo obojí. Analýza funguje i na
knihovně připojené jen pro čtení.

## 3. Výběr zvuku a zachování 5.1 při přehrávání

Nejdřív ověřit na obou TV jeden MP4 se dvěma českými stopami AAC 2.0
a AC3 5.1, potom E-AC3 a více jazyků. Výsledek určí, kdy lze bezpečně
vybírat další stopu přímo v aplikaci.

- [x] Oddělit volbu jazyka od počtu kanálů. Přednost má ruční volba,
  potom preferovaný jazyk a v něm nejlepší podporovaná stopa podle nastavení
  zařízení. Nepřepnout dabing na jiný jazyk kvůli 5.1. Odlišit komentáře
  a audiopopis. V nabídce uvést jazyk, název, kodek a kanály.
- [x] Na Google TV respektovat stávající volbu prostorového zvuku, na Apple TV
  preferovat podporovanou 5.1 stopu. Umožnit vynutit stereo. Pro web a mobil
  přednostně nabídnout AAC stereo. Při selhání zkusit kompatibilní stopu
  stejného jazyka a zaznamenat důvod.
- [ ] V `sceniter-tv/app/player.tsx` prověřit `availableAudioTracks` a
  `audioTrack` v instalovaném `expo-video`. Ověřit mapování na indexy
  z ffprobe i pro dvě stopy stejného jazyka. Přímý výběr povolit jen klientům,
  kteří potvrdí podporu. Při nejednoznačnosti použít HLS přebalení s přesně
  vybranou stopou bez překódování podporovaného zvuku. *Zatím se používá
  HLS přebalení s vybranou stopou; přímý výběr v `expo-video` není.*
- [x] V `stream/decision.go`, `handler/playback.go` a `stream/hls.go`
  oddělit převod obrazu od operace se zvukem. Dnes plný převod vždy vynutí
  AAC 2.0. Nově kopírovat podporovaný zvuk i při převodu obrazu, případně
  vytvořit AC3 5.1 pro kompatibilní TV. Do klíče HLS relace zahrnout výstupní
  audio profil a verzi souboru. Aktualizovat údaje v Administrace → Převody.

- [ ] **Ověření.** Na skutečné Google TV i Apple TV ověřit šestikanálovou ukázku
s identifikací jednotlivých kanálů přes kompatibilní sestavu. Otestovat přímé
přehrání, přebalení, živý převod obrazu, změnu jazyka, přetočení a obnovení.
Ověřit synchronizaci a slyšitelnou stereo variantu bez podpory Dolby.

## 4. Profily pro trvalý převod

Výchozí hodnoty pro pilotní vzorek. Správce může přepsat profil celkově
nebo pro knihovnu (administrace), API přijme i přepis pro seriál; profil
jednotlivé úlohy se ukládá při zařazení. Změna profilu sama nespustí žádný
převod.

| Parametr | Film | Epizoda |
|---|---|---|
| Maximální rozměry | 1280 × 720 | 640 × 360 |
| Kontejner a obraz | MP4 fast start, H.264 8 bitů, yuv420p | Stejné |
| Nové kódování obrazu | x264 slow, CRF 21 | x264 slow, CRF 23 |
| Nová kompatibilní stopa | AAC-LC stereo 160 kb/s | AAC-LC stereo 128 kb/s |
| Původní prostorový zvuk | Zachovat | Zachovat |

- [x] Nikdy nezvětšovat obraz. Zachovat zobrazovaný poměr stran včetně
  anamorfních zdrojů, snímkovou frekvenci a orientaci. Použít sudé rozměry.
  Ověřit 1920 × 1080 → 1280 × 720 nebo 640 × 360, epizodu 4:3 → 480 × 360
  při dostatečném zdroji a 320 × 240 → 320 × 240.
- [x] Zachovat původní AC3, E-AC3 a AAC 5.1 bez překódování. Pro každý
  požadovaný jazyk využít existující vhodné stereo nebo doplnit AAC ze stejné
  zvukové verze. Jako první a výchozí dát kompatibilní stopu preferovaného
  jazyka. Z mono či sterea nevytvářet umělé 5.1.
- [x] Pro DTS 5.1 nabídnout navíc AC3 5.1 pro TV a AAC pro stereo. Pokud
  se původní stopa nebo jiný obsah nedá bezpečně zachovat v zvoleném obalu,
  ponechat originál a navrhnout samostatnou kompatibilní kopii k posouzení.
  Neprovádět automatickou náhradu. Totéž platí pro neověřené 7.1, Atmos,
  obrázkové titulky či ztrátu formátování titulků. *Stav: DTS 5.1 se
  v dávce nahradí AC3 5.1 640 kb/s (seznam to označí jako ztrátové, originál
  zůstává v `.originals/`); HDR se překóduje na SDR tone mappingem;
  7.1, Atmos a obrázkové titulky jdou k ruční kontrole.*
- [x] Zkontrolovat všechny jazyky, názvy stop, výchozí a vynucené příznaky,
  kapitoly, vložené i externí titulky (pravidlo pro titulky viz rozhodnutí
  nahoře). Rozšířit `scanner/probe.go` o chybějící
  údaje pro rozhodnutí, zejména rozložení kanálů, HDR, poměr pixelů a rotaci.

**Ověření.** Na reprezentativním vzorku porovnat obraz na TV, velikost,
čas převodu, kompatibilitu a zvuk. Druhá analýza hotového souboru nesmí
navrhovat znovu stejný převod ani přidat duplicitní stopy.

## 5. Trvalá fronta a bezpečná výměna souborů

- [x] Všechny operace pod `/api/v1/sceniter/admin/optimization` omezit
  na správce. Přidat náhled, zařazení výběru, stav, pozastavení, zrušení,
  opakování a obnovu. Přijímat ID a kontrolované parametry profilu.
  Zapisovat kdo, kdy a s jakým výsledkem operaci provedl.
- [x] Úlohy uložit v SQLite. Stavy čeká → převádí → ověřuje → připraveno
  k výměně → hotovo, dále pozastaveno, chyba, zrušeno a obnoveno.
  Jedna aktivní úloha na verzi souboru. Zobrazit postup, rychlost, odhad
  dokončení, velikosti a chyby. Po restartu rozpracovaný výstup znovu ověřit
  nebo vytvořit od začátku.
- [x] Navržený výchozí provoz je jedna úloha s nízkou prioritou v okně
  00:00–06:00 místního času (rozvrh po dnech a zapnutí v administraci; vynucená úloha
  běží kdykoli). Živé přehrávání má přednost. Při vysoké zátěži
  nebo potřebě živého převodu pozastavit dávku. U knihoven bez zápisu
  ponechat jen analýzu.
- [ ] Hlídání prostoru před převodem (výstup, záloha i rezerva). Zatím
  stránka Originály jen ukazuje volné místo; plný disk skončí chybou úlohy.

### Postup jedné úlohy

1. Znovu ověřit identitu, cestu uvnitř knihovny, velikost, čas změny a stopy.
   Při změně zdroje, kolizi cíle nebo nedostupném NAS úlohu zastavit.
2. Spustit FFmpeg do pracovní složky na stejném souborovém systému jako cíl.
   Pracovní složku a oddělené zálohy vyloučit ze skenování i sledování změn.
3. Ověřit výsledek přes ffprobe a kontrolní dekódování. Porovnat délku,
   obraz, časování, stopy, jazyky a rozložení 5.1 s plánem. U cíle pouze
   pro úsporu místa nenahrazovat zdroj stejně velkým či větším souborem.
4. Výměnu odložit při aktivním přehrávání včetně přímého čtení a HLS.
   Zamknout soubor proti novému otevření, skeneru a přesunu do koše.
   Znovu ověřit zdroj a zapsat plán výměny do trvalého záznamu úlohy.
5. Uchovat původní soubor v záloze a přesunout ověřený výstup na cílovou
   cestu. V jedné DB transakci aktualizovat cestu, parametry a stopy podle
   původního `sc_media_files.id`. Skener dnes hledá podle cesty, proto při
   změně přípony výslovně zachovat stejné ID, vazbu na titul, ruční párování,
   titulky, historii a rozkoukanost. Zneplatnit staré údaje v mezipaměti.
6. Přesuny na disku a SQL netvoří jednu transakci. Před startem skeneru
   po pádu dokončit nebo vrátit nedokončené výměny podle uložených kroků.
   Při nejasném stavu ponechat obě verze k ruční kontrole. Obnovu originálu
   provést stejným postupem. Zálohy automaticky nemazat a ukázat zvlášť
   rozdíl velikostí a skutečně volné místo na NAS.

## Pořadí vydání a podmínky nasazení

| Vydání | Rozsah | Co musí projít |
|---|---|---|
| 1 | Statistiky a seznam doporučení, etapy 1–2 | Kompatibilita se starými i novými klienty, správné počty, žádný zápis do videí |
| 2 | Výběr zvuku, etapa 3 | Skutečná 5.1 na obou TV, stereo na Androidu, iOS a ve všech čtyřech prohlížečích |
| 3 | Profily a fronta, etapy 4–5 | Pilot na kopiích, obnova originálu a opakovaný sken bez duplicit |
| 4 | Hromadné použití | Porovnání výsledků pilotu a statistik před a po změně. Automatizace pro nové soubory jen volitelně |

Pro backend spustit v `server/` příkaz `go test ./internal/sceniter/...`
včetně integračních testů se skutečným FFmpeg. Doplnit testy výpadku NAS,
plného disku, změny zdroje během převodu, souběžného skenu, pádu mezi
jednotlivými přesuny a SQL zápisem i zamítnutí přístupu uživateli bez role
správce. Pro klienty doplnit testy volby stop a počítání intervalů,
spustit `just typecheck` a `just i18n-check`. Při potížích vypnout frontu,
dokončit obnovu rozpracovaných výměn a ponechat statistiky i analýzu dostupné.
