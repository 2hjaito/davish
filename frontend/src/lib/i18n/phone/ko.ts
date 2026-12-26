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
} satisfies MobileMessages
