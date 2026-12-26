import type { MobileMessages, Swaps } from '.'

// Arabic mostly says هذا الجهاز (this device) already.
export default [
  ['هذا الحاسوب', 'هذا الجهاز'],
  ['الحاسوب', 'الجهاز'],
  ['حاسوب', 'جهاز'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'الشاشة الرئيسية',
  servers: 'الخوادم',
  openServers: 'فتح قائمة الخوادم',
  terminalKeys: 'مفاتيح الطرفية',
  switchServer: (name: string) => `تبديل الخادم، الحالي ${name}`,
  fingerprint: 'استخدام البصمة',
  lockOnFingerprint: 'افتح القفل ببصمتك أو بكلمة مرور القفل.',
  importKey: 'استيراد ملف مفتاح',
  tmux: 'إبقاء الألسنة في tmux',
  tmuxHint:
    'إذا كان tmux مثبتًا على الخادم، يُفتح كل لسان في جلسة tmux عليه (davish-1، davish-2…)، فيبقى العمل قيد التشغيل إذا انقطع الاتصال، وتعيدك إعادة فتح اللسان إليها.',
  keys: 'مفاتيح إضافية',
  keysHint:
    'صف المفاتيح فوق لوحة المفاتيح، بالترتيب: esc وtab وctrl وalt و← ↑ ↓ → وhome وend وpgup وpgdn، أو أي نص للكتابة. المس ctrl أو alt للمفتاح التالي، والمسه مرتين لإبقائه مفعّلًا.',
  shareStatus: 'مشاركة الحالة',
  alertLocked: 'هناك خادم يحتاج إلى نظرة. افتح Davish لترى ذلك.',
  guard: 'طلب البصمة أو الوجه قبل أي إجراء مُدمِّر',
  guardHint:
    'يُطلب ذلك قبل إيقاف شيء على الخادم أو حذفه أو الكتابة فوقه، حتى لا يفعله هاتف تُرك مفتوحًا بلمسة واحدة. لا يُطلب على هاتف لم تُضبط فيه بصمة أو وجه.',
} satisfies MobileMessages
