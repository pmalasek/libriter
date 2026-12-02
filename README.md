# Libriter a Sceniter

Dva osobní produkty nad jedním serverem a společnými účty:

- **Libriter** – správce a přehrávač audioknih s webovým rozhraním a mobilní
  aplikací.
- **Sceniter** – knihovna filmů a seriálů s webovým rozhraním a přehráváním
  v prohlížeči (přímo, nebo s převodem přes ffmpeg). Provoz a konvence názvů
  souborů: [docs/sceniter.md](docs/sceniter.md), plán:
  [docs/sceniter-plan.md](docs/sceniter-plan.md).

Uživatel má jeden účet a jednu roli pro oba produkty. Každý produkt má vlastní
web na vlastní doméně; které rozhraní prohlížeč dostane, rozhoduje server podle
hlavičky `Host` (`LIBRITER_HOST`, `SCENITER_HOST`).

## Architektura

```
mediater/               # monorepo (pracovní zastřešující název)
├── justfile            # build webů i backendu (just build)
├── package.json        # kořen npm workspaces
├── server/             # Go modul `mediater` – jedna binárka pro oba produkty
│   ├── cmd/server/     # main, serve (skládá jádro a produkty), CLI
│   └── internal/
│       ├── core/       # účty, přihlášení, role, nastavení, audit, migrace, web, middleware
│       ├── libriter/   # audioknihy (API na /api/v1/...), web v libriter/web/dist
│       └── sceniter/   # filmy a seriály (API na /api/v1/sceniter/...), web v sceniter/web/dist
├── core-shared/        # TS bez Reactu: klient API, účty, i18n jádra, formátování
├── core-web/           # React pro oba weby: shadcn/ui, vzhled, přihlášení, profil
├── libriter-shared/    # TS Libriteru (typy, přehrávač) – sdílí web a mobil
├── libriter-frontend/  # web Libriteru (React + Vite + Tailwind)
├── libriter-mobile/    # mobilní aplikace Libriteru (Expo; docs/mobile-app-plan.md)
├── sceniter-shared/    # TS Sceniteru (typy, formátování, texty)
├── sceniter-frontend/  # web Sceniteru (React + Vite + Tailwind + hls.js)
├── Dockerfile          # image mediater (oba weby, backend, pluginy, ffmpeg)
├── docker/             # compose pro demo a produkci, entrypoint kontejneru
├── packaging/deb/      # balíček .deb (jméno zůstává `libriter`)
├── deploy/nginx/       # reverse proxy pro obě domény
├── _scripts/           # pomocné skripty
├── bin/                # sestavená binárka bin/mediater (just build)
└── server/data/        # vývojová data (DB_PATH, AUDIO_ROOT, …)
```

Produkční build je **jediná binárka** – obě webová rozhraní jsou v ní vestavěná
přes `go:embed` a servírují se ze stejného portu jako API.

Schéma databáze má dvě části. Základní řada migrací 001–017 je
v `server/internal/core/db/migrations/` (vznikla, když byl jen Libriter, proto
obsahuje i knižní tabulky). Každý produkt má navíc vlastní řadu migrací
(`server/internal/<produkt>/migrations/`, záznamy v tabulce `module_migrations`);
tabulky Sceniteru mají prefix `sc_`. Vše se aplikuje automaticky při startu.

Jádro nesmí importovat žádný produkt – hlídá to test
`server/internal/core/imports_test.go`. Cesty API Libriteru zůstávají kvůli
vydané mobilní aplikaci beze změny; hlídá je `server/cmd/server/router_test.go`.

---

## Požadavky

Nejrychlejší cesta na čerstvém stroji:

```bash
just doctor   # ukáže, co chybí
just setup    # doinstaluje (macOS přes Homebrew, Ubuntu/Debian přes apt, Fedora přes dnf, Arch/CachyOS přes pacman)
```

`just setup` nainstaluje Go, ffprobe, Node (přes nvm), JDK 17–24 a Android SDK
(command-line tools, platform-tools, build-tools) do `~/Android/Sdk`
(na macOS `~/Library/Android/sdk`). Proměnné `ANDROID_HOME` a `JAVA_HOME`
zapíše do `~/.config/libriter/android-env.sh` a načtení přidá do shell rc
souboru. Gradle v Expo projektu neumí JDK 25+, proto má JDK i horní mez; když
distribuce vhodnou verzi nemá (Fedora 44 nabízí už jen JDK 25+), setup stáhne
Temurin 21 do `~/.local/share/libriter/jdk` bez zásahu do systému.
Na macOS navíc zkontroluje Xcode, přijme jeho licenci, stáhne iOS
runtime a nainstaluje CocoaPods. Xcode samotný je třeba nainstalovat z App
Store. Vývoj pro iOS je možný jen na macOS; na Linuxu setup připraví jen Android.
Skript je idempotentní, lze ho spouštět opakovaně.

### Systémové závislosti

| Nástroj | Verze | Účel | Instalace |
|---------|-------|------|-----------|
| **Go** | ≥ 1.22 | Backend | viz níže |
| **Node.js** | ≥ 22 (testováno 24) | Build frontendu | viz níže |
| **ffprobe** | libovolná | Délka audio souborů (scanner) | součást balíčku `ffmpeg` |

Node.js je potřeba jen pro **sestavení** frontendu. Hotová binárka už na něm
nezávisí – webové rozhraní je v ní vestavěné.

Databáze je **SQLite** vestavěná přímo v backendu (čistě Go driver `modernc.org/sqlite`,
bez cgo) – žádný databázový server není potřeba. Soubor `data/libriter.db` i schéma
vzniknou automaticky při prvním startu.

#### Go

```bash
# Linux – stáhnout z https://go.dev/dl/ nebo přes správce balíčků
sudo apt install golang-go          # Debian/Ubuntu (může být starší verze)

# Doporučená cesta – instalace konkrétní verze:
wget https://go.dev/dl/go1.24.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.24.linux-amd64.tar.gz
export PATH=$PATH:/usr/local/go/bin  # přidat do ~/.bashrc nebo ~/.zshrc
```

#### Node.js

```bash
# Doporučená cesta – nvm (umožňuje více verzí vedle sebe)
curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.1/install.sh | bash
nvm install 24

# Ověření
node --version   # v24.x
npm --version
```

#### Developer tools

```bash
sudo apt install build-essential git cmake pkg-config
```

#### just (task runner)

