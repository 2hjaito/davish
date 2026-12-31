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
  tmux: 'Giữ tab trong tmux',
  tmuxHint:
    'Mỗi tab mở trong một phiên tmux trên server (davish-1, davish-2…) nếu server có tmux, nên rớt mạng thì việc đang chạy vẫn còn; mở lại tab là vào lại phiên đó.',
  keys: 'Phím phụ',
  keysHint:
    'Hàng phím trên bàn phím, theo thứ tự viết: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste (dán), a+ và a- (cỡ chữ), hoặc chữ bất kỳ để gõ. Chạm ctrl hay alt để áp cho phím kế tiếp; chạm hai lần để giữ.',
  shareStatus: 'Chia sẻ trạng thái',
  alertLocked: 'Có máy chủ cần xem. Mở Davish để biết chi tiết.',
  guard: 'Hỏi vân tay hoặc khuôn mặt trước hành động phá hủy',
  guardHint:
    'Dừng, xóa hay ghi đè thứ gì trên server sẽ hỏi trước, để điện thoại bị bỏ quên khi đang mở khóa không làm được chỉ với một chạm. Máy chưa cài vân tay hay khuôn mặt thì không hỏi.',
  scanTitle: 'Quét từ máy tính',
  keyxReceive: 'Nhận từ máy tính',
  keyxReceiveTitle: 'Nhận khóa từ máy tính',
  keyxShowDigits: (computer: string) => `Gõ các số này trên “${computer}”:`,
  keyxWaiting: 'Đang chờ máy tính…',
  keyxRelay:
    'Khóa được mã hóa riêng cho điện thoại này; davish.app chỉ chuyển giúp, không đọc được.',
  keyxReceived: (name: string) => `Đã nhận “${name}”. Mở khóa đó để dùng cho server.`,
  keyxScanHint:
    'Trên máy tính, mở Khóa SSH, chọn một khóa rồi chọn Gửi sang điện thoại, sau đó đưa camera vào mã.',
  keyxNotKeyCode:
    'Đây không phải mã gửi khóa. Trên máy tính, mở Khóa SSH, chọn một khóa rồi chọn Gửi sang điện thoại.',
  keyxExpired: 'Mã đã hết hạn trước khi khóa tới. Tạo mã mới trên máy tính.',
  keyxEnded: 'Máy tính đã dừng việc gửi; chưa nhận được khóa.',
  keyxSend: 'Gửi sang máy tính',
  keyxSendTitle: (name: string) => `Gửi “${name}” sang máy tính`,
  keyxSendScanHint:
    'Trên máy tính, mở Khóa SSH, chọn Trên máy này rồi Nhận từ điện thoại, sau đó đưa camera vào mã.',
  keyxNotSendCode:
    'Đây không phải mã để gửi khóa. Trên máy tính, mở Khóa SSH rồi chọn Nhận từ điện thoại.',
  keyxTypeDigits: (computer: string) => `Gõ sáu số “${computer}” đang hiện:`,
  keyxDigitsLabel: 'Số trên máy tính',
  keyxWrongDigits: 'Số không khớp. Xem lại và gõ lại.',
  keyxSendKey: 'Gửi khóa',
  keyxSendRelay:
    'Không gì rời khỏi điện thoại cho tới khi số khớp. Khóa được niêm phong chỉ cho máy tính đó; davish.app chuyển tiếp nhưng không đọc được.',
  keyxSent: (computer: string) => `Khóa đang được gửi tới “${computer}”.`,
  keyxSendExpired: 'Mã đã hết hạn trước khi khóa được gửi. Tạo mã mới trên máy tính.',
  keyxSendTooMany: 'Gõ sai quá nhiều lần nên việc gửi đã dừng. Chưa gửi gì.',
  keyxSendEnded: 'Máy tính đã dừng việc nhận. Khóa chưa được gửi.',
  guide: 'Hướng dẫn kết nối từ điện thoại',
  scanHint: 'Trên máy tính, mở All servers, chọn Gửi sang điện thoại, rồi đưa camera vào mã.',
  scanNoCamera:
    'Davish không dùng được camera. Hãy cho phép trong cài đặt của điện thoại rồi thử lại.',
  scanAdded: (n: number) =>
    `Đã thêm ${n} máy chủ. Đăng nhập bằng khóa tạo hoặc nhập trong SSH keys, hoặc bằng mật khẩu.`,
  scanNothing: 'Không có gì mới: các máy chủ này đã có sẵn.',
  watch: 'Theo dõi khi chạy nền',
  watchHint:
    'Davish giữ kết nối và đọc máy chủ mỗi 30 giây khi nằm sau app khác, để cảnh báo tới bạn thành thông báo. Android sẽ hiện là nó đang chạy; tốn pin và dữ liệu hơn.',
  sharedFiles: (n: number) => `${n} file từ app khác. Đi tới thư mục cần lưu rồi bấm:`,
  uploadHere: 'Tải lên đây',
  noNetwork: 'Không có mạng',
  notConnected: 'Chưa kết nối',
  lastReadings: (when: string) => `Số liệu lần cuối, ${when}`,
  dock: 'Dock',
  dockHint: 'Bốn app ở cuối màn hình chính. App bỏ khỏi Dock sẽ nằm ở lưới app phía trên.',
  dockSlot: (n: number) => `Vị trí ${n}`,
  allApps: 'Tất cả app',
  done: 'Xong',
  removeFromHome: (app: string) => `Bỏ ${app} khỏi màn hình chính`,
  running: 'Đang mở',
  widgetsIntro: 'Chọn widget hiện ở màn hình chính, tối đa bốn cái.',
  widgetOn: 'Thêm vào màn hình chính',
  widgetOff: 'Bỏ khỏi màn hình chính',
  widgetsFull: 'Màn hình chính đã đủ bốn widget: bỏ một cái để thêm cái khác.',
  page: (n: number, total: number) => `Trang ${n}/${total}`,
  keyOnPhone: 'Khóa trên điện thoại này',
  noKeyOnPhone: 'Chưa có khóa nào trên điện thoại: nhập file khóa hoặc dán khóa.',
  pasteKey: 'Dán khóa',
  pasteKeyHint:
    'Nội dung khóa riêng, ví dụ chép từ trình quản lý mật khẩu. Khóa chỉ lưu trên điện thoại này.',
  saveKey: 'Lưu khóa',
  noAgent:
    'Điện thoại không có agent SSH hay ~/.ssh nên chế độ “tự động” không chạy được ở đây. Chọn một khóa trên điện thoại hoặc mật khẩu.',
  tabs: 'Các tab',
  showTabs: (n: number) => `Các tab: ${n} tab`,
} as const
