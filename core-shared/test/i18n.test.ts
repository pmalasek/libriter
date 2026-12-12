import assert from 'node:assert/strict'
import test from 'node:test'

import { i18n, registerTranslationLoaders } from '../src/i18n'

test('lazy i18n načte češtinu dynamicky a sloučí produktové přepisy', async () => {
  // Výchozí angličtina je k dispozici hned synchronně.
  assert.equal(i18n.language, 'en')
  assert.ok(i18n.hasResourceBundle('en', 'translation'))
  assert.equal(i18n.hasResourceBundle('cs', 'translation'), false)

  registerTranslationLoaders(
    { testOverride: { label: 'EN product' } },
    {
      cs: async () => ({ default: { testOverride: { label: 'CS produkt' } } }),
      fr: async () => ({ default: { testOverride: { label: 'FR produit' } } }),
      de: async () => ({ default: { testOverride: { label: 'DE Produkt' } } }),
      es: async () => ({ default: { testOverride: { label: 'ES producto' } } }),
    },
  )

  assert.equal(i18n.t('testOverride.label' as never), 'EN product')

  await i18n.changeLanguage('cs')
  assert.equal(i18n.language, 'cs')
  assert.ok(i18n.hasResourceBundle('cs', 'translation'))
  // Existují jak klíče jádra, tak sloučené klíče produktu.
  assert.notEqual(i18n.t('common.save' as never), 'common.save')
  assert.equal(i18n.t('testOverride.label' as never), 'CS produkt')
})
