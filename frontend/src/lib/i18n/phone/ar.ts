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
    'صف المفاتيح فوق لوحة المفاتيح، بالترتيب: esc وtab وctrl وalt و← ↑ ↓ → وhome وend وpgup وpgdn وpaste (لصق) وa+ وa- (حجم الخط)، أو أي نص للكتابة. المس ctrl أو alt للمفتاح التالي، والمسه مرتين لإبقائه مفعّلًا.',
  shareStatus: 'مشاركة الحالة',
  alertLocked: 'هناك خادم يحتاج إلى نظرة. افتح Davish لترى ذلك.',
  guard: 'طلب البصمة أو الوجه قبل أي إجراء مُدمِّر',
  guardHint:
    'يُطلب ذلك قبل إيقاف شيء على الخادم أو حذفه أو الكتابة فوقه، حتى لا يفعله هاتف تُرك مفتوحًا بلمسة واحدة. لا يُطلب على هاتف لم تُضبط فيه بصمة أو وجه.',
  scanTitle: 'المسح من الحاسوب',
  keyxReceive: 'الاستلام من الحاسوب',
  keyxReceiveTitle: 'استلام مفتاح من حاسوب',
  keyxShowDigits: (computer: string) => `اكتب هذه الأرقام على «${computer}»:`,
  keyxWaiting: 'بانتظار الحاسوب…',
  keyxRelay: 'يصل المفتاح مشفرًا لهذا الهاتف وحده؛ ينقله davish.app دون أن يستطيع قراءته.',
  keyxReceived: (name: string) => `استُلم «${name}». افتحه لاستخدامه مع خادم.`,
  keyxScanHint:
    'على الحاسوب، افتح مفاتيح SSH واختر مفتاحًا ثم إرسال إلى الهاتف، ثم وجّه الكاميرا إلى الرمز.',
  keyxNotKeyCode:
    'هذا ليس رمز مفتاح. على الحاسوب، افتح مفاتيح SSH واختر مفتاحًا ثم إرسال إلى الهاتف.',
  keyxExpired: 'انتهت صلاحية الرمز قبل وصول المفتاح. أنشئ رمزًا جديدًا على الحاسوب.',
  keyxEnded: 'أنهى الحاسوب النقل؛ لم يصل أي مفتاح.',
  guide: 'كيفية الاتصال من الهاتف',
  scanHint: 'على الحاسوب، افتح كل الخوادم واختر إرسال إلى الهاتف، ثم وجّه الكاميرا إلى الرمز.',
  scanNoCamera: 'لا يستطيع Davish استخدام الكاميرا. اسمح بذلك في إعدادات الهاتف ثم حاول مجددًا.',
  scanAdded: (n: number) =>
    `أُضيفت خوادم عددها ${n}. سجّل الدخول بمفتاح أنشأته أو استوردته في مفاتيح SSH، أو بكلمة المرور.`,
  scanNothing: 'لا جديد: هذه الخوادم موجودة بالفعل.',
  watch: 'المراقبة في الخلفية',
  watchHint:
    'يبقي Davish اتصالاته ويقرأ الخوادم كل 30 ثانية وهو خلف تطبيقات أخرى، لتصلك التنبيهات كإشعارات. يُظهر Android أنه يعمل، ويستهلك بطارية وبيانات أكثر.',
  sharedFiles: (n: number) => `ملفات من تطبيق آخر عددها ${n}. انتقل إلى المجلد ثم:`,
  uploadHere: 'الرفع هنا',
  noNetwork: 'لا توجد شبكة',
  notConnected: 'غير متصل',
  lastReadings: (when: string) => `آخر القراءات، ${when}`,
  dock: 'Dock',
  dockHint:
    'التطبيقات الأربعة أسفل الشاشة الرئيسية. التطبيق الذي يُزال من Dock ينتقل إلى الشبكة أعلاه.',
  dockSlot: (n: number) => `الموضع ${n}`,
  allApps: 'كل التطبيقات',
  done: 'تم',
  removeFromHome: (app: string) => `إزالة ${app} من الشاشة الرئيسية`,
  running: 'المفتوحة',
  widgetsIntro: 'اختر الأدوات على الشاشة الرئيسية، أربع على الأكثر.',
  widgetOn: 'إضافة إلى الشاشة الرئيسية',
  widgetOff: 'إزالة من الشاشة الرئيسية',
  widgetsFull: 'على الشاشة الرئيسية أربع أدوات: أزل واحدة لإضافة أخرى.',
  page: (n: number, total: number) => `الصفحة ${n} من ${total}`,
  tabs: 'علامات التبويب',
  showTabs: (n: number) => `علامات التبويب: ${n}`,
} satisfies MobileMessages