Build a vývojové cíle se spouštějí přes [`just`](https://github.com/casey/just).
```bash
sudo apt install just     # nebo: cargo install just
```
`just` bez argumentů (nebo `just --list`) vypíše dostupné cíle.

#### ffprobe (ffmpeg)

Potřebný pro správné zjišťování délky audio souborů v scanneru.
Bez něj se délka uloží jako `1 s` (placeholder) a lze ji opravit přes API.

```bash
# Debian/Ubuntu
sudo apt install ffmpeg

# Arch Linux
sudo pacman -S ffmpeg

# Ověření
ffprobe -version
```

---

## Konfigurace backendu

Zkopírujte `env.example` do `.env` a upravte hodnoty:

```bash
cp server/env.example server/.env
```

```dotenv
# Server
SERVER_PORT=8080
SERVER_ENV=development          # development | production

# Databáze (SQLite – soubor i schéma se vytvoří automaticky při startu)
DB_PATH=./data/libriter.db

# JWT – povinné. Vygenerujte: openssl rand -hex 32
# (bez hodnoty server nenastartuje; pravidla viz Bezpečnost níže)
JWT_SECRET=
JWT_EXPIRY_HOURS=72

# Reverzní proxy, kterým server věří X-Real-IP / X-Forwarded-For
# (IP nebo CIDR, čárkou oddělené; výchozí jen localhost)
TRUSTED_PROXIES=127.0.0.0/8,::1

# Soubory
AUDIO_ROOT=./data/audio         # kořenový adresář audio souborů
COVER_ROOT=./data/covers        # kořenový adresář obálek knih
AUTHOR_IMAGE_ROOT=./data/author-images   # fotky autorů (výchozí = vedle COVER_ROOT)
IMPORT_ROOT=./data/import       # staging importu knih (mimo AUDIO_ROOT)
MAX_UPLOAD_MB=3072              # limit jednoho importu knih (součet souborů)
IMPORT_MAX_SESSIONS=5           # kolik importů smí být rozpracovaných najednou

# Výchozí jazyk nových knih, když ho neuvádějí tagy ani ten, kdo knihu zakládá
DEFAULT_BOOK_LANGUAGE=cs

# Zdroje metadat – výchozí pořadí, ve kterém se zkoušejí
METADATA_PROVIDERS=databazeknih,cbdb,openlibrary,googlebooks
# Vlastní pořadí pro jazyky knih (ostatní jazyky jedou na METADATA_PROVIDERS)
METADATA_LANGUAGE_PROVIDERS=cs=databazeknih,cbdb,openlibrary,googlebooks;en=audible_com,goodreads,openlibrary,googlebooks;de=audible_de,googlebooks,openlibrary
GOOGLE_BOOKS_API_KEY=           # nepovinné, viz Metadata knih
```

> **Zdroje metadat** a **výchozí jazyk** jsou tady jen výchozí hodnota pro prázdnou databázi.
> Jakmile je admin uloží v administraci, platí nastavení z databáze a změny
> v `.env` se už neprojeví (viz Administrace).

Webové rozhraní ani CLI žádné další proměnné nepotřebují – `.env` zůstává stejný.
Vývojový server Vite přebírá adresu backendu z `BACKEND_URL` (výchozí
`http://localhost:8080`), což je proměnná prostředí, ne součást `.env`.

**Jak se `.env` hledá:** v aktuálním adresáři, pak v jeho podadresáři
`server/`, a takto dál v nadřazených adresářích. Cestu lze vynutit
proměnnou `LIBRITER_ENV_FILE`. Skutečné proměnné prostředí mají vždy přednost
před hodnotami z `.env`.

**Relativní cesty** (`DB_PATH`, `AUDIO_ROOT`, `COVER_ROOT`, `AUTHOR_IMAGE_ROOT`) zapsané v `.env` se
vztahují k adresáři toho `.env` – ne k aktuálnímu adresáři. `bin/mediater` tak
míří na stejná data, ať ho spustíte odkudkoli. Cesta předaná proměnnou prostředí
se ponechává tak, jak je.

### Bezpečnost

**`JWT_SECRET`** podepisuje všechny tokeny. Vygenerujte ho příkazem
`openssl rand -hex 32` (64 znaků). Server:

- nenastartuje bez hodnoty a se vzorovou hodnotou `change-me-before-production`
  z dřívějších verzí `env.example` – v žádném prostředí;
- se `SERVER_ENV=production` (výchozí v Docker image i v balíčku .deb) odmítne
  tajemství kratší než 32 bajtů, v ostatních prostředích jen varuje v logu.

Změna `JWT_SECRET` odhlásí všechny – web, mobily i televize. CLI tajemství
nepotřebuje ani nekontroluje (viz Příkazová řádka).

**Registrace** je na nové instanci **vypnutá**. Zapíná ji admin
v **Administrace → Registrace** (tamtéž role nových účtů). Platí to i pro
instance po aktualizaci, na kterých admin nastavení registrace nikdy neuložil
– ty se zavřou; kdo ji chce mít otevřenou, zapne ji v administraci.

**Skutečná IP klienta a `TRUSTED_PROXIES`.** Server bere IP klienta
z `X-Real-IP` / `X-Forwarded-For` jen tehdy, když spojení přichází z adresy
v `TRUSTED_PROXIES` (IP nebo CIDR oddělené čárkou, výchozí
`127.0.0.0/8,::1`); `True-Client-IP` ignoruje vždy. Běží-li nginx na jiném
stroji (nebo před kontejnerem), musí tu být adresa, ze které server spojení
od nginxu vidí – jinak jsou všichni klienti pro limity níž jedna IP a jeden
útočník zablokuje přihlášení všem.

**Limity požadavků** (odpověď `429` s kódem `auth.rate_limited`
a hlavičkou `Retry-After`):

| Cesta | Limit |
|---|---|
| `POST /auth/login` | 10 za minutu na IP a 10 neúspěšných pokusů za 10 minut na přihlašovací jméno |
| `POST /auth/register` | 5 za hodinu na IP |
| `POST /auth/device/start` (párování TV) | 10 za 10 minut na IP |
| `POST /auth/device/token` (TV čeká na schválení) | 60 za minutu na IP |

Nginx v [deploy/nginx/](deploy/nginx/) k tomu přidává hrubý limit na IP pro
`/api/v1/auth/`.

**Tokeny zařízení.** Mobilní aplikace a televize dostávají vlastní dlouhodobý
token, který smí jen to, co čtenář (role **reader**), i když účet patří
editorovi nebo adminovi. Správa účtu (jméno, e-mail, heslo, seznam zařízení)
a schválení párování televize jdou jen z webu. V **Profilu → Zařízení** vidí
uživatel přihlášené mobily a televize, jednotlivě je odhlásí, nebo dá
**Odhlásit všude**. Změna hesla (i reset adminem) odhlásí všechny ostatní
relace; web, ze kterého se heslo měnilo, zůstane přihlášený.

**Hlavičky.** Bezpečnostní hlavičky (`Content-Security-Policy`,
`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`) posílá server
sám. `Strict-Transport-Security` patří k TLS, a proto ji posílá jen nginx
(konfigurace v `deploy/nginx/`); server ji nenastavuje.

**Soubory knihovny.** Symbolické odkazy uvnitř `AUDIO_ROOT` / `VIDEO_ROOT`
fungují dál, ale odkaz, který vede **mimo** kořen knihovny, server ignoruje
(sken, přehrávání, obálky, titulky, import). Speciální soubory (pojmenované
roury, zařízení) přeskakuje. Typ obrázku (obálky, fotky autorů, plakáty)
se vždy určuje z obsahu souboru; co není JPEG, PNG, WebP, GIF ani BMP, se
neuloží ani nevydá. ffmpeg/ffprobe čtou jen lokální soubory
(`-protocol_whitelist file`).

**Stahování ze zdrojů metadat.** Server stahuje obrázky a metadata jen
z veřejných adres na portech 80/443 – spojení na loopback, privátní
a link-local adresy odmítne i po přesměrování (ochrana proti SSRF)
a proměnné `HTTP(S)_PROXY` ignoruje. Při chybě zdroje dostane klient obecnou
hlášku, podrobnosti jsou v logu serveru.

**Práva souborů.** Databázi (`libriter.db`, `-wal`, `-shm`) server vždy
nastaví na `0600` a chybějící adresář pro ni založí jako `0700`. Nahrané
a rozbalené importy vznikají jako `0644` – nezávisle na umasku procesu.

**Import knih** (administrace) má dva stropy. Jeden import smí nahrát nejvýš
`MAX_UPLOAD_MB` (součet nahraných souborů; obsah rozbalených zipů má vlastní
limit stejné velikosti). Místo se rezervuje před zápisem, takže limit
nepřekročí ani souběžně nahrávané soubory, a analýza nezačne, dokud se
nějaký soubor ještě zapisuje (`409` `import.upload_in_progress`).
Rozpracovaných importů (nahrávání, analýza, náhled, probíhající import) smí
být nejvýš `IMPORT_MAX_SESSIONS` (výchozí 5) – další vrátí `429`
`import.too_many_sessions`, dokud se některý nedokončí nebo nesmaže. Staging
(`IMPORT_ROOT`) tak v nejhorším potřebuje zhruba
`2 × IMPORT_MAX_SESSIONS × MAX_UPLOAD_MB` místa.

---

Proměnné webů produktů (`LIBRITER_HOST`, `SCENITER_HOST`, `DEFAULT_PRODUCT`)
a Sceniteru (`VIDEO_ROOT`, `TMDB_API_KEY`, `TRANSCODE_*` …) jsou popsané
v [server/env.example](server/env.example) a [docs/sceniter.md](docs/sceniter.md).

## Instalace a spuštění

### 1. Vytvoření adresářů pro data

```bash
mkdir -p data/audio data/covers data/author-images
```

### 2. Produkční build – jedna binárka

```bash
just build          # npm ci + npm run build, potom go build
bin/mediater
```

Vznikne `bin/mediater` s vestavěným webovým rozhraním. Rozhraní pak najdete na
`http://localhost:8080`, API na `http://localhost:8080/api/v1`.

Binárku lze spustit z libovolného adresáře: `.env` se hledá v aktuálním adresáři
a v nadřazených (včetně podadresáře `server/`) a relativní cesty v něm
(`DB_PATH`, `COVER_ROOT`, …) se vztahují k adresáři toho `.env`. Server na startu
vypíše, kterou databázi otevřel. Jiný soubor vynutíte přes `LIBRITER_ENV_FILE`.

### 3. Vývoj – backend a weby

| Terminál | Příkaz | Co běží |
|----------|--------|---------|
| 1 | `just dev-backend` | Go API na `http://localhost:8080` |
| 2 | `just dev-frontend` | web Libriteru s hot reloadem na `http://localhost:5173` |
| 3 | `just dev-sceniter` | web Sceniteru s hot reloadem na `http://localhost:5174` |

Sceniter potřebuje v `server/.env` aspoň `VIDEO_ROOT` (adresář s videi);
bez něj API Sceniteru vrací `sceniter.disabled`. Vestavěné weby obou produktů
jdou vyzkoušet i přes samotný backend: s `LIBRITER_HOST=libriter.localhost`
a `SCENITER_HOST=sceniter.localhost` otevřete `http://libriter.localhost:8080`
a `http://sceniter.localhost:8080` (prohlížeč `*.localhost` posílá na 127.0.0.1).

Pracujte na `http://localhost:5173` (5174 pro Sceniter). Vite proxuje `/api` a `/health` na backend,
takže CORS není potřeba a frontend volá stejné relativní cesty jako v produkci.
Běží-li backend na jiném portu: `BACKEND_URL=http://localhost:9000 npm run dev`.

Oba servery naslouchají na všech rozhraních (`0.0.0.0`), takže když běží na jiném
stroji než prohlížeč, otevřete adresu, kterou Vite vypíše na řádku **Network**
(např. `http://172.24.0.46:5173`). Stejně tak produkční binárka je dostupná na
`http://<ip-serveru>:8080`.

První spuštění frontendu si vyžádá závislosti. Instalují se **v kořeni
repozitáře**, ne v podadresáři:

```bash
npm install
```

Weby, mobilní aplikace a sdílené balíčky jsou npm workspaces s jedním
`package-lock.json` v kořeni:

| Balíček | Obsah | Kdo ho používá |
|---|---|---|
| `core-shared` | klient nad `fetch`, typy účtů, oprávnění, vzhled, formátování, i18next s texty jádra | všechno ostatní |
| `core-web` | React: shadcn/ui, téma a paleta, přihlášení, jazyk, přihlašovací a profilová stránka | oba weby |
| `libriter-shared` | typy a logika Libriteru, texty knihovny; re-exportuje `core-shared` | web a mobil Libriteru |
| `sceniter-shared` | typy a formátování Sceniteru, texty videoknihovny; re-exportuje `core-shared` | web Sceniteru (a budoucí TV klienti) |

Balíčky publikují TypeScript zdroj bez build kroku (Vite i Metro si `.ts`
přeloží samy); `*-shared` nezávisí na Reactu ani na DOM. Ve webu Libriteru
zůstaly původní soubory (`src/components/ui/button.tsx`, `src/auth/…`) jako
tenké re-exporty z `core-web` a `libriter-shared`, takže se importy uvnitř
webu přesunem nezměnily. Úplnost překladů všech balíčků: `just i18n-check`.

### 4. Release a instalace z .deb

```bash
just deploy
```

Skript [_scripts/release.sh](_scripts/release.sh) najde poslední tag `vX.Y.Z`
(první release začíná od `v0.0.0`), zeptá se na patch / minor / major, vypíše
commity od posledního releasu a po potvrzení:

1. sestaví oba weby i backend s novou verzí vloženou do binárky,
2. zabalí `dist/libriter_X.Y.Z_amd64.deb` (obsah balíčku: [packaging/deb/](packaging/deb/)),
3. vytvoří a pushne tag a GitHub release se seznamem změn a `.deb` přílohou.

Potřebuje přihlášené GitHub CLI (`gh auth login`), čistý pracovní strom na
`main` shodný s `origin/main`. `DRY_RUN=1 just deploy` jen sestaví balíček.

Instalace na serveru:

```bash
sudo apt install ./libriter_X.Y.Z_amd64.deb
```

Balíček se jmenuje `libriter` i po přidání Sceniteru (binárka je
`/usr/bin/mediater`, `/usr/bin/libriter` na ni odkazuje). Založí systémového
uživatele `libriter`, službu `libriter.service` (hned ji spustí), konfiguraci
`/etc/libriter/libriter.env` s vygenerovaným `JWT_SECRET` a data pod
`/var/lib/libriter`. Upgrade konfiguraci nepřepíše; nové proměnné (od 2.0
weby produktů a Sceniter) doplní na konec souboru, pokud tam ještě nejsou –
jejich popis je v `/usr/share/libriter/env-additions`. `apt purge` smaže
konfiguraci i uživatele, data nechá. Příkazy CLI na serveru:

```bash
sudo -u libriter LIBRITER_ENV_FILE=/etc/libriter/libriter.env libriter user list
```

### 5. Nasazení v Dockeru

Produkce i demo na helpdesk24.works běží v Dockeru na serveru 172.24.0.46.
Nginx s TLS běží na tomtéž serveru (weby Libriteru proxují na `127.0.0.1`,
weby Sceniteru přes upstream na `172.24.0.46`)
(konfigurace v [deploy/nginx/](deploy/nginx/), postup v
[docs/sceniter.md](docs/sceniter.md#nasazení-na-helpdesk24works)).

```bash
just docker-build           # image mediater:<verze> + mediater:latest
just docker-deploy demo     # sestaví, nahraje a restartuje demo
just docker-deploy prod     # totéž pro produkci (zeptá se na potvrzení)
```

- **Image** ([Dockerfile](Dockerfile)) obsahuje binárku `/app/mediater`
  s vestavěnými weby, pluginy metadat v `/app/plugins` a ffmpeg. Běží pod
  uid:gid `1026:100` (stejně jako dřívější systémový uživatel), pracovní
  adresář je `/app`, takže relativní cesty z `.env` (`./data/…`) míří do
  připojeného `/app/data`. Verzi bere z `MEDIATER_VERSION`, jinak
  z `git describe`.
- **`just docker-deploy`** image sestaví, na server ho přenese přes
  `docker save | ssh docker load` (jen když tam ještě není), spustí
  `docker compose up -d` v adresáři instance, počká na healthcheck a smaže
  staré image (kromě běžících a `MEDIATER_KEEP_IMAGES` dalších, výchozí 2).
  Cílový server určuje `MEDIATER_DOCKER_HOST` (výchozí `172.24.0.46`), potřeba
  je SSH a `sudo docker` na něm.
- **Compose a `.env` se na server nekopírují.** Leží tam ručně spravované
  v `/opt/libriter` (produkce) a `/opt/libriter-demo` (demo), vedle adresáře
  `data/`. Vzory jsou [docker/compose.prod.yaml](docker/compose.prod.yaml)
  a [docker/compose.demo.yaml](docker/compose.demo.yaml); po jejich změně
  v repozitáři je potřeba soubor na serveru upravit ručně (stejně tak
  nginx). V `.env` nepište komentář za hodnotu (`KEY=hodnota # text`).
- **Porty**: produkce poslouchá na `8081`, demo na `8082` (`SERVER_PORT`
  v `.env` instance) a compose je publikuje **jen na loopbacku a vnitřní
  adrese** (`127.0.0.1` a `172.24.0.46`). Nginx na serveru používá obě
  cesty – bez kterékoli z nich vrátí část webů `502`; bez adresy by backend
  visel na všech rozhraních mimo nginx. Ověření: `ss -ltnp | grep 808`.
- **`TRUSTED_PROXIES`** v `.env` instance nastavte na adresu, ze které
  kontejner vidí nginx (vnitřní IP nginx stroje – na něm ji ukáže
  `ip route get 172.24.0.46`, údaj `src`). Bez ní sdílejí všichni klienti
  jeden limit přihlášení.
- **`UMASK`**: produkce ho nastavuje na `0000` (dříve `UMask=0000` v systemd
  unitu), entrypoint ho uplatní před startem. Umask jen ubírá práva, která
  aplikace žádá: složky vznikají `755`, soubory (importy, obálky) `644`
  a databáze vždy `600`. Ostatní klienti NAS tedy knihy čtou, ale nemohou
  do nich zapisovat.
- Kontejner běží s `read_only: true`, bez capabilities a s
  `no-new-privileges`; zapisuje jen do `data/`, `/tmp` a volume s převody.
  Knihovny na NAS připojuje produkce jako NFS volume – když NAS není
  dostupný, kontejner nenastartuje místo toho, aby viděl prázdnou knihovnu.

Před nasazením verze, která zpřísnila `JWT_SECRET` (viz Bezpečnost), zkontrolujte
`JWT_SECRET` v obou `.env` – se vzorovou nebo krátkou hodnotou kontejner
nenastartuje a `docker-deploy` skončí na healthchecku.

### Přehled cílů (justfile)

| Cíl | Popis |
|-----|-------|
| `just build` | Oba weby, backend → `bin/mediater` a pluginy metadat → `bin/plugins` |
| `just frontend` | `npm ci` v kořeni + build obou webů (výstup do `server/internal/{libriter,sceniter}/web/dist`) |
| `just backend` | `go build` s aktuálně sestavenými weby |
| `just plugins` | Pluginy metadat (`server/cmd/plugins/*`) → `bin/plugins/mediater-meta-<jméno>` |
| `just dev-backend` | `go run ./cmd/server` |
| `just dev-frontend` | web Libriteru: `npm run dev` (5173) |
| `just dev-sceniter` | web Sceniteru: `npm run dev` (5174) |
| `just vet` | `go vet ./...` |
| `just vulncheck` | `govulncheck ./...` – známé zranitelnosti v závislostech backendu |
| `just typecheck` | `tsc` ve všech workspaces (sdílené balíčky, weby, mobil) a v TV aplikaci |
| `just i18n-check` | Úplnost překladů jádra, Libriteru a Sceniteru |
| `just mobile-start` | Metro bundler mobilní aplikace (dev build) |
| `just mobile-ios` | Sestaví a spustí aplikaci na připojeném iPhonu |
| `just mobile-android` | Totéž pro Android |
| `just mobile-release` | Zeptá se na verzi (patch/minor/major), zvýší build a sestaví AAB i IPA |
| `just mobile-apk` | Release APK k ruční instalaci → `libriter-mobile/dist/` |
| `just mobile-aab` | Release AAB pro Google Play → `libriter-mobile/dist/` |
| `just mobile-ipa` | Release IPA pro TestFlight / App Store (jen macOS, placený Apple účet) |
| `just mobile-testflight` | Sestaví iOS release a nahraje ho do App Store Connect (TestFlight) |
| `just mobile-keystore` | Jednorázově vytvoří podepisovací klíč pro Android release |
| `just mobile-keystore-import <soubor>` | Naimportuje existující klíč (další stroj, záloha) |
| `just tv-start` | Metro bundler TV aplikace Sceniteru (pro nainstalovaný debug build) |
| `just tv-android` | Sestaví a spustí TV aplikaci na Android TV / Google TV (`adb connect <ip>`) nebo v emulátoru |
| `just tv-ios` | Totéž v simulátoru Apple TV (jen macOS + Xcode s tvOS SDK) |
| `just phone-ios [device]` | Totéž na iPhonu / iPadu – bez argumentu v simulátoru, s `device` na připojeném zařízení |
| `just tv-apk` | Release APK k ruční instalaci na Google TV → `sceniter-tv/dist/` |
| `just tv-aab` | Release AAB pro Google Play (Android TV) → `sceniter-tv/dist/` |
| `just tv-ipa` | Release IPA pro Apple TV → `sceniter-tv/dist/` |
| `just phone-ipa` | Release IPA pro iPhone a iPad → `sceniter-tv/dist/Sceniter-iOS.ipa` |
| `just tv-release` | Zvýší verzi Sceniteru a sestaví AAB (TV i telefon) a IPA pro Apple TV i iPhone |
| `just tv-testflight` | Sestaví release pro Apple TV a nahraje ho do TestFlight |
| `just phone-testflight` | Sestaví release pro iPhone a iPad a nahraje ho do TestFlight |
| `just tv-brand-assets` | Ikony, bannery a Top Shelf z `sceniter-tv/assets/brand/` (po změně loga) |
| `just setup` | Nainstaluje vývojové nástroje (viz Požadavky) |
| `just doctor` | Zkontroluje, co z nástrojů je a co chybí |
| `just deploy` | Nový release: verze, `.deb` a GitHub release (viz výš) |
| `just docker-build` | Docker image `mediater:<verze>` + `mediater:latest` |
| `just docker-deploy demo\|prod` | Sestaví image, nahraje ho na server a restartuje instanci (viz Nasazení v Dockeru) |
| `just clean` | Smaže `bin/` a sestavené weby |

Backend jde sestavit i bez frontendu (`just backend` na čerstvém klonu) – server
pak na `/` vrátí stránku s návodem a HTTP 503, ale API funguje normálně.

> **Pozor:** backend spouštějte jako balíček (`go run ./cmd/server`), ne jako
> jediný soubor (`go run cmd/server/main.go`). Balíček `main` je rozdělený do
> `main.go`, `serve.go`, `user_cmd.go` a `repair_cmd.go`, takže build jediného
> souboru selže.

Při prvním startu backend automaticky:
- vytvoří soubor databáze na cestě `DB_PATH` s právy `0600` (chybějící adresář
  s `0700`); existující databázi práva při každém startu zúží na `0600`
- aplikuje migrace z `internal/core/db/migrations/` a produktů – všechny tabulky
  (authors, series, books, book_authors, chapters, tags, users, roles,
  permissions, ratings, ...)
- založí výchozí role **admin**, **editor**, **reader** a jejich oprávnění

Aplikované migrace se evidují v tabulce `schema_migrations`; při dalších
startech se spustí jen nové. Zálohu databáze pořídíte prostým zkopírováním
souboru `libriter.db` (při běžícím serveru i souborů `-wal` a `-shm`).

---

## Webové rozhraní

React + TypeScript + Tailwind v4, komponenty shadcn/ui (Radix), routing
`react-router`, serverový stav `@tanstack/react-query`. Vše v češtině.

**Vzhled:** rozhraní staví na matném skle. Panely – sloupek navigace, přehrávač,
karty, hlavičky detailů i dialogy – jsou mléčně průsvitné, se světlou linkou po
horní hraně a měkkým stínem, a plavou nad pozadím celé aplikace. Tím pozadím je
rozmazaná obálka právě přehrávané knihy; při přechodu na jinou se prolne a když
nic nehraje, dýchá pod obsahem klidná záře v barvě zvoleného tématu. Na výběr
jsou tři témata, každé ve světlém i tmavém režimu: **Midnight Blue & Copper**
(výchozí), **Emerald & Gold** a **Burgundy & Gold**. Každé stojí na třech
barvách – tmavý povrch, sytá brand barva (aktivní položka menu, avatar, záře)
a kov (měď nebo zlato) pro interaktivní prvky: tlačítka, průběh, odkazy,
štítky. Nadpisy sází Bricolage Grotesque, běžný text Geist; obojí je součástí
balíčku, nic se nenačítá z cizích serverů.

Čísla témat jsou jednou v `core-shared/src/themes.ts` (z nich počítá barvy
mobil i televize) a web je má jako proměnné `--t-*` v
`core-web/src/styles/base.css`; shodu obou hlídá `just test-js`. Tam jsou
i průhlednosti skla, zaoblení, stíny a utility `glass`, `glass-strong`,
`glass-popover`, `bg-brand-gradient` (kovový přechod) a `bg-brand-surface`
(plocha v brand barvě) – změna tokenů přebarví celou aplikaci. Sklo nesou jen panely nejvyšší úrovně; tlačítka,
odznaky a pole uvnitř nich mají jen průsvitnou barvu, protože rozostření uvnitř
rozostření rozmazává obsah panelu, ne stránku. Bez podpory `backdrop-filter`,
při systémovém nastavení omezené průhlednosti nebo vyššího kontrastu se plochy
vrátí k neprůhledným; při omezeném pohybu se záře i prolínání zastaví.

**Rozvržení:** na širokém displeji stojí vlevo panel navigace s logem,
popisky, nastavením, účtem a verzí serveru (na užším okně se zúží na sloupek
ikon), uprostřed obsah a vpravo panel *Právě hraje* s velkou obálkou, jezdcem, ovládáním a kapitolami –
poslech tak nemusí nic otevírat. Na užší obrazovce panel nahradí plovoucí kapsle
u spodní hrany, která se klepnutím rozvine na celou obrazovku; na telefonu vede
navigace spodní lištou se záložkami (zbytek je pod *Více*). Úvodní stránka je
přehled: hlavička *Pokračovat v poslechu* s rozposlouchanou knihou a pod ní
police – rozposlouchané, nově přidané, série a doposlechnuté.

**Co první verze umí:** přihlášení a registraci, seznam a detail knih, autory,
série, profil (změna jména, e-mailu, loginu a hesla), hledání v knihách, obálky knih,
světlý i tmavý režim podle systému.

**Seznamy knih a autorů** mají tři zobrazení (dlaždice, malé dlaždice, seznam)
a volitelné řazení – knihy podle názvu, autora (příjmení, křestní, prostřední
jméno), roku prvního vydání nebo data přidání; autoři podle příjmení (výchozí, jméno
se pak ukazuje katalogově „Čapek, Karel“), křestního jména nebo počtu knih.
Zvolené zobrazení i řazení si prohlížeč pamatuje (`localStorage`).
Autoři ani série bez jediné knihy se v seznamech neukazují – zůstávají
v databázi a objeví se, jakmile k nim nějaká kniha patří.

**Editace (role editor a vyšší):** na detailu knihy i autora je tlačítko
*Upravit*, které otevře formulář v dialogu. U knihy jde změnit název, autory
(včetně pořadí – první je hlavní), sérii a díl, vypravěče, délku, jazyk, rok
vydání, vlastní hodnocení a popis; tlačítko *Načíst metadata* vyhledá knihu ve
zdrojích (databazeknih.cz, cbdb.cz, OpenLibrary, Google Books, Audible.com,
Audible.de, Goodreads – viz Metadata knih) a předvyplní název, autory,
vypravěče, sérii, popis a rok prvního vydání (u překladů rok originálu).
Které zdroje se zkusí, určuje jazyk knihy; v panelu hledání jde jazyk přepnout. Ukládá se přes
`PATCH /books/{id}`, takže odchází jen skutečně změněná pole. Tlačítko *Uložit
a další* (Ctrl+Enter) uloží a rovnou otevře editaci následující knihy v pořadí
seznamu – hodí se při procházení celé knihovny.

**Kapitoly:** detail knihy má sbalenou kartu *Kapitoly* se seznamem audio
souborů, jejich názvy a délkami. Editor ji může přepnout tlačítkem *Změnit
pořadí* do režimu přeskládání: řádky jdou přetahovat myší i prstem, posouvat
šipkami, nebo hromadně seřadit podle názvu souboru či názvu kapitoly. Hodí se
u souborů bez track tagů, kde pořadí odvozené z názvů nesedí. Uložené ruční
pořadí zůstává zachované i po opravě kapitol v administraci; soubory přidané
později se zařadí na konec.

**Hromadné zařazení do série:** v seznamu knih zapne tlačítko *Vybrat* režim
výběru; kliknutí na knihu ji označí. *Přidat do série* pak vybrané knihy
zařadí do existující nebo nové série a nechá upravit čísla dílů (předvyplní se
za poslední obsazený díl). Série může spojovat knihy různých autorů.

U autora se edituje jméno po částech, roky života a životopis
(`PUT /authors/{id}`). Stejné tlačítko *Načíst metadata* vyhledá autora ve
zdrojích a předvyplní životopis i roky a **přepíše jméno** (křestní, prostřední
i příjmení) tím ze zdroje – slouží k opravě jmen zkomolených v audio tazích.
Nabídnutá fotka se stáhne až při uložení (`PUT /authors/{id}/image`), takže
„Zrušit“ nic nezmění. Fotka se ukazuje na detailu autora i na kartách
v seznamu; autor bez fotky má zástupnou ikonu. Čtenář (role reader) tlačítka
nevidí.

**Poslech:** *Přehrát* v detailu knihy, *Přehrát sérii* u série a *Poslouchat
výběr* v režimu výběru knih otevřou poslech v panelu u pravé hrany, na užší
obrazovce v kapsli u spodní hrany. Obojí je vidět na všech stránkách, takže
poslech nepřeruší procházení knihovny; obálka hrající knihy se navíc rozmazaná
promítá do pozadí celé aplikace.

Poslech (session) je kniha, celá série, nebo ručně poskládaný seznam. Aktuální
kapitola i pozice v ní se drží na serveru, ne v prohlížeči – na jiném zařízení
tedy poslech pokračuje tam, kde skončil. Zapisuje se každých 10 sekund a při
každé změně (pauza, převíjení, změna kapitoly i zavření stránky).

V panelu je hlasitost (na širokých obrazovkách; telefon a tablet mají vlastní
tlačítka a iOS hlasitost přes `<audio>` nastavit nedovolí) a pod ovládáním
*Obsah poslechu* se všemi knihami poslechu i jejich soubory. Kapitoly se
stahují až tehdy, když je seznam vidět; rozbalená je ta kniha, která hraje,
seznam se sám odroluje na hrající kapitolu a kliknutím na kterýkoliv soubor se
přejde přímo na něj.

Rozposlouchaných poslechů může být víc naráz. Přepíná se mezi nimi ikonou
sluchátek v panelu přehrávače a celý přehled je na stránce *Právě posloucháno* –
ta se v navigaci objeví, jakmile je co poslouchat. Nejbližší poslech nabídne
i úvodní stránka; odtud se dá pokračovat a na stránce *Právě posloucháno* taky
uklidit doposlechnuté.

Každá kniha si navíc drží stav: *rozposlouchaná* se objeví po prvním poslechu,
*doposlechnutá* po dohrání poslední kapitoly. Značka je vidět na dlaždici i
v seznamu knih a v detailu knihy jde stav ručně přepnout – pro knihu slyšenou
jinde nebo omylem dohranou do konce. Stav i odposlouchaný čas zůstávají,
i když se poslech smaže; administrátor je vidí u každého účtu. *Přehrát* u knihy, která už
v nějakém poslechu je, pokračuje v něm místo zakládání nového. Tlačítko se
u právě hrané knihy mění na *Pozastavit*. Po doposlechnutí kapitoly navazuje
další, po poslední kapitole další kniha poslechu.

Knihu může administrátor smazat přímo v jejím detailu. Dialog nabízí i
**smazání audio souborů z disku** – bez něj zmizí jen záznam a scanner knihu
při dalším průchodu založí znovu ze souborů, které zůstaly. Se záznamem mizí
i historie poslechu a stav „doposlechnuto“ u všech uživatelů.

**Co ještě ne:** zakládání knih, autorů a sérií ani mazání autorů a sérií
z rozhraní – ty zakládá scanner nebo přímé volání API. Obálku a cestu k audio
souborům nelze z rozhraní měnit, spravuje je scanner.

Přihlášený uživatel se drží v `localStorage` (JWT + profil). Profil i role se
při otevření rozhraní srovnají se serverem, takže změna role se projeví bez
nového přihlášení.

Barevné téma (Midnight, Emerald, Burgundy) a režim zobrazení
(`light`, `dark`, `system`) se ukládají automaticky do profilu v databázi.
Libriter a Sceniter mají každý vlastní téma (Sceniter bez vlastní volby
převezme téma Libriteru), režim zobrazení je společný.
Po přihlášení na jiném zařízení má profil přednost před místním nastavením.
Vzhled lze změnit pod ikonou palety i v sekci **Profil → Vzhled**.
Nepřihlášeným uživatelům se volba ukládá pouze v prohlížeči.

Změna e-mailu nebo hesla v **Profilu** chce i současné heslo. Sekce
**Profil → Zařízení** ukazuje přihlášené mobily a televize; každé jde
odhlásit zvlášť a tlačítko **Odhlásit všude** zneplatní všechny tokeny účtu
(tento prohlížeč zůstane přihlášený). Totéž udělá změna hesla.

### Administrace (role admin)

Položka **Administrace** v navigaci vede na `/admin` a vidí ji jen
administrátor. Má sedm záložek:

| Záložka | Co umí |
|---------|--------|
| **Přehled** | Počty knih, autorů, sérií, uživatelů a kapitol, celková délka, kolik knih nemá obálku či popis, kolik kapitol má placeholder délku 1 s a kolik knih vypadá na duplicitu. Vedle toho verze serveru, prostředí, doba běhu, cesty k datům, dostupnost `ffprobe` a volné místo na disku s audiem. |
| **Uživatelé** | Seznam účtů, změna role přímo v řádku, reset hesla, smazání a založení nového účtu s libovolnou rolí. |
| **Poslechy** | U každého účtu rozposlouchané a doposlechnuté poslechy, které knihy už slyšel a deník poslechu – kolik času u které knihy za den odposlouchal. Deník i stav knih přežijí smazání poslechu. |
| **Zdroje metadat** | Zapnutí a vypnutí jednotlivých zdrojů, změna pořadí šipkami a klíč pro Google Books (po uložení se už nezobrazuje, jde jen nahradit nebo smazat). Uložení platí okamžitě, server se nerestartuje. |
| **Knihovna** | Stav scanneru (běží / poslední průchod / počet souborů / chyby) včetně upozornění na právě založené duplicity, ruční spuštění průchodu, kontrola kapitol a chybějících souborů, hlášení možných duplikátů a sloučení rozdělených knih. Všechno s náhledem před provedením. |
| **Registrace** | Přepínač veřejné registrace (na nové instanci vypnutá) a role, kterou nový účet dostane. |
| **Audit** | Výpis administrativních zásahů – kdo, kdy, co a s jakými detaily. |

Vlastní účet si admin nemůže smazat ani si sám snížit roli a poslední
administrátor v systému nejde smazat ani degradovat; server takový pokus
odmítne (`400`, resp. `409`) bez ohledu na to, jestli přijde z rozhraní, nebo
z CLI.

---

## Mobilní aplikace

`libriter-mobile/` je offline-first přehrávač pro iOS a Android (React Native
+ Expo). Podrobnosti jsou v [libriter-mobile/README.md](libriter-mobile/README.md),
plán a jeho stav v [docs/mobile-app-plan.md](docs/mobile-app-plan.md).

Aplikace je **jen přehrávač**: přihlášení, knihovna, detail knihy, přehrávač,
stažené knihy a nastavení. Úpravy knih, metadata, pořadí kapitol i administrace
zůstávají ve webovém rozhraní.

| Vlastnost | Jak to funguje |
|-----------|----------------|
| Rozsah | Totéž co čtecí část webu: Domů, Knihy, Autoři, Série, Právě posloucháno, detaily – stejné komponenty, řazení, hledání i vzhled (schéma a světlý/tmavý režim z profilu). |
| Přihlášení | Adresa serveru + e-mail nebo login a heslo. Přihlašovací token se hned vymění za mobilní (rok platnosti) a zahodí; mobilní leží v Keychain / Keystore. |
| Režimy | **Online** (výchozí) čte živě ze serveru jako web. **Offline** (přepínač v Nastavení) zrcadlí celou knihovnu do SQLite. Stažené knihy hrají v obou režimech i bez signálu. |
| Pozice | Každé uložení jde do fronty a odesílá se dávkově přes `POST /sessions/sync`. O tom, čí pozice vyhraje, rozhoduje čas vzniku na klientovi. |
| Přehrávání | react-native-track-player: běh na pozadí, ovládání ze zamčené obrazovky, rychlosti, skoky a časovač vypnutí. |
| Stahování | Po kapitolách, dvě naráz, s pauzou a pokračováním; volitelně jen na Wi-Fi. |

Vývoj potřebuje **dev build**, ne Expo Go (track-player je nativní modul):

```bash
npm install          # v kořeni – web, mobil i shared jsou npm workspaces
just mobile-ios      # nebo just mobile-android
```

Build na iPhone potřebuje jednorázově nastavit podepisování v Xcode (Apple ID
a tým) – postup je v [libriter-mobile/README.md](libriter-mobile/README.md#podepisování-pro-iphone).

---

## Příkazová řádka

Registrace přes API dává roli podle nastavení (výchozí **reader**), takže
prvního administrátora vytvořte přes CLI stejné binárky. Další účty už jde
zakládat i v administraci webového rozhraní.

```bash
# nové konto (bez --password se heslo zadá interaktivně, skrytě a dvakrát)
bin/mediater user add --email admin@example.com --name "Jan Novák" --login jan --role admin

# povýšení už registrovaného účtu
bin/mediater user set-role --email jan@example.com --role editor

# přehled účtů
bin/mediater user list
```

Ve vývoji bez buildu: `go run ./cmd/server user add --email … --name …`.

| Příkaz | Přepínače |
|--------|-----------|
| `user add` | `--email` a `--name` (povinné), `--login` (nepovinné), `--role` (`admin`\|`editor`\|`reader`, výchozí `reader`), `--password` (min. 8 znaků) |
| `user set-role` | `--email`, `--role` |
| `user list` | – |
| `repair-chapters` | bez přepínačů vypíše plán; `--apply` ho provede, `--force-missing` přebije pojistku proti nepřipojenému disku |

`repair-chapters` je totéž co kontrola kapitol a souborů v administraci (viz
Kontrola dat), jen ho spouštějte **při zastaveném serveru** – běžící scanner by
mu do databáze zapisoval pod rukama.

CLI čte stejný `.env` jako server a samo aplikuje chybějící migrace, takže
funguje i na prázdné databázi. Server ani scanner přitom nespouští a **nevyžaduje
`JWT_SECRET`** – žádné tokeny nepodepisuje, a proto ani nekontroluje jeho sílu.
Heslo zadané v CLI platí stejná pravidla jako na webu (8 až 72 bajtů).

Před dotazem na heslo vypíše, který `.env` a kterou databázi použil, takže je
hned vidět, kdyby mířil jinam, než chcete.

`user set-role` odmítne odebrat roli poslednímu administrátorovi – nejdřív
povyšte někoho dalšího.

---

## Audio scanner

Scanner se spustí **automaticky při startu backendu** a:

1. Při startu projde `AUDIO_ROOT` a přidá do databáze všechny audio soubory, které v ní ještě nejsou (totéž spustí admin kdykoliv znovu tlačítkem v administraci)
2. Sleduje `AUDIO_ROOT` (vč. podadresářů) a reaguje na nové soubory v reálném čase
3. Čeká, dokud se soubor nepřestane měnit (kopírování dokončeno) – kontrola každé 3 s, stabilita 10 s
4. Extrahuje metadata z audio tagů a vloží knihu do databáze

**Podporované formáty:** `.mp3`, `.m4a`, `.m4b`, `.ogg`, `.flac`, `.opus`, `.aac`, `.wav`

**Pořadí kapitol** (`chapters.position`) se určuje v tomto pořadí priority:

1. **Ruční pořadí** nastavené editorem v rozhraní – přežije i opravu kapitol
2. **Číslo disku a tracku z tagů** (`Disc`, `Track`); každý disk má vlastní
   rozsah tisícovek, takže si CD1 a CD2 nesahají na pozice
3. **Přirozené pořadí názvu souboru** mezi audio soubory adresáře – čísla se
   porovnávají jako čísla, takže `2.mp3` je před `10.mp3`
4. Jinak další v řadě

Obsazenou pozici scanner nikdy nepřepíše, jen posune na první volnou. Mezery
v číslování ničemu nevadí, kapitoly se řadí podle relativního pořadí.

**Priorita metadat z tagů:**

| Pole | Pořadí čtení |
|------|-------------|
| Název knihy | `Album` → `Title` tag → název souboru |
| Autoři | `AlbumArtist` → `Composer` → `Artist` → název adresáře |
| Vypravěč | `Artist` (pokud se liší od autorů) |
| Jazyk | `TLAN` (ID3) / `LANGUAGE` (FLAC, Ogg, M4B), pokud je v číselníku → výchozí jazyk knihovny |
| Délka | `ffprobe` → `1 s` (placeholder, opravit přes API) |

**Autoři:** kniha jich může mít víc. Tag se rozdělí na jednotlivá jména podle
oddělovačů `;` `/` `&` `|`, slov „a“ / „and“ a podle čárky (ta se ale bere jako
oddělovač jen tehdy, nejde-li o tvar `Příjmení, Křestní`). Každé jméno se pak
rozdělí na **křestní / prostřední / příjmení**:

| Tag | Křestní | Prostřední | Příjmení |
|-----|---------|------------|----------|
| `Jan Amos Komenský` | Jan | Amos | Komenský |
| `Komenský, Jan Amos` | Jan | Amos | Komenský |
| `Karel Čapek` | Karel | – | Čapek |
| `Homér` | – | – | Homér |

Jednoslovné jméno se ukládá jako příjmení – podle něj se autoři řadí i hledají.
Autor je v databázi jednoznačně určen trojicí jmen, takže stejný autor ze dvou
různých souborů vznikne jen jednou. Pořadí autorů z tagu se zachovává, první je
hlavní autor (podle něj scanner páruje soubory ke knize).

**Obálky:** při ingestu knihy scanner hledá obálku v tomto pořadí:

1. **Obrázek v adresáři s audio soubory** (`.jpg`, `.jpeg`, `.png`, `.webp`, `.gif`, `.bmp`) –
   pokud jich je víc, použije se **největší** (podle velikosti souboru)
2. **Obrázek vložený v tagu** audio souboru (`APIC` / `covr`)

Nalezená obálka se zkopíruje do `COVER_ROOT` jako `<book_id>.<přípona>` a relativní
cesta se uloží do `books.cover_path`. Kniha, která už obálku má (a soubor v
`COVER_ROOT` existuje), se znovu nepřepisuje. Obrázky nad 20 MB se ignorují.

**Duplicity scanner nehlídá.** Identita kapitoly je cesta k souboru, takže
tatáž kniha nakopírovaná do druhého adresáře je pro něj nový obsah a založí
ji podruhé. Zabránit tomu nemůže – běží bez obsluhy a nemá se koho zeptat –,
ale když zakládá knihu, která v knihovně podle názvu nebo album tagu už je,
napíše to do logu, vystaví ve stavu scanneru a započítá na Přehled.

---

## Kontrola dat

V administraci (**Knihovna**) jsou tři nezávislé kontroly. Každá má napřed
náhled, který nic nemění, a teprve potom se provádí. Server se kvůli nim
zastavovat nemusí; souběžný požadavek skončí `409`.

**Kontrola kapitol a souborů** (`/admin/library/repair`, CLI
`libriter repair-chapters`) porovnává databázi s diskem v obou směrech:

| Nález | Co se s ním stane |
|-------|-------------------|
| Soubor na disku, který v DB chybí | kapitoly knihy se smažou a scanner je načte znovu |
| Kapitola z adresáře, který s knihou nesouvisí | totéž – dvě vydání slepená do jedné knihy |
| Dvě knihy se stejným album tagem v jednom adresáři | novější se smaže, starší (s metadaty) zůstane |
| **Kniha bez jediného souboru na disku** | smaže se celá i s metadaty |
| **Kniha, které chybí jen část souborů** | smažou se ty kapitoly, délka knihy se přepočítá |

Poslední dva řádky jsou to, co dřív neuměla žádná kontrola: záznam po knize
smazané z disku zůstával v knihovně a projevil se až chybou `404` při přehrání.

**Pojistka proti nepřipojenému disku.** Prázdný `AUDIO_ROOT` u neprázdné
databáze vypadá stejně jako vyprázdněná knihovna, jen by oprava smazala
všechno. Proto:

- nečitelný nebo neexistující `AUDIO_ROOT`, nebo ani jeden audio soubor
  v něm, zatímco DB nějaké zná → kontrola se **vůbec nespustí** (`503`);
- chybí-li přes 25 % kapitol (a aspoň 5), nešlo na něco sáhnout, nebo by
  zmizelo přes 20 knih naráz → plán se vypíše, ale **chybějící soubory se
  nesmažou**. Vynutí je až zaškrtnutí v rozhraní, resp. `--force-missing`
  v CLI.

Audio soubory oprava nemaže nikdy, jen záznamy v databázi. Ruční pořadí
kapitol (`chapter_order_overrides`) zůstává, takže když soubory vrátíte,
pořadí se obnoví.

> **Pozor:** se smazanou knihou mizí kaskádou i hodnocení, záložky, deník
> poslechu a stav „doposlechnuto“ všech uživatelů u té knihy. Mazání
> *poslechu* je něco jiného – tam stav i odposlouchaný čas zůstávají.

**Možné duplikáty** (`/admin/library/duplicates`) hlásí tentýž titul zavedený
víckrát na nesouvisejících místech knihovny – shoda album tagu, jinak shoda
názvu zbaveného diakritiky a velikosti písmen, vždy při různém umístění. Je to
**jen hlášení**: dvě vydání téhož titulu s jiným vypravěčem jsou legitimní, a
smazat kopii znamená sáhnout na soubory. To uděláte v detailu knihy.

Falešný nález jde odmítnout tlačítkem **Není to duplicita** – skupina se
přestane hlásit, ale zůstane pod „Zobrazit odmítnuté“, odkud ji lze vrátit.
Odmítnutí platí pro **konkrétní složení skupiny**: jakmile přibude třetí kopie,
klíč přestane sedět a nález se objeví znovu. To je záměr – o nové knize nikdo
nerozhodoval. Smazáním knihy odmítnutí zaniká kaskádou.

**Sloučení rozdělených knih** (`/admin/library/merge`) řeší opačnou vadu: jednu
knihu, kterou scanner rozsekal na víc záznamů, protože část souborů nese jiný
album tag. Kapitoly se přesunou do nejstarší knihy, soubory zůstanou.

---

## API přehled

Základní URL: `http://localhost:8080/api/v1`

### Autentikace

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/auth/config` | Je registrace zapnutá a s jakou rolí | veřejné |
| `POST` | `/auth/register` | Registrace nového uživatele | veřejné |
| `POST` | `/auth/login` | Přihlášení `{login, password}` – `login` se porovná s loginem i e-mailem; vrátí JWT token | veřejné |
| `GET` | `/auth/stream-token` | Krátkodobý token pro adresu audia (24 h) | přihlášený |
| `POST` | `/auth/mobile-token` | Dlouhodobý token pro mobilní aplikaci | webová relace |

Při vypnuté registraci (výchozí stav nové instance) vrací `POST /auth/register`
`403`; přepínač je v administraci (viz níže). Přihlášení, registrace
a párování televize mají limity na IP a přihlašovací jméno – překročení vrací
`429` `auth.rate_limited` s `Retry-After` (viz
[Bezpečnost](#bezpečnost)). Heslo delší než 72 bajtů server odmítne
(`400` `auth.password_too_long`) – bcrypt by zbytek tiše zahodil.

„Webová relace“ znamená přihlašovací token z `/auth/login`. Token mobilu nebo
televize na takové cestě dostane `403` `auth.web_session_required`.

Všechny ostatní endpointy vyžadují hlavičku:
```
Authorization: Bearer <token>
```

Výjimkou je `GET /books/{id}/cover` – obálky se načítají přes `<img>`, které
hlavičku `Authorization` poslat neumí. Ochranou je neuhodnutelné UUID knihy.

Druhou výjimkou je `GET /chapters/{id}/audio`: `<audio>` hlavičku poslat také
neumí, ale audio je proti obálce citlivější, takže se ověřuje tokenem v adrese.
Není to přihlašovací token – `GET /auth/stream-token` vydá samostatný token
platný 24 hodin, který **umí jen streamovat**. Opačně to platí taky: stream
token API nikam jinam nepustí.

Mobilní aplikace má třetí druh tokenu. S přihlašovacím tokenem (72 h) by po
víkendu bez signálu žádala heslo u knihy, kterou má celou staženou v telefonu,
proto si hned po přihlášení vymění `POST /auth/mobile-token` za token s delší
platností (`JWT_MOBILE_EXPIRY_DAYS`, výchozí 365 dní):

```jsonc
// POST /auth/mobile-token   (název zařízení v hlavičce X-Device-Name)
→ { "token": "<jwt>", "expires_at": "2027-09-17T18:22:03Z" }
```

Každý mobilní (a televizní) token je **relace zařízení**: uživatel ji vidí
v profilu pod názvem z hlavičky `X-Device-Name` (televize pod názvem
z párování) a může ji odvolat. Mobilní token otevírá API **jen s právy
čtenáře** (i u účtu editora či admina) a **ne audio** – tam dál platí jen
stream token v adrese. Další mobilní token jím vyrazit nejde (`403`), aby se
uniklý token nemohl prodlužovat donekonečna; obnovuje se skutečným
přihlášením. Smazání účtu, odvolání zařízení, „Odhlásit všude“ i změna hesla
ho zneplatní okamžitě, protože server stav účtu a relace ověřuje při každém
požadavku (s krátkou cache).

### Uživatelé

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/users` | Seznam uživatelů | admin |
| `GET` | `/users/{id}` | Detail uživatele | admin / vlastní profil |
| `PUT` | `/users/{id}` | Aktualizace jména, emailu a loginu (prázdný login ho odebere) | admin / vlastní profil, webová relace |
| `PUT` | `/users/{id}/password` | Změna hesla | admin / vlastní profil, webová relace |
| `PUT` | `/users/{id}/appearance` | Uložení vzhledu (`color_scheme`, `theme_mode`) | vlastní profil |
| `PUT` | `/users/{id}/role` | Nastavení role | admin |
| `DELETE` | `/users/{id}` | Smazání uživatele | admin |
| `GET` | `/users/{id}/devices` | Přihlášené mobily a televize (název, kdy přihlášeno, naposledy viděno) | admin / vlastní profil, webová relace |
| `DELETE` | `/users/{id}/devices/{sid}` | Odhlášení jednoho zařízení | admin / vlastní profil, webová relace |
| `POST` | `/users/{id}/logout-all` | Odhlásit všude – zneplatní všechny tokeny účtu, volajícímu vrátí nový | admin / vlastní profil, webová relace |

Vlastní účet vrátí na `DELETE` `400` a poslední administrátor `409` (platí
i pro snížení jeho role).

Kdo mění **vlastní** heslo, e-mail nebo přihlašovací jméno
(`PUT /users/{id}/password`, `PUT /users/{id}`), posílá i `current_password`;
samotná změna zobrazovaného jména ho nepotřebuje a admin u cizího účtu také ne.
Chybějící heslo vrátí `400` `auth.current_password_required`, špatné `403`
`auth.current_password_invalid`. Změna hesla i reset adminem odhlásí všechny ostatní relace
účtu (web, mobily, televize) a zapíše se do auditu. Při změně vlastního hesla
vrátí odpověď nový token, se kterým web zůstane přihlášený.

### Administrace

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `POST` | `/admin/users` | Založení účtu s libovolnou rolí | admin |
| `GET` | `/admin/settings/metadata` | Zdroje metadat, jejich pořadí a stav | admin |
| `PUT` | `/admin/settings/metadata` | Uložení zdrojů (platí okamžitě) | admin |
| `GET` | `/admin/settings/registration` | Nastavení registrace | admin |
| `PUT` | `/admin/settings/registration` | Uložení nastavení registrace | admin |
| `GET` | `/admin/settings/library` | Nastavení knihovny (výchozí jazyk nových knih) | admin |
| `PUT` | `/admin/settings/library` | Uložení nastavení knihovny | admin |
| `GET` | `/admin/scanner` | Stav scanneru | admin |
| `POST` | `/admin/scanner/rescan` | Spuštění průchodu knihovnou | admin |
| `GET` | `/admin/library/repair` | Náhled kontroly kapitol a souborů (nic nemění) | admin |
| `POST` | `/admin/library/repair` | Provedení opravy | admin |
| `GET` | `/admin/library/duplicates` | Hlášení možných duplikátů (jen čtení) | admin |
| `POST` | `/admin/library/duplicates/dismiss` | „Není to duplicita“ – `{"key": "…"}` | admin |
| `DELETE` | `/admin/library/duplicates/dismiss?key=` | Vrácení odmítnuté skupiny mezi nálezy | admin |
| `GET` | `/admin/library/merge` | Náhled sloučení rozdělených knih (nic nemění) | admin |
| `POST` | `/admin/library/merge` | Sloučení rozdělených knih | admin |
| `GET` | `/admin/stats` | Statistiky knihovny | admin |
| `GET` | `/admin/system` | Verze, cesty, ffprobe, místo na disku | admin |
| `GET` | `/admin/audit?limit=&before=` | Výpis administrativních akcí | admin |
| `GET` | `/admin/listening` | Přehled poslechu všech uživatelů | admin |
| `GET` | `/admin/listening/{id}` | Poslechy, stav knih a deník posledních 90 dní jednoho uživatele | admin |

Zápis zdrojů metadat nahrazuje celé nastavení. Pořadí v seznamu je pořadí, ve
kterém se zdroje zkoušejí; `providers` je výchozí pořadí, `languages` vlastní
pořadí pro knihy v daném jazyce (kód ISO 639-1 z číselníku jazyků):

```jsonc
// PUT /admin/settings/metadata
{ "providers": [ { "name": "databazeknih", "enabled": true },
                 { "name": "googlebooks",  "enabled": false } ],
  "languages": [ { "language": "en",
                   "providers": [ { "name": "audible_com", "enabled": true },
                                  { "name": "goodreads",   "enabled": true } ] } ],
  "google_books_api_key": null }
```

Klíč Google Books server zpátky nevydává – `GET` vrací jen
`google_books_api_key_set` (`true`/`false`). V `PUT` chybějící nebo `null`
klíč znamená „beze změny“, prázdný řetězec klíč smaže a jiná hodnota ho
nahradí.

Průchod knihovnou i oprava kapitol běží na pozadí; druhý souběžný požadavek
skončí `409`. Plán opravy si server vždy sestaví sám, klient mu seznam knih ke
smazání neposílá. Audit se stránkuje kurzorem: `next_before` z odpovědi se
pošle jako `before` v dalším požadavku.

Kontrola kapitol vrací `503`, když `AUDIO_ROOT` není dostupný (viz Kontrola
dat). Sepnutou pojistku přebije nepovinné tělo `POST`u:

```jsonc
// POST /admin/library/repair
{ "force_missing": true }   // smazat chybějící soubory i přes pojistku
```

### Knihy

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/books` | Seznam knih | reader+ |
| `GET` | `/books/{id}` | Detail knihy | reader+ |
| `GET` | `/books/{id}/cover` | Obrázek obálky (soubor z `COVER_ROOT`) | veřejné |
| `GET` | `/books/{id}/chapters` | Kapitoly (audio soubory) v pořadí přehrávání | reader+ |
| `GET` | `/books/progress` | Stav knih přihlášeného uživatele (rozposlouchané, doposlechnuté) | reader+ |
| `PUT` | `/books/{id}/progress` | Ruční označení knihy za doposlechnutou (`{"finished": true}`) i jeho zrušení | reader+ |
| `DELETE` | `/books/{id}/progress` | Návrat knihy mezi neposlechnuté | reader+ |
| `POST` | `/books` | Přidání knihy | editor+ |
| `PUT` | `/books/{id}` | Aktualizace knihy (úplná náhrada) | editor+ |
| `PATCH` | `/books/{id}` | Aktualizace jen poslaných polí | editor+ |
| `PUT` | `/books/{id}/cover` | Stažení obálky ze zdroje metadat (`{"url": "<cover_url>"}`) | editor+ |
| `PUT` | `/books/{id}/chapters/order` | Ruční pořadí kapitol | editor+ |
| `DELETE` | `/books/{id}?delete_files=true` | Smazání knihy, volitelně i souborů | admin |

Kniha má autory ve vazbě M:N. Při zápisu se posílá `author_ids` (alespoň jedno
ID, pořadí určuje hlavního autora), ve čtení se vrací pole `authors` s celými
záznamy autorů:

```jsonc
// POST /books
{ "author_ids": ["<uuid>", "<uuid>"], "title": "Ze života hmyzu",
  "duration_seconds": 7200, "file_path": "capek/ze-zivota-hmyzu" }

// GET /books/{id}
{ "id": "<uuid>", "title": "Ze života hmyzu",
  "authors": [ { "id": "<uuid>", "first_name": "Karel", "middle_name": "",
                 "last_name": "Čapek", "name": "Karel Čapek" }, ... ] }
```

Kapitola je jeden audio soubor. Celá cesta k souboru se nevystavuje (adresář
knihy je v `file_path` knihy), klient dostane jen název souboru – podle něj se
pozná, jestli pořadí sedí. `start_offset_seconds` je začátek kapitoly v rámci
celé knihy, počítá se ze součtu délek předchozích kapitol. `size_bytes` je
velikost souboru; `0` znamená neznámou (záznam z doby před migrací 012) a
doplní ji další průchod scanneru nebo „Rescan“ v administraci.

```jsonc
// GET /books/{id}/chapters
[ { "id": "<uuid>", "position": 1, "title": "Kapitola 1", "file_name": "01.mp3",
    "start_offset_seconds": 0, "duration_seconds": 1834, "size_bytes": 29344512 }, ... ]

// PUT /books/{id}/chapters/order – všechny kapitoly knihy, každá právě jednou
{ "chapter_ids": ["<uuid>", "<uuid>", "<uuid>"] }
```

**`PUT` vs. `PATCH`:** `PUT` je úplná náhrada a vyžaduje i `file_path`. Ten se
ale přes API nikdy nevrací (cesty k audiu jsou v režii scanneru), takže klient,
který knihu jen četl, nemá co poslat a `PUT` by cestu přepsal. Na úpravy proto
slouží `PATCH`, který mění výhradně pole obsažená v těle:

```jsonc
// PATCH /books/{id} – vynechané pole zůstane beze změny, null sloupec vyprázdní
{ "title": "Nový název", "narrator": null, "published_year": 1936 }
```

`PATCH` pole `file_path` nepřijímá vůbec (skončí `400`, stejně jako každé jiné
neznámé pole). Ověřuje se jen to, co klient poslal: `title` nesmí být prázdný,
`duration_seconds` musí být kladné, `internal_rating` 1–5 nebo `null`,
`published_year` (rok prvního vydání) 1000 až příští rok nebo `null` a `author_ids`
musí obsahovat alespoň jednoho autora.

### Autoři

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/authors` | Seznam autorů | reader+ |
| `GET` | `/authors/{id}` | Detail autora | reader+ |
| `GET` | `/authors/{id}/image` | Fotka autora (soubor z `AUTHOR_IMAGE_ROOT`) | veřejné |
| `POST` | `/authors` | Přidání autora | editor+ |
| `PUT` | `/authors/{id}` | Aktualizace autora | editor+ |
| `PUT` | `/authors/{id}/image` | Stažení fotky ze zdroje metadat | editor+ |
| `DELETE` | `/authors/{id}/image` | Smazání fotky | editor+ |
| `DELETE` | `/authors/{id}` | Smazání autora | admin |

Jméno se posílá po částech (`first_name`, `middle_name`, `last_name`); povinné
je `last_name`. Místo částí lze poslat celé jméno v `name` – rozdělí se stejnou
logikou jako tagy (`"Komenský, Jan Amos"` i `"Jan Amos Komenský"`). Odpověď
obsahuje části i složené `name`.

Volitelně lze poslat `birth_year` a `death_year` (1000 až letošní rok, úmrtí
nesmí předcházet narození – jinak `400`).

Autor se stejnou trojicí jmen vrátí `409 Conflict`; stejně dopadne mazání
autora, který má v knihovně knihy.

**Fotka autora** se nenahrává souborem, ale stáhne se ze zdroje metadat:

```jsonc
// PUT /authors/{id}/image
{ "url": "https://www.databazeknih.cz/img/authors/10_/101/karel-capek-z04-101.jpg" }
```

Adresu určuje klient, proto se pouští jen hostitelé **zapnutých** zdrojů
metadat (viz níže) – cizí nebo vnitřní adresa skončí `400`, takže přes tenhle
endpoint nejde server donutit sáhnout kamkoliv. Odpověď musí být obrázek
(`Content-Type: image/*`, max 20 MB), jinak `502`. Soubor se uloží do
`AUTHOR_IMAGE_ROOT` jako `<author_id>.<přípona>` a jeho název jde do
`authors.image_path`.

`GET /authors/{id}/image` je veřejný ze stejného důvodu jako obálky knih –
`<img>` v prohlížeči neumí poslat hlavičku `Authorization`.

### Série

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/series` | Seznam sérií | reader+ |
| `GET` | `/series/{id}` | Detail série | reader+ |
| `POST` | `/series` | Přidání série | editor+ |
| `PUT` | `/series/{id}` | Aktualizace série | editor+ |
| `DELETE` | `/series/{id}` | Smazání série | admin |

### Poslech

Poslech (session) drží, co uživatel právě poslouchá: jednu knihu, celou sérii,
nebo ručně poskládaný seznam. Rozposlouchaných může být víc naráz. Session vidí
a mění jen její vlastník – cizí ID vrací `404`, aby o cizím účtu nic neprozradilo.

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/sessions` | Poslechy uživatele (nedoposlechnuté první) | reader+ |
| `POST` | `/sessions` | Založení nebo pokračování poslechu | reader+ |
| `GET` | `/sessions/{id}` | Detail poslechu | reader+ |
| `PUT` | `/sessions/{id}/position` | Uložení kapitoly a pozice | reader+ |
| `POST` | `/sessions/sync` | Dávka pozic z offline zařízení | reader+ |
| `POST` | `/sessions/{id}/items` | Přidání knih a sérií na konec | reader+ |
| `DELETE` | `/sessions/{id}` | Smazání poslechu | reader+ |

Tělo `POST /sessions` určuje `kind`:

```jsonc
{ "kind": "book",   "book_id": "<uuid>" }
{ "kind": "series", "series_id": "<uuid>" }
{ "kind": "list",   "title": "Na cesty", "book_ids": ["<uuid>"], "series_ids": ["<uuid>"] }
```

U knihy a série vrací `200` s **existujícím** rozposlouchaným poslechem a `201`
jen u opravdu nového – druhé „Přehrát“ u téže knihy tak pokračuje místo
zakládání duplicity. Kniha se přitom hledá i uvnitř sérií a seznamů. Série se
rozbalí na díly podle `series_position` (díl bez pořadí jde na konec), seznam
vzniká vždy nový a duplicitní knihy v něm padají. Prázdný výběr vrací `400`.

`PUT /sessions/{id}/position` je zápis, který posílá přehrávač každých 10 sekund
poslechu a při každé změně:

```jsonc
{
  "book_id": "<uuid>",
  "chapter_id": "<uuid>",      // pozice se měří v kapitole, ne v celé knize
  "position_seconds": 124,
  "playback_speed": 1.25,      // 0.5 až 3.0
  "finished": false,           // true = doposlechnuto; další zápis příznak zruší
  "listened_seconds": 10,      // sekundy obsahu od minulého zápisu; server ořízne na 0–600
  "book_finished": false       // doposlechnutá poslední kapitola této knihy
}
```

`listened_seconds` jde do deníku poslechu: přehrávač sčítá jen plynulý posun
přehrávání, takže převíjení ani výměna kapitoly se nepočítají. Nesmyslná
hodnota se ořízne, pozice se uloží tak jako tak. `book_finished` označí knihu
za doposlechnutou – posílá se na konci její poslední kapitoly, dřív než poslech
přejde na další knihu. Doposlechnutí knihy pak už další poslech neruší, na
rozdíl od `finished` celého poslechu.

Každá kniha poslechu si nese vlastní kapitolu a pozici, takže skok na jiný díl
série nic neztratí. Kniha mimo poslech vrací `400`, stejně jako kapitola cizí
knihy nebo rychlost mimo rozsah.

Volitelně lze poslat i `recorded_at` (čas vzniku pozice na klientovi) a
`device_id`. Webový přehrávač je neposílá a server dosadí své „teď“; mobilní
aplikace je vyplňuje, aby dávka nasbíraná offline nepřepsala novější pozici
z jiného zařízení. Zastaralý zápis vrací `200` s tím, co na serveru platí –
klient se podle odpovědi srovná.

#### Dávková synchronizace offline poslechu

Mobilní aplikace poslouchá i bez spojení a pozice si ukládá do fronty. Po
připojení je odešle najednou:

```jsonc
// POST /sessions/sync   (nejvýš 500 událostí na dávku)
{
  "device_id": "<uuid zařízení>",
  "events": [{
    "id": "<uuid události, přiděluje klient>",
    "session_id": "<uuid>",
    "book_id": "<uuid>",
    "chapter_id": "<uuid>",
    "position_seconds": 1234,
    "playback_speed": 1.25,
    "listened_seconds": 10,
    "finished": false,
    "book_finished": false,
    "recorded_at": "2026-09-17T18:22:03+02:00"
  }]
}

→ {
  "results":  [ { "id": "<uuid>", "status": "applied" } ],
  "sessions": [ /* aktuální stav dotčených poslechů */ ]
}
```

Události se zpracují v pořadí, ve kterém vznikly, a každá zvlášť – jedna vadná
nezhatí zbytek dávky. `status` je jeden ze čtyř:

| Stav | Význam |
|------|--------|
| `applied` | pozice i deník poslechu se zapsaly |
| `stale` | poslech se připsal, pozici ale drží novější zápis odjinud |
| `duplicate` | tuhle událost server už jednou započetl |
| `rejected` | událost neprošla kontrolou; `error` říká proč |

Klient smaže z fronty všechny vrácené `id` bez ohledu na stav – opakováním se
žádný z nich nezlepší. Podle `id` se pozná opakovaně poslaná dávka (ztracená
odpověď, restart aplikace), takže se minuty v deníku poslechu nezapočítají
dvakrát; server si už zpracovaná ID pamatuje 30 dní.

Den v deníku poslechu se bere z `recorded_at` (v UTC), ne ze serverových hodin –
poslech z telefonu, který byl přes noc offline, tak patří do včerejška. Razítko
víc než 5 minut v budoucnosti (špatně nastavené hodiny) se ořízne na serverové
„teď“; minulost se přijímá, jaká je.

### Audio

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET`, `HEAD` | `/chapters/{id}/audio?t=<token>` | Stream audio souboru kapitoly | stream token |

Odpovídá `http.ServeContent`, takže umí `Range` a vrací `206 Partial Content` –
přetáčení nestahuje soubor od začátku. Token do `t` vydá
`GET /auth/stream-token` (platnost 24 h, pouze streamování).

Cesta z `chapters.file_path` se před otevřením ověřuje proti `AUDIO_ROOT`, takže
ani ručně upravený záznam v databázi nepustí ven z knihovny.

Za reverzní proxy patří audio vlastní `location` s dlouhým čtecím timeoutem:
v pauze přestane prohlížeč číst a proxy by spojení jinak po pár minutách shodila.
Hotová konfigurace je v `deploy/nginx/`.

### Metadata knih

| Metoda | Endpoint | Popis | Přístup |
|--------|----------|-------|---------|
| `GET` | `/metadata/sources?language=<kód>` | Zdroje v pořadí, ve kterém se pro jazyk zkoušejí | editor+ |
| `GET` | `/metadata/search?q=<dotaz>&author=<autor>&language=<kód>` | Vyhledání knihy | editor+ |
| `GET` | `/metadata/book?url=<url>` | Metadata knihy dle URL | editor+ |
| `GET` | `/metadata/book/{id}` | Metadata knihy dle ID databazeknih.cz | editor+ |
| `GET` | `/metadata/author/search?q=<dotaz>&ui_language=<kód>` | Vyhledání autora | editor+ |
| `GET` | `/metadata/author?url=<url>` | Metadata autora dle URL | editor+ |

Zdroje a jejich pořadí se vybírají podle `language` (jazyk knihy): jazyk
s vlastním profilem v administraci použije ten, ostatní (i bez `language`)
výchozí pořadí. Vyhrává první zdroj, který něco najde. Detail podle URL
a metadata autorů přijmou adresu kteréhokoli zdroje zapnutého aspoň v jednom
profilu. Audible (`audible_com`, `audible_de`) vrací i vypravěče (`narrator`)
a jazyk vydání (`language`); Goodreads je scraper bez API a web občas roboty
odmítne, proto je v pořadí za Audible.

Typický workflow editora:
```
GET /metadata/search?q=Sapkowski+Zaklínač
→ [ { "id": 1234, "title": "Zaklínač", "author": "", "year": 0,
      "url": "https://www.databazeknih.cz/prehled-knihy/...",
      "source": "databazeknih" }, ... ]

GET /metadata/book?url=https://www.databazeknih.cz/...
→ { "id": 160, "title": "...", "author": "...", "author_id": 101,
    "description": "...", "genres": [...], "cover_url": "...", "rating": 100,
    "publisher": "...", "year": 1936, "original_title": "", "source_url": "...",
    "source": "databazeknih" }

PATCH /books/{id}   (s daty z metadat)
```

Odpovědi jsou v `snake_case` jako zbytek API. `rating` je hodnocení zdroje
v procentech (0–100) – **není** to `internal_rating` knihy (1–5). `year` je
rok **prvního vydání díla** – u překladů rok originálu (databazeknih.cz ho
bere ze sekce „Více info“, OpenLibrary z `first_publish_year`); Google Books
zná jen rok konkrétního vydání. `original_title` je název originálu
u překladů. Nevyplněná pole zůstávají nulová: ne každý zdroj dává autora a rok
už v seznamu výsledků a ne každý zná nakladatele.

#### Zdroje a jejich pořadí

Které zdroje se používají a v jakém pořadí, nastavuje **admin v administraci**
(Administrace → Zdroje metadat). Změna platí okamžitě, server se nerestartuje.
`METADATA_PROVIDERS` a `GOOGLE_BOOKS_API_KEY` z `.env` slouží jen jako výchozí
hodnota, dokud nastavení nikdo neuložil; potom vyhrává databáze.

Zkouší se odshora a vrátí se výsledky **prvního, který něco najde** – zdroj,
který spadne nebo nic nevrátí, se přeskočí. Rozbitý scraper tak funkci
nezablokuje. Vypnutý zdroj se nepoužije ani pro stahování fotek autorů;
s vypnutými všemi zdroji metadata nefungují vůbec.

| Zdroj | Typ | Poznámka |
|-------|-----|----------|
| `databazeknih` | scraper HTML | Nejlepší pokrytí českých titulů. Vrací i žánry, nakladatele, hodnocení a u překladů název a rok originálu (druhý požadavek na sekci „Více info“). |
| `cbdb` | scraper HTML | Česká databáze, dobrý doplněk. Nedává rok vydání ani nakladatele (patří konkrétnímu vydání). |
| `openlibrary` | oficiální JSON API | Zdarma, bez klíče a bez limitu. Česká beletrie je děravá. Rok ani nakladatel u díla nejsou. |
| `googlebooks` | oficiální JSON API | Bez klíče platí anonymní denní kvóta **sdílená pro celou IP** – snadno se vyčerpá (`429`). Vlastní klíč se zadá do `GOOGLE_BOOKS_API_KEY`. Autory jako samostatné záznamy nemá, hledá jen knihy. |

`GET /metadata/book?url=` si zdroj vybere podle domény v adrese; tím zároveň
vzniká allowlist, protože cizí adresu neobslouží nikdo (`400`). Endpoint
`/metadata/book/{id}` pracuje s číselným ID specifickým pro databazeknih.cz
a vrací `404`, když tento zdroj není zapnutý.

`GET /metadata/sources` vrátí, které zdroje jsou zapnuté a v jakém pořadí –
zvlášť pro knihy a zvlášť pro autory:

```jsonc
{ "books":   ["databazeknih", "cbdb", "openlibrary", "googlebooks"],
  "authors": ["databazeknih", "cbdb", "openlibrary"] }
```

#### Metadata autorů

Zdroje pro hledání autora se vybírají podle jazyka rozhraní (`ui_language`),
aby byl životopis v jazyce, kterému editor rozumí: profil toho jazyka, když
pro něj profil není, anglický profil.

Obálku z `cover_url` stáhne `PUT /books/{id}/cover`. Stahuje se jen z adres,
které některý zapnutý zdroj prohlásí za své obálky; dialog úpravy knihy ji
knize bez obálky převezme rovnou, existující obálku nahradí jen na vyžádání.

`GET /metadata/author/search?q=` a `GET /metadata/author?url=` fungují stejně
jako u knih, jen je neumí `googlebooks`, `audible_*` a `goodreads`. Vrací jméno (celé i rozdělené na
části stejně, jako se ukládá u autora), životopis, roky života a adresu fotky:

```jsonc
// GET /metadata/author?url=https://www.databazeknih.cz/autori/karel-capek-101
{ "id": 101, "name": "Karel Čapek",
  "first_name": "Karel", "middle_name": "", "last_name": "Čapek",
  "bio": "Český prozaik, dramatik…",
  "image_url": "https://www.databazeknih.cz/img/authors/…/karel-capek-z04-101.jpg",
  "birth_year": 1890, "death_year": 1938,
  "source_url": "https://www.databazeknih.cz/autori/karel-capek-101",
  "source": "databazeknih" }
```

Fotku stáhne až `PUT /authors/{id}/image` (viz Autoři výše).

Co který zdroj u autorů dá:

| Zdroj | Životopis | Roky | Fotka |
|-------|-----------|------|-------|
| `databazeknih` | ano (nejobsáhlejší) | ano | ano |
| `cbdb` | ano | ano | ano |
| `openlibrary` | často prázdný | ano | jen někdy |

Na přehledu autora má databazeknih.cz životopis zkrácený zhruba na 250 znaků
(a jen v JSON-LD), proto se celý text dotahuje ze stránky `/zivotopis/<slug>-<id>`
druhým požadavkem. U popisů knih se odřezává ovládací odkaz „… celý text“
a u cbdb.cz patička „(Založil/a: …)“ – text samotný zkrácený není.

U OpenLibrary je potřeba počítat s duplicitními záznamy téhož autora – většina
z nich je prázdná, proto je ve výchozím pořadí až za českými zdroji.

České zdroje čtou detail autora přednostně z JSON-LD (`schema.org/Person`),
které je proti změnám rozložení stránky odolnější než hledání v HTML.

Scrapery stojí na HTML cizích webů a ty se mění bez ohlášení – databazeknih.cz
si například přesunul vyhledávání z `/hledat` na `/search?in=books`. Když se
zdá, že import nefunguje, nejrychleji to prověří živý smoke test:

```bash
cd server
LIBRITER_LIVE_METADATA=1 go test ./internal/metadata/ -run Live -v
```

Běžné `go test ./...` na cizí weby nechodí, tenhle test se bez proměnné
přeskakuje. Selhání zdroje se v API projeví jako `502` s konkrétním důvodem
v těle, vypršení časového limitu jako `504`.

### Zdraví serveru

```
GET /health
```

### Ostatní cesty

Vše mimo `/health` a `/api/v1/*` obsluhuje webové rozhraní: existující soubor se
odešle přímo, jinak se vrátí `index.html` a o cestu se postará routing v prohlížeči.
Neznámé cesty pod `/api/v1/` vracejí JSON `{"error":"endpoint nenalezen"}`.

---

## Role a oprávnění

| Role | Čtení knih | Editace knih | Mazání | Správa uživatelů | Administrace |
|------|:----------:|:------------:|:------:|:----------------:|:------------:|
| **reader** | ✓ | — | — | — | — |
| **editor** | ✓ | ✓ | — | — | — |
| **admin** | ✓ | ✓ | ✓ | ✓ | ✓ |

Roli nově registrovaného uživatele i to, jestli je registrace vůbec otevřená,
nastavuje admin (výchozí stav: registrace vypnutá, role **reader**). Role
existujícího účtu mění pouze admin – v administraci nebo přes
`PUT /users/{id}/role`.

Role se při ověření každého požadavku čte z databáze, ne z tokenu (s desetivteřinovou
cache), takže snížení role nebo smazání účtu platí hned i pro už vydané tokeny.
Tokeny mobilní aplikace a televize mají roli shora omezenou na **reader** –
editorské a administrátorské akce jdou jen z webu.
