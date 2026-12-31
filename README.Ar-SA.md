<div dir="rtl">

<div align="center">

<img src="assets/social-preview.png" alt="Davish، سطح مكتب لخوادم Linux" width="100%">

# Davish

**سطح مكتب لخوادم Linux.**<br>
أدر الطرفية والملفات والخدمات وDocker والسجلات ومهام Cron وNginx والمنافذ والمتصفح والأقراص وأمان تسجيل الدخول ومفاتيح SSH والحزم وGit، كلّها من واجهة واحدة عبر SSH.<br>
لا تحتاج إلى تثبيت شيء على الخادم.

[![النجوم](https://img.shields.io/github/stars/2hjaito/davish?color=f6cf8f)](https://github.com/2hjaito/davish/stargazers)
[![التنزيلات](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2F2hjaito%2Fdavish%2Fstats%2Fdownloads.json)](https://github.com/2hjaito/davish/releases)
[![الإصدار](https://img.shields.io/github/v/release/2hjaito/davish?color=0a64d8)](https://github.com/2hjaito/davish/releases/latest)
[![الاختبارات الآلية](https://github.com/2hjaito/davish/actions/workflows/ci.yml/badge.svg)](https://github.com/2hjaito/davish/actions/workflows/ci.yml)
![الأنظمة](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-6b7180)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)
[![Discord](https://profilyze.vercel.app/api/badge/social?platform=discord&value=Join+The+Code+Well&theme=outline)](https://discord.com/invite/eG5txdWaqr)

**العربية** · [English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · **[davish.app](https://davish.app)**

<p align="center">
  <img src="assets/demo.webp" alt="عرض Davish: التنقل بين الخوادم، وحلقة الإجراءات في Files، وصورة وفيديو في العارض، وموجّه الطرفية مع فرع git، وسجل Git، وتصدير جدول قاعدة بيانات إلى الخادم وفتحه في المحرر، وموقع على الخادم في المتصفح، وDocker، وأدوات سطح المكتب، كل ذلك عبر SSH" width="800">
</p>

<p align="center">
  <img src="assets/mobile.jpg" alt="تطبيق الهاتف: الشاشة الرئيسية لخادم مع الأدوات وشريط التطبيقات، والطرفية داخل tmux مع صف مفاتيح إضافية، وخدمة متعطلة مع سجلها، والملفات" width="800">
  <br><sub>Davish على Android وiOS: [التثبيت](#التثبيت).</sub>
</p>

</div>

## لماذا Davish؟

- **اتصل مباشرة عند فتحه.** يستخدم Davish مفتاح SSH للاتصال بآخر خادم استخدمته ويفتح مساحة عمله مباشرة. لا يضيف خدمة تستمع على منفذ جديد في الخادم.
- **يعمل دون وكيل على الخادم.** يحتاج Davish إلى `sshd` وSFTP فقط. تُنفّذ العمليات من جهازك عبر SSH.
- **راجع كل أمر قبل تأكيده.** يعرض Davish الأمر الفعلي قبل إيقاف خدمة أو حذف ملف أو إعادة تشغيل حاوية أو استبدال جدول `crontab`. يجمع سجل الأوامر ما نفّذه Davish نيابة عنك، ويمكنك تصدير التغييرات إلى سكربت طرفية يمكنك مراجعته وتشغيله مجددًا.
- **تُحفظ بيانات الاعتماد في سلسلة مفاتيح النظام.** تشمل كلمات المرور وعبارات مرور المفاتيح. عند الحاجة إلى صلاحيات الجذر، يطلب Davish كلمة مرور `sudo` مرة واحدة لكل جلسة ويحتفظ بها في الذاكرة فقط، ويمرّرها عبر `stdin`. تُمسح بعد 15 دقيقة من عدم استخدامها افتراضيًا، ويمكنك تنفيذ الأمر بنفسك في الطرفية.
- **يقفل التطبيق عند غيابك.** يدعم كلمة مرور خاصة بالقفل وTouch ID على macOS. يُقفل عند استيقاظ الجهاز أو بعد فترة خمول أو بالاختصار `⌘L`. تستمر الجلسات أثناء القفل، وتنتظر العمليات الجديدة على الخادم حتى تفتحه.
- **أدر عدة خوادم من سطح مكتب واحد.** لكل خادم مساحة عمل تتذكّر نوافذها، ويمكنك التنقل بينها باختصارات `⌘1` إلى `⌘9`. انسخ الملفات بين الخوادم بالسحب، واستخدم الوسوم مثل `prod` و`staging` والمجموعات لتمييز البيئات وترتيب الخوادم.
- **حدّث التطبيق من داخله.** يعرض الإصدار الجديد التغييرات وخيارات التحديث والتأجيل والتخطّي. ينزّل Davish التحديث ويتحقّق من توقيعه قبل إعادة التشغيل.
- **اختر لغة الواجهة.** يتبع التطبيق لغة نظامك عند أول تشغيل. تتوفر العربية والإنجليزية والفيتنامية والصينية المبسّطة والإسبانية والألمانية والكورية والفرنسية والروسية. يمكنك اختيار **العربية** من **الإعدادات ← عام ← اللغة**، وتُعرض الواجهة من اليمين إلى اليسار.
- **استورد إعدادات اتصالك الموجودة.** يستطيع Davish قراءة `~/.ssh/config` أو جرد Ansible، بما في ذلك المفاتيح و`ProxyJump` و`ProxyCommand`. ويمكن استيراد مجموعة Ansible كاملة. عند الاتصال عبر خادم وسيط، يتحقّق Davish من مفتاح المضيف في كل مرحلة ويعيد الاتصال عبر المسار كاملًا عند الحاجة.

## الميزات

**على الخادم**

- [الطرفية](FEATURES.md#terminal) تدعم علامات التبويب القابلة للسحب لإعادة ترتيبها، وصدفات هذا الجهاز، والعرض بمعالج الرسومات وأنظمة الألوان وموجّه Powerline اختياريًا.
- [الأوامر المحفوظة](FEATURES.md#saved-commands) تتيح إدخال أوامرك المتكررة في الطرفية بنقرة واحدة، أو اكتب `;` في سطر الأوامر لاختيار أحدها.
- [سجل الأوامر](FEATURES.md#command-log) يعرض أوامر Davish ويصدّر التغييرات كسكربت يمكن تشغيله مرة أخرى عبر SSH.
- [الملفات](FEATURES.md#files) تدعم SFTP والسحب والإفلات والنسخ بين الخوادم والبحث في الأسماء والمحتويات. اضغط مطولًا على ملف لإظهار قائمة إجراءاته، مع لوحة تفاصيل ومعاينة وأحجام المجلدات وتشغيل السكربتات في الطرفية.
- [SFTP فقط](FEATURES.md#sftp-only): حساب استضافة يسمح بـ SFTP فقط يتصل بالطريقة نفسها ويفتح الملفات دون صدفة.
- [المحرّر](FEATURES.md#editor) يستخدم CodeMirror ويدعم الحفظ الذرّي والنسخ الاحتياطية.
- [السجلات](FEATURES.md#logs) تعرض سجلات النظام والملفات والحاويات مباشرةً، وتتيح البحث في السجل الكامل على الخادم.
- [المراقبة](FEATURES.md#monitor) تعرض المعالج والذاكرة والأقراص والشبكة ومعالجات الرسومات والعمليات في خوادم Linux وWindows وFreeBSD، وأرقام هذا الحاسوب نفسه قبل الاتصال بخادم.
- [جميع الخوادم](FEATURES.md#all-servers) تعرض الحالة والتنبيهات والخدمات التي يقدّمها كل خادم. تصفّح الخوادم حسب المجموعة أو الحالة أو الوسم، وشغّل أمرًا على عدة خوادم في علامات تبويب مستقلة.

**الخدمات والتطبيقات**

- [الخدمات](FEATURES.md#services) تعرض وحدات systemd وحالتها وسجلاتها.
- [Docker](FEATURES.md#docker) يعرض مشاريع Compose في بطاقات أو جدول، إلى جانب الصور وطبقاتها ووحدات التخزين.
- [Cron](FEATURES.md#cron) يعرض مواعيد المهام بصياغة واضحة، ويرسل رسالة عند فشل مهمة.
- [الإشعارات](FEATURES.md#notify) ترسل رسائل إلى Telegram وZalo Bot وDiscord وWeCom وntfy أو webhook من مهام cron وعمليات النشر وسكربتاتك، عبر سكربت sh صغير لا يعمل في الخلفية.
- [خادم الويب](FEATURES.md#nginx) يعرض مواقع nginx وانتهاء شهادات TLS ويشغّل `nginx -t` قبل إعادة التحميل، ويعرض مواقع Apache وCaddy وOpenLiteSpeed للقراءة فقط.
- [الحزم](FEATURES.md#packages) تعرض التحديثات مع تقديم الإصلاحات الأمنية، وتقدّم أمر التثبيت عند غياب Docker أو nginx أو Git أو أحد أنظمة قواعد البيانات.
- [قواعد البيانات](FEATURES.md#database) تدعم MariaDB وMySQL وPostgreSQL وMongoDB وSQLite. تشمل الاستعراض والإنشاء والنسخ والاستعادة وفتح الجداول في علامات تبويب، مع حفظ بيانات دخول MongoDB في سلسلة المفاتيح.
- [Ollama](FEATURES.md#ollama) يعثر على Ollama في الحاويات وعلى الخادم، ويعرض النماذج وينزّلها ويحدّثها ويحذفها، مع ساحة لمحادثة نموذج.
- [Git](FEATURES.md#git) يعرض الحالة والفروقات ومخطط الإيداعات ويدعم الجلب والسحب.
- [اختصارات سطح المكتب](FEATURES.md#desktop-shortcuts) تتيح سحب سكربت مثل `deploy.sh` إلى سطح المكتب وتشغيله بنقرتين أو إيقافه بزر.

**الشبكة والأمان**

- [المنافذ والأنفاق](FEATURES.md#ports--tunnels) تعرض منافذ الاستماع وتتيح فتح أنفاق إلى `127.0.0.1`.
- [المتصفح](FEATURES.md#browser) يفتح تطبيق الخادم، مثل `localhost:3000`، داخل Davish.
- [الأقراص](FEATURES.md#disk) تعرض استهلاك المساحة كشجرة، وتوضّح البيانات التي تعذّر قياسها وسبب ذلك، وتتيح الحذف والتنظيف.
- [الأمان](FEATURES.md#security) يعرض محاولات الدخول الفاشلة حسب الساعة والعنوان، والمستخدمين المستهدفين، والجلسات المفتوحة، وحالة fail2ban، ويدير ufw: إضافة القواعد وحذفها وتشغيله أو إيقافه.
- [مفاتيح SSH](FEATURES.md#ssh-keys) تتيح إدارة `authorized_keys` ومفاتيح النشر ومفاتيحك الخاصة.
- [Users](FEATURES.md#users) حسابات حقيقية بمفاتيحها الخاصة، تفعّل صلاحياتها واحدة تلو الأخرى (مجلدات، خدمات، nginx، cron، Docker، sudo)، وتدعو شخصًا برابط أو رمز QR؛ ومفتاحه لا يغادر جهازه أبدًا.
- [Davish Access](FEATURES.md#davish-access) يمنح شخصًا وصولًا للقراءة فقط لبضع ساعات بشهادة SSH يوقّعها جهازك، دون مشاركة أي كلمة مرور أو مفتاح.
- [إعدادات SSH وAnsible وProxyJump](FEATURES.md#sshconfig-ansible-and-proxyjump) تتيح استيراد المضيفين من إعدادات SSH أو جرد INI أو PuTTY أو Tabby أو Voltius أو FinalShell والاتصال عبر خادم وسيط.

**سطح المكتب**

- [البحث السريع ومشغّل التطبيقات](FEATURES.md#spotlight--launchpad) يتيحان فتح التطبيقات بالاختصار `⌘K` وتصفّحها حسب المجموعة.
- [شريط القوائم والمساعدة](FEATURES.md#menu-bar-and-help) يعرضان الأوامر والاختصارات، مع زر مساعدة في كل تطبيق وخيار لتحديد ما يظهر عند التشغيل.
- [قفل التطبيق](FEATURES.md#app-lock) يعمل بكلمة مرور أو Touch ID، ويُفعّل عند استيقاظ الجهاز.
- [التحديثات](FEATURES.md#updates) تُثبّت من داخل البرنامج بعد التحقّق من التوقيع.
- [المظهر الفاتح والداكن](FEATURES.md#light-and-dark) يتبع إعداد النظام أو اختيارك.
- [اللغة](FEATURES.md#language) قابلة للتغيير من الإعدادات، وتدعم الواجهة العربية العرض من اليمين إلى اليسار.

<table>
  <tr>
    <td><img src="assets/screenshots/en/git.jpg" alt="مخطط إيداعات Git"></td>
    <td><img src="assets/screenshots/en/docker-images.jpg" alt="طبقات صور Docker"></td>
  </tr>
  <tr>
    <td><img src="assets/screenshots/en/browser.jpg" alt="تطبيق ويب على الخادم معروض داخل Davish"></td>
    <td><img src="assets/screenshots/en/security.jpg" alt="محاولات الدخول الفاشلة حسب العنوان"></td>
  </tr>
</table>

**[شرح التطبيقات بالتفصيل مع الصور](FEATURES.md)**

> تعرض الصور بيانات تجريبية من معاينة المتصفح.

## التثبيت

تتوفر نسخ جاهزة لأنظمة macOS وWindows وLinux في صفحة [الإصدارات](https://github.com/2hjaito/davish/releases). ويمكنك أيضًا التثبيت بمدير الحزم.

```sh
brew install --cask daeviz/davish/davish
scoop bucket add davish https://github.com/daeviz/scoop-davish && scoop install davish
sudo apt install ./Davish-…-linux-amd64.deb
```

- **macOS 12 أو أحدث.** افتح `Davish-…-macos-universal.pkg` للتثبيت في «التطبيقات». قد يمنع macOS تشغيل النسخة غير الموقّعة أول مرة. راجع تفاصيل النظام في [دليل التثبيت بالإنجليزية](README.md#install). عند استخدام Homebrew 7 قد تحتاج إلى قبول مصدر Davish عبر `brew trust daeviz/davish`.
- **Windows 10 أو أحدث.** شغّل `Davish-…-windows-amd64-setup.exe`، أو `Davish-…-windows-arm64-setup.exe` على أجهزة ARM (Snapdragon). يثبّت المثبّت WebView2 إذا كان مفقودًا. راجع [دليل التثبيت بالإنجليزية](README.md#install) إذا ظهر إشعار SmartScreen.
- **Debian وUbuntu والأنظمة المشتقة منهما (amd64).** نزّل ملف `.deb` أولًا. يثبّت `apt` التطبيق مع GTK 3 وWebKitGTK 4.1 ويضيفه إلى قائمة التطبيقات. ثبّت الإصدارات اللاحقة من خلال `apt` أيضًا.
- **توزيعات Linux الأخرى.** استخدم أرشيف `.tar.gz` مع GTK 3 وWebKitGTK 4.1. يستخدم التطبيق تسريع الرسومات افتراضيًا، ويعطّله مع تعريف NVIDIA المغلق إلى حين اختباره. وعلى جهاز بلا تعريف GPU (جهاز افتراضي أو حاوية) يضبط Davish المتغير `WEBKIT_DISABLE_DMABUF_RENDERER=1` ما لم تضبطه بنفسك، لأن WebKitGTK يرسم هناك بالمعالج فيصبح التمرير وسحب النوافذ أكثر سلاسة. جرّب `DAVISH_WEBVIEW_GPU=always` لتفعيله أو `DAVISH_WEBVIEW_GPU=never` إذا ظهرت نافذة فارغة أو بدأت تومض. يوضّح سجل `linux webview gpu` داخل `~/.cache/davish/logs` الخيار الذي استُخدم وسببه. راجع [المناقشة #185](https://github.com/2hjaito/davish/issues/185) لتفاصيل اختبار NVIDIA.
- **من دون تثبيت.** يعمل ملف `.zip` (macOS وWindows) و`.tar.gz` (Linux) من أي مكان تفك ضغطه فيه، حتى من ذاكرة USB. تبقى قائمة الخوادم والإعدادات محفوظة في مجلد المستخدم (`~/.config/davish` أو `~/Library/Application Support/davish` أو `%AppData%\davish`)، لا بجانب التطبيق.
- **Android 8 أو أحدث (نسخة تجريبية).** افتح `Davish-…-android.apk` على الهاتف، وسيطلب Android مرة واحدة السماح بالتثبيت من المتصفح أو مدير الملفات. التطبيق غير متوفر على Google Play. يضم الخوادم والطرفية وServices وDocker والسجلات والأدوات نفسها مرتّبة للهاتف، وتُحفظ كلمات المرور في Android Keystore ويُفتح القفل بالبصمة. للتحقق من أن الملف من المشروع، يعرض الأمر `apksigner verify --print-certs` بصمة SHA-256 للشهادة، وقارنها بالسطر الوارد في ملاحظات الإصدار. لا يُثبَّت ملف APK جديد فوق القديم إلا إذا حمل التوقيع نفسه.
- **iPhone بنظام iOS 16 أو أحدث (نسخة تجريبية، تبنيها بنفسك).** غير متوفر على App Store بعد. وقّع الملف `Davish-…-ios-unsigned.ipa` بمعرّف Apple الخاص بك في أداة تثبيت جانبي مثل Sideloadly أو AltStore، أو ابنه في Xcode: [mobile/README.md](mobile/README.md#ios-build-it-yourself). تُحفظ كلمات المرور في سلسلة مفاتيح iOS ويُفتح القفل بـ Face ID أو Touch ID، ويفتح فحص التحديثات صفحة الإصدار لأن iOS لا يسمح لتطبيق بتثبيت تطبيق آخر.

### متطلبات الخادم

| الميزة | المتطلبات |
| --- | --- |
| جميع الميزات | خادم OpenSSH مع نظام SFTP الفرعي |
| SFTP فقط | نظام SFTP الفرعي دون صدفة (`ForceCommand internal-sftp` يكفي) |
| الخدمات وسجل النظام | systemd. لقراءة سجل النظام يحتاج المستخدم إلى عضوية مجموعة `adm` أو `systemd-journal` |
| Docker | أداة `docker` ومستخدم ضمن مجموعة `docker`. يعرض Davish أمر التثبيت عند غياب الأداة |
| Ollama | أن يسمح SSH بتمرير المنافذ (`AllowTcpForwarding`، مفعّل افتراضيًا) |
| Cron | أداة `crontab` |
| خادم الويب | nginx مع `sites-available` و`sites-enabled`، أو `conf.d`؛ وApache وCaddy وOpenLiteSpeed للقراءة فقط |

يعرض Davish الأمر الفعلي قبل العمليات التي تحتاج إلى صلاحيات الجذر، مثل إيقاف خدمة نظام أو تعديل ملف يملكه المستخدم الجذر. بعدها يطلب كلمة مرور `sudo` للجلسة أو يفتح الطرفية بالأمر جاهزًا للمراجعة والتنفيذ. الإجراءات التي قد تمنعك من الاتصال بالخادم تُترك للتنفيذ في الطرفية.

## اختصارات لوحة المفاتيح

| الاختصار | الإجراء |
| --- | --- |
| `⌘K` | البحث السريع |
| `⌘1` إلى `⌘9` | التبديل بين مساحات عمل الخوادم |
| `⌘W` و`⌘M` | إغلاق النافذة وتصغيرها، بالترتيب |
| `⌘,` | الإعدادات |
| `⌘S` | الحفظ في المحرّر |
| `⌘F` و`⌘[` و`⌘]` و`⌘↑` | البحث والرجوع والتقدّم والانتقال إلى المجلد الأعلى في تطبيق الملفات، بالترتيب |
| `⌘U` و`⌘D` | رفع الملفات وتنزيلها، بالترتيب |
| `⌘⌥S` | نسخ الملفات المحدّدة إلى خادم آخر |
| `⌘⌥L` | نافذة عمليات النقل |

استخدم `Ctrl` بدل `⌘` على Windows وLinux. داخل الطرفية، تُرسل اختصارات `Ctrl` إلى الصدفة.

## البناء من المصدر

يتطلب المشروع Go 1.27 أو أحدث، وNode.js LTS و[Wails 2.17](https://wails.io). تتطلب فحوص المشروع golangci-lint v2، وتحتاج اختبارات التكامل إلى Docker. يحتاج البناء على Linux إلى `libgtk-3-dev` و`libwebkit2gtk-4.1-dev` وخيار `-tags webkit2_41`.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
wails doctor
make frontend-install
wails dev
wails build
```

لبناء نسخة Windows بصيغة `.exe`، نفّذ الأوامر التالية في PowerShell من مجلد المشروع بعد تثبيت المتطلبات وWails.

```powershell
$wailsBin = go env GOBIN
if (-not $wailsBin) { $wailsBin = Join-Path (go env GOPATH) 'bin' }
$wails = Join-Path $wailsBin 'wails.exe'

& $wails build -platform windows/amd64 -trimpath
if ($LASTEXITCODE -eq 0) { .\build\bin\Davish.exe }
```

بعد تشغيل التطبيق، افتح **الإعدادات ← عام ← اللغة**، واختر **العربية** ثم اضغط زر **إعادة التشغيل**. إذا كانت الواجهة بالإنجليزية، ستجد الخيار ضمن **Settings → General → Language** والزر باسم **Restart**.

### الاختبارات

```sh
make check

make sshd-up
make test-integration
make sshd-down
```

يشغّل `make check` فحوص Go وSvelte وESLint وVitest. تستخدم اختبارات التكامل حاويات الاختبار في `test/sshd/` فقط.

## التقنيات المستخدمة

| الطبقة | التقنيات |
| --- | --- |
| الخلفية | Go وWails v2 و`golang.org/x/crypto/ssh` و`pkg/sftp` و`go-keyring` |
| الواجهة | Svelte 5 وTypeScript بالوضع الصارم وVite |
| المكوّنات | xterm.js وCodeMirror 6 وأيقونات [davi-icons](https://github.com/2hjaito/davi-icons) |

## سجل التغييرات

راجع [سجل التغييرات](CHANGELOG.md) أو [النسخة الإنجليزية](CHANGELOG.en.md).

## ادعم Davish

Davish مجاني ومفتوح المصدر. إن كان مفيدًا لك، يمكنك دعم تطويره عبر [GitHub Sponsors](https://github.com/sponsors/2hjaito)، أو إضافة نجمة للمستودع وإخبار صديق عنه.

## الترخيص والمساهمة

Davish برنامج حر بترخيص [GNU GPL v3.0](LICENSE). تحتاج المساهمات إلى توقيع [اتفاقية ترخيص المساهم](CLA.md). راجع [دليل المساهمة](CONTRIBUTING.md) و[سياسة العلامات التجارية](TRADEMARKS.md) المتعلقة باسم Davish وشعاره.

## توقيع الإصدارات

إصدارات Windows وmacOS غير موقّعة رقميًا بعد، لذا يحذّر النظام عند فتحها أول مرة (راجع قسم التثبيت أعلاه). تُبنى الإصدارات عبر GitHub Actions من هذا المستودع فقط، ويتحقق المحدّث داخل التطبيق من قائمة مجاميع تحقق موقّعة قبل التثبيت. لا يرسل Davish أي بيانات قياس: [CODE_SIGNING.md](CODE_SIGNING.md).

## تاريخ النجوم

<a href="https://www.star-history.com/?repos=2hjaito%2Fdavish&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&theme=light&legend=top-left" />
   <img alt="تاريخ نجوم Davish على GitHub" src="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
 </picture>
</a>

</div>
