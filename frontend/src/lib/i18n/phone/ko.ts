import type { MobileMessages, Swaps } from '.'

export default [
  ['이 컴퓨터', '이 휴대폰'],
  ['다른 컴퓨터', '다른 기기'],
  ['컴퓨터', '기기'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: '홈 화면',
  servers: '서버',
  openServers: '서버 목록 열기',
  terminalKeys: '터미널 보조 키',
  switchServer: (name: string) => `서버 전환, 현재 ${name}`,
  fingerprint: '지문 사용',
  lockOnFingerprint: '지문이나 잠금 암호로 잠금을 해제합니다.',
  importKey: '키 파일 가져오기',
  tmux: '탭을 tmux에 유지',
  tmuxHint:
    '서버에 tmux가 있으면 각 탭이 그 서버의 tmux 세션(davish-1, davish-2…)에서 열립니다. 연결이 끊겨도 작업은 계속 실행되고, 탭을 다시 열면 그 세션으로 돌아갑니다.',
  keys: '보조 키',
  keysHint:
    '키보드 위의 키 줄, 적은 순서대로: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste(붙여넣기), a+와 a-(글자 크기) 또는 입력할 아무 텍스트. ctrl이나 alt를 한 번 누르면 다음 키에 적용되고, 두 번 누르면 계속 켜집니다.',
  shareStatus: '상태 공유',
  alertLocked: '확인이 필요한 서버가 있습니다. Davish를 열어 확인하세요.',
  guard: '파괴적인 작업 전에 지문이나 얼굴 확인',
  guardHint:
    '서버에서 중지, 삭제, 덮어쓰기를 하기 전에 먼저 확인하여, 잠금 해제된 채 놓인 휴대폰으로 한 번에 실행할 수 없게 합니다. 지문이나 얼굴이 설정되지 않은 휴대폰은 묻지 않습니다.',
  scanTitle: '컴퓨터에서 스캔',
  keyxReceive: '컴퓨터에서 받기',
  keyxReceiveTitle: '컴퓨터에서 키 받기',
  keyxShowDigits: (computer: string) => `“${computer}”에 이 숫자를 입력하세요:`,
  keyxWaiting: '컴퓨터를 기다리는 중…',
  keyxRelay:
    '키는 이 휴대폰만 열 수 있게 암호화되어 옵니다. davish.app은 전달만 하고 읽을 수 없습니다.',
  keyxReceived: (name: string) => `“${name}” 키를 받았습니다. 열어서 서버에 사용하세요.`,
  keyxScanHint:
    '컴퓨터에서 SSH 키를 열고 키를 고른 뒤 휴대폰으로 보내기를 선택한 다음, 카메라를 코드에 맞추세요.',
  keyxNotKeyCode:
    '키 코드가 아닙니다. 컴퓨터에서 SSH 키를 열고 키를 고른 뒤 휴대폰으로 보내기를 선택하세요.',
  keyxExpired: '키가 오기 전에 코드가 만료되었습니다. 컴퓨터에서 새 코드를 만드세요.',
  keyxEnded: '컴퓨터가 전송을 끝냈습니다. 키를 받지 못했습니다.',
  keyxSend: '컴퓨터로 보내기',
  keyxSendTitle: (name: string) => `“${name}”을(를) 컴퓨터로 보내기`,
  keyxSendScanHint:
    '컴퓨터에서 SSH 키를 열고 이 컴퓨터를 고른 뒤 휴대폰에서 받기를 선택한 다음, 카메라를 코드에 맞추세요.',
  keyxNotSendCode:
    '키를 보낼 코드가 아닙니다. 컴퓨터에서 SSH 키를 열고 휴대폰에서 받기를 선택하세요.',
  keyxTypeDigits: (computer: string) => `“${computer}”에 표시된 여섯 자리 숫자를 입력하세요:`,
  keyxDigitsLabel: '컴퓨터에 표시된 숫자',
  keyxWrongDigits: '숫자가 맞지 않습니다. 확인하고 다시 입력하세요.',
  keyxSendKey: '키 보내기',
  keyxSendRelay:
    '숫자가 맞기 전에는 아무것도 이 휴대폰을 떠나지 않습니다. 키는 그 컴퓨터만 열 수 있게 봉인되어 가며, davish.app은 전달만 할 뿐 읽을 수 없습니다.',
  keyxSent: (computer: string) => `키를 “${computer}”(으)로 보내는 중입니다.`,
  keyxSendExpired: '키를 보내기 전에 코드가 만료되었습니다. 컴퓨터에서 새 코드를 만드세요.',
  keyxSendTooMany: '숫자를 너무 많이 틀려서 전송이 끝났습니다. 아무것도 보내지 않았습니다.',
  keyxSendEnded: '컴퓨터가 전송을 끝냈습니다. 키를 보내지 않았습니다.',
  guide: '휴대폰에서 연결하는 방법',
  scanHint: '컴퓨터에서 모든 서버를 열고 휴대폰으로 보내기를 선택한 다음 카메라를 코드에 맞추세요.',
  scanNoCamera: 'Davish가 카메라를 사용할 수 없습니다. 휴대폰 설정에서 허용한 뒤 다시 시도하세요.',
  scanAdded: (n: number) =>
    `서버 ${n}개를 추가했습니다. SSH 키에서 만들거나 가져온 키 또는 비밀번호로 로그인하세요.`,
  scanNothing: '새로운 항목이 없습니다. 이 서버들은 이미 있습니다.',
  watch: '백그라운드에서 감시',
  watchHint:
    'Davish가 다른 앱 뒤에 있을 때도 연결을 유지하고 30초마다 서버를 읽어 경고를 알림으로 보내 줍니다. Android에 실행 중이라고 표시되며, 배터리와 데이터를 더 사용합니다.',
  sharedFiles: (n: number) => `다른 앱에서 온 파일 ${n}개. 폴더로 이동한 뒤:`,
  uploadHere: '여기에 업로드',
  noNetwork: '네트워크 없음',
  notConnected: '연결되지 않음',
  lastReadings: (when: string) => `마지막 수치, ${when}`,
  dock: 'Dock',
  dockHint: '홈 화면 아래쪽의 앱 네 개. Dock에서 뺀 앱은 위쪽 격자로 갑니다.',
  dockSlot: (n: number) => `${n}번 자리`,
  allApps: '모든 앱',
  done: '완료',
  removeFromHome: (app: string) => `홈 화면에서 ${app} 제거`,
  running: '열린 앱',
  widgetsIntro: '홈 화면에 표시할 위젯을 최대 네 개까지 고르세요.',
  widgetOn: '홈 화면에 추가',
  widgetOff: '홈 화면에서 제거',
  widgetsFull: '홈 화면에 위젯이 네 개 있습니다. 하나를 제거한 뒤 추가하세요.',
  page: (n: number, total: number) => `${total}페이지 중 ${n}페이지`,
  keyOnPhone: '이 휴대폰의 키',
  noKeyOnPhone: '이 휴대폰에 아직 키가 없습니다. 키 파일을 가져오거나 붙여 넣으세요.',
  pasteKey: '키 붙여 넣기',
  pasteKeyHint: '개인 키의 텍스트(예: 비밀번호 관리자에서 복사). 이 휴대폰에만 저장됩니다.',
  saveKey: '키 저장',
  noAgent:
    '휴대폰에는 SSH 에이전트나 ~/.ssh가 없어 “자동”을 쓸 수 없습니다. 이 휴대폰의 키나 비밀번호를 선택하세요.',
  tabs: '탭',
  showTabs: (n: number) => `탭: ${n}개`,
} satisfies MobileMessages
