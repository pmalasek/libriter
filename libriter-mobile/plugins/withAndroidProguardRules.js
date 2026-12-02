const fs = require('node:fs')
const path = require('node:path')

// Stejný důvod jako u withAndroidReleaseSigning: bez fallbacku na process.cwd()
// by Node hledal @expo/config-plugins jen v libriter-mobile/node_modules.
const { withDangerousMod } = require(
  require.resolve('@expo/config-plugins', { paths: [__dirname, process.cwd()] }),
)

/**
 * Keep pravidla pro R8, která knihovnám chybí.
 *
 * Od AGP 9 (Expo SDK 58 / React Native 0.88) R8 u pravidla `-keep class X`
 * bez složených závorek zachová jen třídu, ne její výchozí konstruktor. Starší
 * knihovny na to spoléhaly a instanci si vytvářejí reflexí:
 *
 * - room-runtime 2.6.1 má jen `-keep class * extends RoomDatabase`. WorkManager
 *   (závislost expo-background-task) si při startu procesu staví
 *   `WorkDatabase_Impl` přes bezparametrický konstruktor – bez něj aplikace
 *   spadne dřív, než se cokoli vykreslí:
 *   „Unable to get provider androidx.startup.InitializationProvider …
 *   NoSuchMethodException: androidx.work.impl.WorkDatabase_Impl.<init> []“.
 *   Takhle vyšla verze 1.2.0 (8) do Google Play.
 * - Glide (expo-image) hledá `GeneratedAppGlideModuleImpl(Context)` a
 *   VersionedParcelable (media session přehrávače) výchozí konstruktor stejným
 *   způsobem a mají pravidlo stejného tvaru.
 *
 * Projeví se to jen v release buildu (debug R8 nepouští). `android/` je
 * generovaný, proto pravidla doplňuje plugin při `expo prebuild`.
 */

const MARKER = '# libriter: výchozí konstruktory pro R8 (AGP 9)'

const RULES = `
${MARKER}
-keep class * extends androidx.room.RoomDatabase { void <init>(); }
-keep class com.bumptech.glide.GeneratedAppGlideModuleImpl { <init>(...); }
-keep class * implements androidx.versionedparcelable.VersionedParcelable { <init>(); }
`

module.exports = function withAndroidProguardRules(config) {
  return withDangerousMod(config, [
    'android',
    (cfg) => {
      const file = path.join(cfg.modRequest.platformProjectRoot, 'app', 'proguard-rules.pro')
      const current = fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : ''
      // prebuild bez --clean pouští pluginy znovu nad už upraveným souborem
      if (!current.includes(MARKER)) fs.writeFileSync(file, current + RULES)
      return cfg
    },
  ])
}
