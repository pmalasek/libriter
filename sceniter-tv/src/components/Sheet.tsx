import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Animated, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native'
import { CheckIcon } from 'lucide-react-native'
import { useLayout } from '@/lib/device'
import { fonts, ph, pr } from '@/theme'
import { T } from './T'

/**
 * Spodní panel telefonu (bottom sheet): výběr řazení, žánru a podobné.
 * Vyjede zdola, zavře se ťuknutím vedle, tlačítkem Zpět i výběrem. Je
 * v Modalu, aby ležel i nad spodní lištou aplikace.
 *
 * Televize ho nepoužívá – tam je výběr panel uprostřed s uzavřeným fokusem.
 */
export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const { height, insets } = useLayout()
  const slide = useRef(new Animated.Value(0)).current
  const [closing, setClosing] = useState(false)

  useEffect(() => {
    Animated.timing(slide, { toValue: 1, duration: 220, useNativeDriver: true }).start()
  }, [slide])

  // Zavření s animací; výběr položky panel zavírá rovnou (rodič ho odmontuje).
  const dismiss = () => {
    if (closing) return
    setClosing(true)
    Animated.timing(slide, { toValue: 0, duration: 160, useNativeDriver: true }).start(() => onClose())
  }

  const translateY = slide.interpolate({ inputRange: [0, 1], outputRange: [height * 0.6, 0] })
  return (
    <Modal transparent visible animationType="none" statusBarTranslucent navigationBarTranslucent onRequestClose={dismiss}>
      <Animated.View style={[StyleSheet.absoluteFill, styles.scrim, { opacity: slide }]}>
        <Pressable style={StyleSheet.absoluteFill} onPress={dismiss} accessibilityRole="button" />
      </Animated.View>
      <Animated.View
        style={[styles.sheet, { maxHeight: height * 0.8, paddingBottom: insets.bottom + 8, transform: [{ translateY }] }]}
      >
        <View style={styles.grabber} />
        <T variant="section" style={styles.title}>
          {title}
        </T>
        <ScrollView bounces={false} showsVerticalScrollIndicator={false}>
          {children}
        </ScrollView>
      </Animated.View>
    </Modal>
  )
}

/** Řádek volby ve spodním panelu: celá šířka, zvolená má fajfku. */
export function SheetOption({ label, selected, onPress }: { label: string; selected?: boolean; onPress: () => void }) {
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      accessibilityState={{ selected }}
      style={({ pressed }) => [styles.option, selected && styles.optionSelected, pressed && styles.optionPressed]}
    >
      <T variant="bodyMedium" numberOfLines={1} style={[styles.optionLabel, selected && { color: ph.primary, fontFamily: fonts.bodyBold }]}>
        {label}
      </T>
      {selected ? <CheckIcon size={20} color={ph.primary} strokeWidth={2.4} /> : null}
    </Pressable>
  )
}

// Vzhled spodních panelů Libriteru: karta se zaoblením 4xl, volby jako
// zaoblené řádky, vybraná na zvýrazněném pozadí v barvě kovu.
const styles = StyleSheet.create({
  scrim: { backgroundColor: 'rgba(0,0,0,0.55)' },
  sheet: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: ph.card,
    borderTopLeftRadius: pr['4xl'],
    borderTopRightRadius: pr['4xl'],
    borderWidth: 1,
    borderBottomWidth: 0,
    borderColor: ph.border,
    paddingTop: 10,
    paddingHorizontal: 12,
  },
  grabber: { alignSelf: 'center', width: 36, height: 5, borderRadius: 3, backgroundColor: ph.border, marginBottom: 14 },
  title: { paddingHorizontal: 12, marginBottom: 10 },
  option: { flexDirection: 'row', alignItems: 'center', minHeight: 48, paddingHorizontal: 16, paddingVertical: 12, gap: 12, borderRadius: pr.xl },
  optionSelected: { backgroundColor: ph.accent },
  optionPressed: { backgroundColor: ph.muted },
  optionLabel: { flex: 1 },
})
