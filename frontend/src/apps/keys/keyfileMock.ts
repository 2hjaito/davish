// Sealed key files in the plain browser preview (no Go): a sample code,
// a sample file and a key that opens with that code. Loaded only when
// there is no runtime.
import type { KeyfileInfo, KeyfileOpened, KeyfileSaved } from '../../lib/api/keyfile'

const CODE = ['canopy', 'lettuce', 'harbor', 'ripple', 'snowcap', 'tavern']
const FP = 'SHA256:3v0Jx1o2pJb7Qh0n9mV8cYwq3Lr6Gd4sKf2aTe5uZ1I'

export function save(name: string): KeyfileSaved {
  return { path: `~/Downloads/${name}.davishkey`, code: CODE, fingerprint: FP }
}

export function pick(): KeyfileInfo {
  return { data: '{}', file: 'id_phone.davishkey', fingerprint: FP, problem: '' }
}

let left = 5
export function open(code: string): KeyfileOpened {
  const words = code
    .toLowerCase()
    .split(/[\s,;.]+/)
    .filter(Boolean)
  if (words.length !== 6) return { key: null, problem: 'length', left: 0, word: '' }
  if (words.join(' ') !== CODE.join(' ')) {
    left--
    return { key: null, problem: left > 0 ? 'wrong-code' : 'too-many', left, word: '' }
  }
  return {
    key: {
      name: 'id_phone',
      path: '~/.ssh/id_phone',
      type: 'ssh-ed25519',
      fingerprint: FP,
      comment: 'phone',
      public: 'ssh-ed25519 AAAA… phone',
      encrypted: false,
    },
    problem: '',
    left,
    word: '',
  }
}
