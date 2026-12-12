// Přehled úplnosti překladů Libriteru (a jádra) proti angličtině.
//
//   npm run i18n:check -w libriter-shared            souhrn
//   npm run i18n:check -w libriter-shared -- --list  i s klíči navíc

import { checkCatalogs } from 'core-shared'
import { coreCatalogs } from 'core-shared/catalogs'
import { libriterCatalogs } from '../src/i18n/catalogs'

const list = process.argv.includes('--list')
const ok = [checkCatalogs('jádro', coreCatalogs, { list }), checkCatalogs('libriter', libriterCatalogs, { list })]
if (ok.includes(false)) process.exitCode = 1
