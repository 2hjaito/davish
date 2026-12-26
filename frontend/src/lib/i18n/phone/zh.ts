import type { MobileMessages, Swaps } from '.'

export default [
  ['这台电脑', '这台手机'],
  ['电脑', '设备'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: '主屏幕',
  servers: '服务器',
  openServers: '打开服务器列表',
  terminalKeys: '终端附加键',
  switchServer: (name: string) => `切换服务器，当前为 ${name}`,
  fingerprint: '使用指纹',
  lockOnFingerprint: '用指纹或锁定密码解锁。',
  importKey: '导入密钥文件',
} satisfies MobileMessages
