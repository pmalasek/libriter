# Instalace aplikace Sceniter na Android (telefon, tablet, Android TV / Google TV)

Sceniter (`cz.sceniter.tv`) je **jedna společná aplikace** pro telefony a tablety s Androidem i pro televize s Android TV / Google TV (Android 7.0 / API 24 a novější). Rozhraní pro dotykovou obrazovku nebo ovladač televize si aplikace zvolí sama podle zařízení.

---

## 1. Instalace z Google Play (doporučeno)

Dokud je aplikace ve fázi **interního nebo uzavřeného testování**, **nezobrazí se při běžném vyhledávání** v Obchodě Play. Je potřeba použít přímý odkaz a účet přidaný mezi testery.

### Telefon a tablet

1. **Přijmi pozvánku do testování** – na telefonu (nebo v prohlížeči pod stejným Google účtem) otevři pozvánku do testování od správce:
   - pro uzavřené testování: `https://play.google.com/apps/testing/cz.sceniter.tv`
   - pro interní testování: přímý odkaz z Google Play Console (*Interní testování → Testeři → Kopírovat odkaz*)
   - potvrď **Stát se testerem**.
2. **Otevři stránku aplikace v Obchodě Play:**
   - `https://play.google.com/store/apps/details?id=cz.sceniter.tv`
3. Vpravo nahoře zkontroluj, že máš v Obchodě Play zvolený **stejný Google účet**, pro který byla pozvánka přijata.
4. Klepni na **Instalovat**.

### Android TV / Google TV (Xiaomi Mi TV, Chromecast, Sony, Nvidia Shield…)

Na televizi je nejjednodušší spustit instalaci **na dálku z prohlížeče** na počítači nebo telefonu:

1. Přihlas se v prohlížeči ke **stejnému Google účtu**, jaký máš na televizi (účet musí mít přijatou pozvánku do testování, viz výše).
2. Otevři stránku aplikace:
   - `https://play.google.com/store/apps/details?id=cz.sceniter.tv`
3. Klikni na **Instalovat** (nebo rozbal šipku *Nainstalovat na další zařízení*) a zaškrtni svou televizi.
4. Televize aplikaci sama během chvíle stáhne a nainstaluje. Další aktualizace už dostává automaticky přes Google Play.

---

## 2. Ruční instalace APK (sideload bez Google Play)

Hodí se pro rychlé otestování lokálního buildu nebo na zařízení bez Google Play.

> **Pozor na míchání s Google Play:** ručně nainstalované APK je podepsané jiným klíčem než balíček z Google Play (Play App Signing). Při přechodu mezi ručním APK a Google Play je vždy nutné původní aplikaci nejprve **odinstalovat**.

### Sestavení APK (na vývojovém počítači)

```bash
just tv-apk
```

Výsledný soubor vznikne v `sceniter-tv/dist/sceniter-tv.apk`.

### Instalace přímo v telefonu

1. Zkopíruj `sceniter-tv.apk` do telefonu (přes USB, cloud nebo e-mail).
2. Otevři soubor ve správci souborů a potvrď instalaci.
3. Pokud systém požádá o oprávnění, povol **Instalovat neznámé aplikace** pro daný správce souborů.
4. Na telefonech **Samsung** může ruční instalaci blokovat funkce *Automatické blokování* (*Nastavení → Zabezpečení a soukromí → Automatické blokování*).

### Instalace z počítače přes `adb` (telefon i Google TV)

1. **Povol ladění:**
   - **Telefon:** *Nastavení → O telefonu → Informace o softwaru → 7× klepnout na Číslo sestavení* → zpět do *Vývojářské možnosti → Ladění USB* a připojit telefon kabelem. Na displeji potvrdit povolení pro počítač.
   - **Android TV / Google TV:** *Nastavení → Systém → Informace → 7× kliknout na Číslo buildu* → *Možnosti pro vývojáře → Ladění přes USB / síť*. Pak se připojit po síti:
     ```bash
     adb connect <IP-adresa-televize>:5555
     ```
2. **Ověř připojení a nainstaluj APK:**
   ```bash
   adb devices
   adb install -r sceniter-tv/dist/sceniter-tv.apk
   ```

---

## 3. První spuštění a nastavení

1. **Adresa serveru:** zadej doménu nebo IP adresu svého serveru (např. `video.example.cz`). Schéma `https://` se doplní samo; pro adresy v domácí síti aplikace zkusí i `http://`.
2. **Přihlášení:**
   - **Telefon / tablet:** přihlas se e-mailem a heslem svého účtu (případně lze použít párovací kód).
   - **Android TV / Google TV:** na obrazovce se zobrazí QR kód a 8znakový kód – naskenuj ho telefonem nebo otevři adresu `/link` v prohlížeči a spárování potvrď.
3. **Prostorový zvuk 5.1 na Android TV (volitelné):**
   - Pokud máš televizi připojenou k receiveru nebo soundbaru s podporou Dolby Digital, můžeš v **Nastavení → Zvuk → Prostorový zvuk (AC3 / E-AC3)** přepnout na **Zapnuto (ponechat 5.1)**. Výchozí nastavení je vypnuto (server převádí AC3/E-AC3 na stereo, aby zvuk fungoval spolehlivě na každém zařízení).

---

## 4. Řešení nejčastějších problémů

### Chyba hned při instalaci nebo aktualizaci z Google Play

Nejčastější příčina: na zařízení zůstala **starší verze nainstalovaná ručně z APK nebo přes `adb`**. Google Play balíčky přepodepisuje vlastním klíčem (*Play App Signing*), takže Android aktualizaci přes lokálně podepsanou verzi odmítne (`INSTALL_FAILED_UPDATE_INCOMPATIBLE`).

**Řešení:** odinstaluj původní aplikaci Sceniter z telefonu/TV a nainstaluj ji znovu z Google Play:

```bash
# volitelně přes adb (pokud je zařízení připojené)
adb uninstall cz.sceniter.tv
```

### Aplikaci nevidím v Google Play / „Položka nebyla nalezena“

- Testovací aplikace se v Obchodě Play nedají vyhledat – vždy použij přímý odkaz `https://play.google.com/store/apps/details?id=cz.sceniter.tv`.
- Zkontroluj, že tvůj Google účet je v seznamu testerů a přijal testovací pozvánku.
- V aplikaci Obchod Play vpravo nahoře ověř, že jsi přihlášený správným Google účtem (pokud jich máš v telefonu víc).
- Na telefonu připojeném přes USB lze stránku aplikace v Obchodě Play otevřít přímo příkazem:
  ```bash
  adb shell am start -W --activity-clear-task \
    -a android.intent.action.VIEW \
    -p com.android.vending \
    -d "https://play.google.com/store/apps/details?id=cz.sceniter.tv"
  ```

### Videa s 5.1 zvukem na Android TV hrají potichu

Vypni volbu **Nastavení → Zvuk → Prostorový zvuk (AC3 / E-AC3)** – televize nebo připojený audio výstup nepodporuje přímý průchod AC3/E-AC3 a server zvuk převede do sterea.
