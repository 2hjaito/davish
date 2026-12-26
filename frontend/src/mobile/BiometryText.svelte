<script lang="ts">
  import { biometryKind } from '../lib/api/mobile/system'
  import { t } from '../lib/i18n'
  import { type BiometryKind, biometryWords } from './biometry'

  // The phone's biometric unlock in words: fingerprint on Android, Face ID
  // or Touch ID on an iPhone. Only the phone build loads it (LockScreen,
  // Settings → Account).
  let { part }: { part: 'button' | 'hint' } = $props()

  let kind = $state<BiometryKind>('fingerprint')
  void biometryKind().then((k) => (kind = k))
</script>

{biometryWords(kind, t)[part]}
