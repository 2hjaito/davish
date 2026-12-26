import type { Swaps } from '.'

// Tiếng Việt đã nói "máy này", hợp cả với điện thoại.
export default [['ngoài máy tính', 'ngoài điện thoại']] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Màn hình chính',
  servers: 'Máy chủ',
  openServers: 'Mở danh sách máy chủ',
  terminalKeys: 'Phím phụ của Terminal',
  switchServer: (name: string) => `Đổi máy chủ, đang ở ${name}`,
  fingerprint: 'Dùng vân tay',
  lockOnFingerprint: 'Mở khóa bằng vân tay hoặc mật khẩu khóa.',
  importKey: 'Nhập file khóa',
} as const
