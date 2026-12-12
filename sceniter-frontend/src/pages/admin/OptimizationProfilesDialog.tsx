import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { OptimizeGoal, OptimizeProfile, OptimizeProfiles } from 'sceniter-shared'
import { Button } from 'core-web/src/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from 'core-web/src/components/ui/dialog'
import { Input } from 'core-web/src/components/ui/input'
import { Label } from 'core-web/src/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from 'core-web/src/components/ui/select'
import { useAdminLibraries, useOptimizationProfiles, useSaveOptimizationProfile } from '@/api/hooks'

type Kind = 'movie' | 'episode'
const GLOBAL = 'global'
const GOALS: OptimizeGoal[] = ['both', 'compatibility', 'space']
const PRESETS = ['veryfast', 'faster', 'fast', 'medium', 'slow', 'slower']

/** Profil platný pro rozsah: přepis knihovny → celkový přepis → výchozí. */
function effective(data: OptimizeProfiles, kind: Kind, scope: string): { profile: OptimizeProfile; own: boolean } {
  const own = data.overrides.find(
    (o) => o.kind === kind && !o.show_id && (scope === GLOBAL ? !o.library_id : o.library_id === scope),
  )
  if (own) return { profile: own.profile, own: true }
  const global = data.overrides.find((o) => o.kind === kind && !o.show_id && !o.library_id)
  return { profile: global?.profile ?? data.defaults[kind], own: false }
}

/**
 * Úprava cílového profilu převodu (rozměry, kvalita, stereo) pro filmy a díly,
 * celkově nebo pro jednu knihovnu. Změna profilu sama nic nepřevede.
 */
export function OptimizationProfilesDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation()
  const profiles = useOptimizationProfiles()
  const libraries = useAdminLibraries()
  const [kind, setKind] = useState<Kind>('movie')
  const [scope, setScope] = useState(GLOBAL)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('video.admin.optimization.profiles.title')}</DialogTitle>
          <DialogDescription>{t('video.admin.optimization.profiles.intro')}</DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-2 gap-3">
          <div className="grid gap-2">
            <Label>{t('video.admin.optimization.filters.kind')}</Label>
            <Select value={kind} onValueChange={(v) => setKind(v as Kind)}>
              <SelectTrigger aria-label={t('video.admin.optimization.filters.kind')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="movie">{t('video.admin.optimization.kinds.movie')}</SelectItem>
                <SelectItem value="episode">{t('video.admin.optimization.kinds.episode')}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-2">
            <Label>{t('video.admin.optimization.profiles.scope')}</Label>
            <Select value={scope} onValueChange={setScope}>
              <SelectTrigger aria-label={t('video.admin.optimization.profiles.scope')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={GLOBAL}>{t('video.admin.optimization.profiles.global')}</SelectItem>
                {(libraries.data ?? []).map((l) => (
                  <SelectItem key={l.id} value={l.id}>
                    {l.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
        {profiles.data ? (
          <ProfileForm
            key={`${kind}:${scope}:${JSON.stringify(effective(profiles.data, kind, scope))}`}
            kind={kind}
            scope={scope}
            initial={effective(profiles.data, kind, scope)}
            onDone={() => onOpenChange(false)}
          />
        ) : profiles.error ? (
          <p className="text-sm text-destructive">{profiles.error.message}</p>
        ) : (
          <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
        )}
      </DialogContent>
    </Dialog>
  )
}

function ProfileForm({
  kind,
  scope,
  initial,
  onDone,
}: {
  kind: Kind
  scope: string
  initial: { profile: OptimizeProfile; own: boolean }
  onDone: () => void
}) {
  const { t } = useTranslation()
  const save = useSaveOptimizationProfile()
  const [p, setP] = useState(initial.profile)
  const num = (key: 'max_width' | 'max_height' | 'crf' | 'stereo_bitrate') => ({
    type: 'number',
    value: String(p[key]),
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => setP({ ...p, [key]: Number(e.target.value) }),
  })

  const send = (profile: OptimizeProfile | null) =>
    save.mutate(
      { kind, library_id: scope === GLOBAL ? undefined : scope, profile },
      {
        onSuccess: () => {
          toast.success(t(profile ? 'video.admin.optimization.profiles.saved' : 'video.admin.optimization.profiles.reset'))
          onDone()
        },
        onError: (err) => toast.error(err.message),
      },
    )

  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        send(p)
      }}
    >
      <div className="grid grid-cols-2 gap-3">
        <div className="col-span-2 grid gap-2">
          <Label>{t('video.admin.optimization.goal')}</Label>
          <Select value={p.goal} onValueChange={(v) => setP({ ...p, goal: v as OptimizeGoal })}>
            <SelectTrigger aria-label={t('video.admin.optimization.goal')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {GOALS.map((g) => (
                <SelectItem key={g} value={g}>
                  {t(`video.admin.optimization.goals.${g}`)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="opt-width">{t('video.admin.optimization.profiles.maxWidth')}</Label>
          <Input id="opt-width" min={160} max={3840} step={2} {...num('max_width')} />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="opt-height">{t('video.admin.optimization.profiles.maxHeight')}</Label>
          <Input id="opt-height" min={120} max={2160} step={2} {...num('max_height')} />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="opt-crf">{t('video.admin.optimization.profiles.crf')}</Label>
          <Input id="opt-crf" min={14} max={32} {...num('crf')} />
        </div>
        <div className="grid gap-2">
          <Label>{t('video.admin.optimization.profiles.preset')}</Label>
          <Select value={p.preset} onValueChange={(v) => setP({ ...p, preset: v })}>
            <SelectTrigger aria-label={t('video.admin.optimization.profiles.preset')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {(PRESETS.includes(p.preset) ? PRESETS : [...PRESETS, p.preset]).map((v) => (
                <SelectItem key={v} value={v}>
                  {v}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="opt-stereo">{t('video.admin.optimization.profiles.stereoBitrate')}</Label>
          <Input id="opt-stereo" min={64} max={320} step={16} {...num('stereo_bitrate')} />
        </div>
      </div>
      <p className="text-xs text-muted-foreground">
        {initial.own ? t('video.admin.optimization.profiles.ownHint') : t('video.admin.optimization.profiles.inheritedHint')}
      </p>
      <DialogFooter>
        {initial.own ? (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={() => send(null)}>
            {t('video.admin.optimization.profiles.resetButton')}
          </Button>
        ) : null}
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? t('common.saving') : t('common.save')}
        </Button>
      </DialogFooter>
    </form>
  )
}
