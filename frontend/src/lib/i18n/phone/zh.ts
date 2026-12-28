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
  tmux: '在 tmux 中保留标签页',
  tmuxHint:
    '服务器装有 tmux 时，每个标签页都在其上的 tmux 会话中打开（davish-1、davish-2…），断线后工作仍在运行；再次打开标签页即可重新接入。',
  keys: '附加键',
  keysHint:
    '键盘上方的一排键，按书写顺序：esc、tab、ctrl、alt、← ↑ ↓ →、home、end、pgup、pgdn、paste（粘贴）、a+ 和 a-（字号），或任意要输入的文字。点一下 ctrl 或 alt 作用于下一个键；连点两下保持开启。',
  shareStatus: '分享状态',
  alertLocked: '有服务器需要查看。打开 Davish 了解详情。',
  guard: '执行破坏性操作前验证指纹或面容',
  guardHint:
    '在服务器上停止、删除或覆盖内容前先验证，这样手机在解锁状态下被他人拿到也无法一点即执行。未设置指纹或面容的手机不会询问。',
  scanTitle: '从电脑扫描',
  keyxReceive: '从电脑接收',
  keyxReceiveTitle: '从电脑接收密钥',
  keyxShowDigits: (computer: string) => `在“${computer}”上输入这些数字：`,
  keyxWaiting: '正在等待电脑…',
  keyxRelay: '密钥只为这台手机加密；davish.app 只负责转交，无法读取。',
  keyxReceived: (name: string) => `已收到“${name}”。打开它以用于服务器。`,
  keyxScanHint: '请在电脑上打开 SSH 密钥，选择一个密钥并选“发送到手机”，然后将相机对准代码。',
  keyxNotKeyCode: '这不是密钥代码。请在电脑上打开 SSH 密钥，选择一个密钥，然后选“发送到手机”。',
  keyxExpired: '密钥到达之前代码已过期。请在电脑上生成新代码。',
  keyxEnded: '电脑结束了传输；没有收到密钥。',
  guide: '如何从手机连接',
  scanHint: '在电脑上打开“所有服务器”，选择“发送到手机”，然后将相机对准二维码。',
  scanNoCamera: 'Davish 无法使用相机。请在手机设置中允许后重试。',
  scanAdded: (n: number) =>
    `已添加 ${n} 台服务器。请使用在 SSH 密钥中创建或导入的密钥登录，或使用密码。`,
  scanNothing: '没有新内容：这些服务器已存在。',
  watch: '在后台监视',
  watchHint:
    'Davish 在其他应用之后时仍保持连接并每 30 秒读取一次服务器，以便警报以通知形式送达。Android 会显示它正在运行；这会消耗更多电量和流量。',
  sharedFiles: (n: number) => `来自其他应用的 ${n} 个文件。进入目标文件夹后：`,
  uploadHere: '上传到这里',
  noNetwork: '没有网络',
  notConnected: '未连接',
  lastReadings: (when: string) => `最后读数，${when}`,
  dock: '程序坞',
  dockHint: '主屏幕底部的四个应用。移出程序坞的应用会放到上方的网格中。',
  dockSlot: (n: number) => `位置 ${n}`,
  allApps: '所有应用',
  done: '完成',
  removeFromHome: (app: string) => `从主屏幕移除 ${app}`,
  running: '已打开',
  widgetsIntro: '选择主屏幕上的小组件，最多四个。',
  widgetOn: '添加到主屏幕',
  widgetOff: '从主屏幕移除',
  widgetsFull: '主屏幕已有四个小组件：先移除一个再添加。',
  page: (n: number, total: number) => `第 ${n} 页，共 ${total} 页`,
  tabs: '标签页',
  showTabs: (n: number) => `标签页：${n} 个`,
} satisfies MobileMessages
