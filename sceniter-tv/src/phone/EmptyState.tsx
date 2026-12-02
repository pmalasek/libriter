import type { ComponentType } from 'react'
import { StyleSheet, View } from 'react-native'
import { ClapperboardIcon, type LucideProps } from 'lucide-react-native'
import { ph, pr, sp } from '@/theme'
import { Muted, Title } from './ui'

/** Přerušovaný rám s ikonou – prázdný výpis jako `EmptyState` v Libriteru. */
export function EmptyState({
  icon: Icon = ClapperboardIcon,
  title,
  description,
}: {
  icon?: ComponentType<LucideProps>
  title: string
  description?: string
}) {
  return (
    <View style={styles.frame}>
      <View style={styles.icon}>
        <Icon color={ph.primary} size={24} strokeWidth={1.75} />
      </View>
      <Title size={16} style={{ textAlign: 'center' }}>
        {title}
      </Title>
      {description ? <Muted style={{ textAlign: 'center' }}>{description}</Muted> : null}
    </View>
  )
}

const styles = StyleSheet.create({
  frame: {
    borderWidth: 1,
    borderStyle: 'dashed',
    borderColor: ph.border,
    borderRadius: pr['2xl'],
    padding: sp.lg,
    alignItems: 'center',
    gap: sp.sm,
    marginVertical: sp.md,
  },
  icon: { width: 48, height: 48, borderRadius: 24, alignItems: 'center', justifyContent: 'center', backgroundColor: ph.accent },
})
