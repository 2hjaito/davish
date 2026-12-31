<div align="center">

<img src="assets/social-preview-vi.png" alt="Davish: một desktop cho các server Linux" width="100%">

# Davish

**Một desktop cho các server Linux của bạn.**<br>
Terminal, file, dịch vụ, Docker, log, cron, nginx, cổng, trình duyệt, ổ đĩa, an ninh đăng nhập, khóa SSH, gói phần mềm và git qua SSH thuần, gom trong một giao diện như một hệ điều hành.<br>
Không cài gì lên server.

[![Stars](https://img.shields.io/github/stars/2hjaito/davish?color=f6cf8f)](https://github.com/2hjaito/davish/stargazers)
[![Downloads](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2F2hjaito%2Fdavish%2Fstats%2Fdownloads.json)](https://github.com/2hjaito/davish/releases)
[![Release](https://img.shields.io/github/v/release/2hjaito/davish?color=0a64d8)](https://github.com/2hjaito/davish/releases/latest)
[![CI](https://github.com/2hjaito/davish/actions/workflows/ci.yml/badge.svg)](https://github.com/2hjaito/davish/actions/workflows/ci.yml)
![Nền tảng](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-6b7180)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)
[![Discord](https://profilyze.vercel.app/api/badge/social?platform=discord&value=Join+The+Code+Well&theme=outline)](https://discord.com/invite/eG5txdWaqr)

[English](README.md) · **Tiếng Việt** · [简体中文](README.zh-CN.md) · **[davish.app](https://davish.app/vi/)**

<p align="center">
  <img src="assets/demo.webp" alt="Demo Davish: chuyển giữa các server, vòng thao tác trong Files, xem ảnh và video bằng Viewer, prompt Terminal hiện nhánh git, lịch sử Git, xuất bảng database lên server rồi mở trong Editor, trang web trên server trong Browser, Docker và widget trên màn hình, tất cả qua SSH" width="800">
</p>

<p align="center">
  <img src="assets/mobile.jpg" alt="App điện thoại: màn hình chính của một server với widget và Dock, Terminal trong tmux với hàng phím phụ, một dịch vụ lỗi kèm log, và Files" width="800">
  <br><sub>Davish trên Android và iOS: [cài đặt](#cài-đặt).</sub>
</p>

</div>

## Vì sao là Davish

- **Mở là vào.** Không màn hình đăng nhập, không web panel: Davish tự kết nối server bạn dùng gần nhất bằng SSH key và đưa bạn vào thẳng desktop của nó. Không có gì mới lắng nghe trên server, nên không phải mở thêm cổng nào.
- **Không cần agent.** Davish chỉ cần `sshd` và SFTP. Mọi thứ chạy từ máy bạn qua SSH; không chép, không cài, không để lại gì trên server.
- **Thấy trước mọi lệnh.** Thao tác phá hủy (dừng dịch vụ, xóa file, khởi động lại container, thay crontab) hiện đúng lệnh sẽ chạy trước khi chạy. Nhật ký lệnh ghi lại mọi thứ Davish đã chạy thay bạn, và xuất các thay đổi thành shell script để đọc lại và chạy lại.
- **Bí mật nằm trong keychain.** Mật khẩu và passphrase chỉ lưu trong keychain của hệ điều hành. Mật khẩu `sudo` không bao giờ được lưu: khi cần root, Davish hỏi một lần mỗi phiên, chỉ giữ trong bộ nhớ, quên sau 15 phút không dùng và đưa cho sudo qua stdin, hoặc bạn tự chạy lệnh trong Terminal.
- **Tự khóa khi bạn rời máy.** Mật khẩu khóa riêng, Touch ID trên macOS; khóa khi máy ngủ dậy, sau thời gian không dùng, hoặc `⌘L`. Phiên SSH vẫn chạy sau màn khóa, nhưng không thao tác nào tới được server cho tới khi mở khóa.
- **Nhiều server, một desktop.** Mỗi server là một workspace (`⌘1`…`⌘9`) nhớ cửa sổ riêng của nó. Kéo file để copy giữa các server. Gắn nhãn (`prod`, `staging`…) và nhóm cho server, để chữ `prod` đỏ luôn hiện trên màn hình và server xếp theo thư mục.
- **Tự cập nhật.** Có bản mới thì hiện thay đổi kèm Cập nhật, Để sau, Bỏ qua bản này; Davish tự tải, kiểm chữ ký rồi khởi động lại vào bản mới. Không phải cài lại.
- **Tiếng Việt, tiếng Anh, tiếng Trung giản thể, tiếng Tây Ban Nha, tiếng Đức, tiếng Hàn, tiếng Pháp hoặc tiếng Nga.** Chọn ngôn ngữ trong Cài đặt; lần đầu Davish theo ngôn ngữ của máy.
- **Dùng luôn `~/.ssh/config` và Ansible inventory.** Nhập host một lần, kèm key, `ProxyJump` và `ProxyCommand`, cả một group Ansible một lúc; Davish chỉ đọc file. Server sau bastion kết nối qua nó, mỗi bậc kiểm tra host key riêng, cả chuỗi tự kết nối lại.
- **Mang cấu hình theo mình.** Xuất server, nhóm và thẻ ra một file khóa bằng passphrase rồi nhập vào máy khác, không cần tài khoản hay server trung gian. Nhập sẽ cho xem chính xác cái gì được thêm, cập nhật hay xóa trước khi đổi gì; mật khẩu và khóa riêng không bao giờ nằm trong file.

## Tính năng

**Trên server**

- [Terminal](FEATURES.vi.md#terminal): nhiều tab kéo để đổi thứ tự, mở cả shell trên máy này, vẽ bằng GPU, bảng màu, prompt powerline tùy chọn
- [Lệnh hay dùng](FEATURES.vi.md#lệnh-hay-dùng): lệnh hay gõ, một cú bấm là gõ sẵn vào Terminal, hoặc gõ `;` ngay trên dòng lệnh để chọn
- [Nhật ký lệnh](FEATURES.vi.md#nhật-ký-lệnh): mọi lệnh Davish đã chạy, xuất thành script chạy lại các thay đổi qua ssh
- [Files](FEATURES.vi.md#files): SFTP kiểu Finder, kéo thả, copy giữa server, tìm theo tên và nội dung trên server, giữ chuột trên file để mở vòng thao tác, khung chi tiết có xem trước, dung lượng thư mục, chạy script trong Terminal
- [Chỉ SFTP](FEATURES.vi.md#chỉ-sftp): tài khoản hosting chỉ cho SFTP vẫn kết nối như thường, và mở Files, không mở shell
- [Remote Desktop](FEATURES.vi.md#remote-desktop): server RDP mở chương trình của máy, mật khẩu nằm trong keychain
- [Editor](FEATURES.vi.md#editor): CodeMirror, lưu atomic, có sao lưu, tùy chỉnh được
- [Logs](FEATURES.vi.md#logs): journal, file, container, theo dõi trực tiếp và tìm trong toàn bộ lịch sử trên server
- [Monitor](FEATURES.vi.md#monitor): CPU, RAM, ổ đĩa, mạng, GPU (NVIDIA, AMD, Intel), tiến trình, trên server Linux, Windows và FreeBSD, và của chính máy này khi chưa kết nối server
- [Tất cả server](FEATURES.vi.md#tất-cả-server): tình trạng và cảnh báo của mọi server trong một cửa sổ, xếp thư mục theo nhóm và lọc theo trạng thái, nhóm hoặc nhãn, bản đồ những gì mỗi server đang phục vụ, và chạy một lệnh trên nhiều server, mỗi server một tab terminal

**Dịch vụ và ứng dụng**

- [Services](FEATURES.vi.md#services): dịch vụ systemd, trạng thái, journal
- [Docker](FEATURES.vi.md#docker): mỗi project compose một thẻ (hoặc dạng bảng), image và layer, volume
- [Cron](FEATURES.vi.md#cron): lịch nói bằng lời, có tin nhắn khi tác vụ lỗi
- [Notify](FEATURES.vi.md#notify): gửi tin tới Telegram, Zalo Bot, Discord, WeCom, ntfy hay webhook từ cron, deploy và script của bạn; một script sh nhỏ, không chạy nền
- [Web server](FEATURES.vi.md#nginx): site nginx, `nginx -t` trước khi reload, hạn TLS; Apache và Caddy kiểm tra và reload, bật/tắt site Apache; OpenLiteSpeed chỉ xem
- [Gói](FEATURES.vi.md#gói): bản cập nhật, bản vá bảo mật lên đầu, runtime; thiếu Docker, nginx, git hay database thì gõ sẵn lệnh cài
- [Database](FEATURES.vi.md#database): MariaDB/MySQL, PostgreSQL, MongoDB và SQLite; dò, tạo, dump và khôi phục, mở bảng bằng tab, đăng nhập MongoDB lưu trong keychain
- [Ollama](FEATURES.vi.md#ollama): tìm Ollama trong container và trên server, xem, tải, cập nhật và xoá model, cùng playground để chat với model
- [Git](FEATURES.vi.md#git): trạng thái, diff, biểu đồ commit, fetch và pull
- [Lối tắt](FEATURES.vi.md#lối-tắt-trên-màn-hình-chính): kéo `deploy.sh` ra màn hình, double-click là chạy, có nút dừng

**Mạng và an ninh**

- [Cổng và tunnel](FEATURES.vi.md#cổng-và-tunnel): cổng đang nghe, tunnel về `127.0.0.1`
- [Trình duyệt](FEATURES.vi.md#trình-duyệt): mở `localhost:3000` của server ngay trong Davish
- [Ổ đĩa](FEATURES.vi.md#ổ-đĩa): nặng ở đâu dạng cây, phần chưa đo được và lý do, xóa và dọn dẹp
- [An ninh](FEATURES.vi.md#an-ninh): đăng nhập sai theo giờ và theo IP, user bị nhắm, phiên đang mở, fail2ban, và ufw: thêm, xóa rule, bật hoặc tắt
- [Khóa SSH](FEATURES.vi.md#khóa-ssh): authorized_keys, deploy key, key trên máy
- [Người dùng](FEATURES.vi.md#người-dùng): tài khoản thật với khóa riêng, bật từng quyền (thư mục, service, nginx, cron, Docker, sudo), mời người khác bằng link hoặc QR; khóa của họ không rời máy họ
- [Davish Access](FEATURES.vi.md#davish-access): cho một người vào vài giờ, chỉ xem, bằng chứng chỉ SSH do máy bạn ký; không đưa mật khẩu hay khóa nào
- [~/.ssh/config, Ansible và ProxyJump](FEATURES.vi.md#sshconfig-ansible-và-proxyjump): nhập host từ ssh config, inventory INI, PuTTY, Tabby, Voltius hoặc FinalShell, kết nối qua bastion
- [Xuất và nhập cấu hình](FEATURES.vi.md#xuất-và-nhập-cấu-hình): server, nhóm và thẻ trong một file `.davish` mã hóa, xem trước trước khi đổi gì
- [AI agent (MCP)](FEATURES.vi.md#ai-agent-mcp): cho Claude Code, Codex hay Cursor đọc các server bạn cho phép, chỉ đọc, mọi lệnh đều có trong Nhật ký lệnh
- [Trợ lý AI](FEATURES.vi.md#trợ-lý-ai): hỏi về server trong khung chat ngay trong Davish; Claude Code của bạn đọc nó bằng cùng các công cụ chỉ đọc, không cần khóa API

**Desktop**

- [Spotlight & Launchpad](FEATURES.vi.md#spotlight--launchpad): mở mọi thứ bằng `⌘K`, mọi app chia theo nhóm
- [Menu bar và trợ giúp](FEATURES.vi.md#menu-bar-và-trợ-giúp): mọi lệnh và phím tắt, nút `?` trên mỗi app, và lựa chọn cái gì mở lúc khởi động
- [Khóa app](FEATURES.vi.md#khóa-app): Touch ID hoặc mật khẩu, tự khóa khi máy dậy
- [Cập nhật](FEATURES.vi.md#cập-nhật): một lần bấm lên bản mới, có kiểm chữ ký
- [Sáng và tối](FEATURES.vi.md#sáng-và-tối): theo máy, hoặc tự chọn
- [Ngôn ngữ](FEATURES.vi.md#ngôn-ngữ): tiếng Việt, tiếng Anh, tiếng Trung giản thể, tiếng Tây Ban Nha, tiếng Đức, tiếng Hàn, tiếng Pháp hoặc tiếng Nga

<table>
  <tr>
    <td><img src="assets/screenshots/git.jpg" alt="Biểu đồ commit Git"></td>
    <td><img src="assets/screenshots/docker-images.jpg" alt="Các layer của image Docker"></td>
  </tr>
  <tr>
    <td><img src="assets/screenshots/browser.jpg" alt="Web app trên server, ngay trong Davish"></td>
    <td><img src="assets/screenshots/security.jpg" alt="Đăng nhập sai theo IP"></td>
  </tr>
</table>

**[Chi tiết từng app, kèm ảnh chụp →](FEATURES.vi.md)**

> Ảnh chụp dùng dữ liệu mẫu của bản xem trước trên trình duyệt.

## Cài đặt

Bản build sẵn cho macOS (universal), Windows và Linux nằm trong từng [release](https://github.com/2hjaito/davish/releases). Hoặc cài bằng trình quản lý gói:

```sh
brew install --cask daeviz/davish/davish      # macOS (Homebrew 7: nếu chạy `brew tap` trước thì cần `brew trust daeviz/davish`)
scoop bucket add davish https://github.com/daeviz/scoop-davish && scoop install davish   # Windows
sudo apt install ./Davish-…-linux-amd64.deb   # Debian, Ubuntu (tải file .deb trước)
```

- **macOS 12 trở lên.** Mở `Davish-…-macos-universal.pkg` để cài vào Applications. App chưa được ký nên macOS sẽ chặn lần đầu: bấm **Done**, mở **Cài đặt hệ thống → Quyền riêng tư & Bảo mật**, bấm **Vẫn mở** ở dòng nhắc tới Davish (làm lại cho `Davish.app` nếu bị chặn). Hoặc chạy `xattr -dr com.apple.quarantine` trên file đó.
- **Windows 10 trở lên.** Chạy `Davish-…-windows-amd64-setup.exe`, hoặc `Davish-…-windows-arm64-setup.exe` trên máy ARM (Snapdragon); bộ cài đặt Davish cho riêng bạn vào `%LOCALAPPDATA%\Programs\Davish`, không cần quyền admin, nhờ vậy app tự cập nhật được, và tự cài WebView2 runtime nếu máy chưa có. SmartScreen có thể cảnh báo nhà phát hành không xác định: chọn **More info** → **Run anyway**.
- **Linux** có GTK 3 và WebKitGTK 4.1. Cửa sổ được vẽ bằng GPU, đúng mặc định của WebKitGTK, trừ driver NVIDIA độc quyền: ở đó GPU vẫn tắt cho tới khi được thử. Muốn thử thì chạy Davish với `DAVISH_WEBVIEW_GPU=always` (Davish sẽ đặt `WEBKIT_DISABLE_DMABUF_RENDERER=1`, cách sửa quen thuộc cho lỗi cửa sổ trắng, trừ khi bạn tự đặt) rồi báo kết quả ở [#185](https://github.com/2hjaito/davish/issues/185). Máy không có driver GPU (máy ảo, container): Davish đặt `WEBKIT_DISABLE_DMABUF_RENDERER=1` trừ khi bạn tự đặt, vì ở đó WebKitGTK vẽ bằng CPU và như vậy cuộn, kéo cửa sổ mượt hơn nhiều. Máy nào bị cửa sổ trắng hoặc nháy thì chạy với `DAVISH_WEBVIEW_GPU=never`; log của app (`~/.cache/davish/logs`) có dòng `linux webview gpu` ghi chế độ đã chọn và lý do.
- **Không cần cài.** Bản `.zip` (macOS, Windows) và `.tar.gz` (Linux) chạy được ngay ở chỗ bạn giải nén, kể cả USB. Danh sách server và cài đặt vẫn lưu trong thư mục người dùng (`~/.config/davish`, `~/Library/Application Support/davish` hoặc `%AppData%\davish`), không nằm cạnh app.
- **Android 8 trở lên (bản xem trước).** Mở `Davish-…-android.apk` trên điện thoại; Android hỏi một lần để cho phép cài từ trình duyệt hoặc trình quản lý file. App không có trên Google Play. Vẫn là các server, Terminal, Services, Docker, Logs và widget đó, sắp xếp cho điện thoại; mật khẩu đã lưu nằm trong Android Keystore, mở khóa bằng vân tay. Để kiểm tra APK đúng của dự án, `apksigner verify --print-certs` hiện SHA-256 của chứng chỉ, so với dòng in trong ghi chú phát hành. APK mới chỉ cài đè được bản cũ khi có cùng chữ ký.
- **iPhone, iOS 16 trở lên (bản xem trước, tự build).** Chưa có trên App Store. Ký file `Davish-…-ios-unsigned.ipa` bằng Apple ID của bạn trong công cụ sideload như Sideloadly hay AltStore, hoặc build bằng Xcode: [mobile/README.md](mobile/README.md#ios-build-it-yourself). Mật khẩu đã lưu nằm trong iOS Keychain, mở khóa bằng Face ID hoặc Touch ID; kiểm tra cập nhật sẽ mở trang phát hành, vì iOS không cho app tự cài app khác.

### Server cần gì

| Tính năng | Yêu cầu |
|---|---|
| Tất cả | OpenSSH server có subsystem SFTP |
| Chỉ SFTP | subsystem SFTP, không cần shell (`ForceCommand internal-sftp` là đủ) |
| Remote Desktop | máy Windows bật Remote Desktop; Davish mở `mstsc` hoặc FreeRDP trên máy này |
| Services, Logs (journal) | systemd; muốn đọc log hệ thống thì user thuộc nhóm `adm` hoặc `systemd-journal` |
| Docker | lệnh `docker`; user thuộc nhóm `docker` (chưa có thì Davish gợi ý lệnh cài) |
| Ollama | SSH cho phép chuyển tiếp cổng (`AllowTcpForwarding`, mặc định bật) |
| Cron | `crontab` |
| Web server | nginx với `sites-available` / `sites-enabled` hoặc `conf.d`; Apache và Caddy (kiểm tra, reload, site Apache trên Debian/Ubuntu); OpenLiteSpeed chỉ xem |

Thao tác cần root (dừng dịch vụ hệ thống, sửa file của root) hiện đúng lệnh trước, rồi chạy qua `sudo` với mật khẩu hỏi một lần mỗi phiên, hoặc chuyển sang Terminal với `sudo` gõ sẵn. Không có gì chạy ngầm bằng root, và những gì có thể khóa bạn khỏi server vẫn chỉ qua Terminal.

## Phím tắt

| Phím | Tác dụng |
|---|---|
| `⌘K` | Spotlight |
| `⌘1` … `⌘9` | Chuyển workspace server |
| `⌘W` · `⌘M` | Đóng · thu nhỏ cửa sổ |
| `⌘,` | Cài đặt |
| `⌘S` | Lưu trong Editor |
| `⌘F` · `⌘[` · `⌘]` · `⌘↑` | Files: tìm, lùi, tiến, lên thư mục cha |
| `⌘U` · `⌘D` | Files: tải lên, tải xuống |
| `⌘⌥S` | Files: copy mục đang chọn sang server khác |
| `⌘⌥L` | Cửa sổ Chuyển file |

Trên Windows và Linux dùng `Ctrl` thay cho `⌘`. Khi đang ở trong Terminal, phím `Ctrl` thuộc về shell.

## Build từ mã nguồn

Cần: Go 1.27+, Node.js LTS, [Wails](https://wails.io) v2.17 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`, rồi `wails doctor`), golangci-lint v2, và Docker cho integration test. Trên Linux thêm `libgtk-3-dev` và `libwebkit2gtk-4.1-dev` (build với `-tags webkit2_41`).

```bash
make frontend-install   # lần đầu
wails dev               # chạy, hot reload
wails build             # đóng gói vào build/bin/
```

### Kiểm thử

```bash
make check              # go vet, golangci-lint, go test, svelte-check, eslint, prettier, vitest

make sshd-up            # hai SSH server dùng một lần trong Docker (127.0.0.1:2222 và :2223)
make test-integration   # SSH, SFTP, systemd, Docker, cron và nginx thật trên hai server đó
make sshd-down
```

Integration test chỉ nói chuyện với container trong `test/sshd/`, không bao giờ với server thật.

## Công nghệ

| Lớp | Công nghệ |
|---|---|
| Backend | Go · Wails v2 · `golang.org/x/crypto/ssh` · `pkg/sftp` · `go-keyring` |
| Frontend | Svelte 5 (runes) · TypeScript strict · Vite |
| Thành phần | xterm.js · CodeMirror 6 · icon từ [davi-icons](https://github.com/2hjaito/davi-icons) |

## Nhật ký thay đổi

Xem [CHANGELOG.md](CHANGELOG.md).

## Ủng hộ Davish

Davish miễn phí và mã nguồn mở. Nếu Davish giúp ích cho bạn, bạn có thể ủng hộ qua [GitHub Sponsors](https://github.com/sponsors/2hjaito), hoặc tặng repo một sao và giới thiệu cho bạn bè.

## Giấy phép

Davish là phần mềm tự do theo [GNU General Public License v3.0](LICENSE). Đóng góp code cần ký [Thỏa thuận đóng góp (CLA)](CLA.md), xem [CONTRIBUTING.md](CONTRIBUTING.md). Tên và logo Davish không nằm trong giấy phép: xem [TRADEMARKS.md](TRADEMARKS.md).

## Ký số và quyền riêng tư

Bản Windows và macOS hiện chưa được ký số, nên hệ điều hành sẽ cảnh báo lần đầu mở (xem phần Cài đặt ở trên). Bản phát hành chỉ được build bởi GitHub Actions từ repo này, và bộ tự cập nhật kiểm tra danh sách checksum có chữ ký trước khi cài. Davish không gửi telemetry: [CODE_SIGNING.md](CODE_SIGNING.md).

Không có tài khoản thì Davish chỉ nói chuyện với server của bạn và với GitHub để kiểm tra bản mới. Tài khoản davish.app và đồng bộ (beta, không bắt buộc) mã hóa mọi thứ trên máy bạn trước khi gửi đi, nên server không đọc được: những gì rời khỏi máy trong từng trường hợp, và server làm được gì, không làm được gì, nằm ở [docs/account-and-sync.vi.md](docs/account-and-sync.vi.md).

Nếu davish giúp bạn tiết kiệm thời gian, một ⭐ trên GitHub sẽ giúp rất nhiều!

## Lịch sử sao

<a href="https://www.star-history.com/?repos=2hjaito%2Fdavish&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
 </picture>
</a>

## Người đóng góp

Cảm ơn mọi người đã gửi pull request. Muốn tham gia? Bắt đầu từ [CONTRIBUTING.md](CONTRIBUTING.md).

<a href="https://github.com/2hjaito/davish/graphs/contributors">
  <img alt="Người đóng góp" src="https://contrib.rocks/image?repo=2hjaito/davish" />
</a>
