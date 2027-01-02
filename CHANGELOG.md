# Changelog

Mọi thay đổi đáng chú ý của Davish. Định dạng theo [Keep a Changelog](https://keepachangelog.com/vi/1.1.0/), phiên bản theo [SemVer](https://semver.org/lang/vi/): `v0.<milestone>.<patch>` trong giai đoạn phát triển, `v1.0.0` khi xong M10 (`.claude/docs/GIT.md`).

## [Unreleased]

### Sửa
- **Danh sách bên trái: hàng không còn bị bóp thành một vệt mỏng**: trong hộp flex theo cột có cuộn ở danh sách bên trái của Services, Docker, Git và các app cùng kiểu, các hàng co lại cho vừa hộp thay vì để hộp cuộn, nên chữ của hàng bị cắt thành một vệt, các hàng so le nhau và phần trên của dòng bị che ló ra dưới hàng phía trên. Giờ hàng giữ nguyên chiều cao và danh sách cuộn như mong đợi.
- **Disk: cửa sổ trống sau khi quét**: một đường dẫn mà server trả về hai lần (thư mục mà cả du và find đều báo, một tệp đã xóa được liệt kê hai lần) đi vào `{#each}` khoá theo chính đường dẫn đó, Svelte ném lỗi "each_key_duplicate", và cả cửa sổ ngừng vẽ — lần quét trông như treo mà không có kết quả. Các danh sách giờ được lọc trùng theo khoá của chúng, nên một mục lặp chỉ hiện một lần thay vì làm cửa sổ dừng lại.
- **Lời của chính WSL về máy này không còn đọc thành lỗi của lệnh** (#705): `wsl.exe` in câu "wsl: Конфигурация прокси-сервера localhost…" (tuỳ ngôn ngữ) trên cùng luồng lỗi với lệnh, và panel kết quả hiện nó như lý do thay đổi thất bại. Những dòng của chính nó giờ được tách khỏi lỗi của lệnh và hiện một lần, như gợi ý; lời của apt và dpkg đến nguyên như nó trả về.
- **Monitor trên bản phân phối WSL đọc được số đo ngay tại đó** (#705): bộ thu vẫn nói qua client SSH, mà bản phân phối trên máy này không có, nên thẻ của nó đứng ở "Chờ số đo đầu tiên…" mãi. Giờ nó chạy qua đúng chỗ mà phần còn lại của app chạy — phiên SSH trên server, `wsl.exe` trong bản phân phối — và luồng nó đọc là một phần của chỗ đó, nên CPU, bộ nhớ, ổ đĩa, mạng và tiến trình về từ cả hai. Host mà bộ thu không đọc được gì thì nói rõ lý do bằng lời của chính lệnh (lỗi lệnh in ra, như thiếu `systemctl`), trong cửa sổ Monitor và trên thẻ server, thay vì chờ mãi.
- **Docker: bảng hiện đúng lời của client, và bản phân phối không có engine thì nói rõ** (#705): khi có Docker Desktop mà WSL integration của nó đang tắt, `docker` trong bản phân phối là client của Desktop: lệnh thoát với "The command 'docker' could not be found in this WSL 2 distro. We recommend to activate the WSL integration in Docker Desktop settings." và app hiện bảng trống. Lời đó giờ đến bảng nguyên như nó trả về (kèm lời lỗi của chính server), và riêng trường hợp này có dòng của nó: Docker có ở đây nhưng không engine nào trả lời trong bản phân phối này, và WSL integration của Desktop là chỗ bật.
- **Danh sách bản phân phối WSL: bản phân phối riêng của Docker Desktop được gọi đúng tên** (#705): `docker-desktop` và `docker-desktop-data` nằm trong `wsl.exe -l` như mọi bản phân phối khác và gần như không có lệnh hay service nào, nên thẻ chỉ có thể nói không có gì để đọc. Form server vẫn liệt kê chúng — danh sách là của máy — nhưng ghi rõ đó là bản phân phối dịch vụ và để làm gì.
- **Disk trên bản phân phối WSL đo lại được, và ổ đĩa Windows nói rõ vì sao không được đo** (#705): lần quét trước đi qua `wsl.exe … -- sh -lc`, mà wsl.exe đưa phần sau `--` cho shell của chính bản phân phối dưới dạng thêm một chuỗi `-c`: shell đó mở rộng `$m` và `$(awk …)` trong script trước khi `sh` nhìn thấy, nên du chạy với đường dẫn rỗng, không in gì, và cả ổ bị vẽ thành một vùng gạch chéo "chưa đo" với phần đã dùng hiện là còn trống — với gốc của bản phân phối cũng như với /mnt/c. Giờ lệnh chạy ở chế độ exec bằng `sh -c` không phải login shell, nên dòng lệnh đến sh nguyên vẹn và gốc được đo như mọi server; /mnt/c là ổ của Windows phục vụ qua 9p nên không bị duyệt và nói rõ lý do bằng lời. Lần quét không đếm được gì sẽ ghi những byte đầu tiên của thứ lệnh trả về, cùng chính dòng lệnh, vào log hỗ trợ.
- **Packages trên bản phân phối WSL: không câu hỏi nào chặn thay đổi** (#705): lần nâng cấp ở đó có chạy, hỏi "Do you want to continue?" trên một đầu vào không ai gõ được, đọc hết tệp và thoát với mã 1 — không gói nào được nâng, và panel hiện câu hỏi của apt như lý do. Lệnh Davish tự chạy giờ trả lời trước: `-y` cho apt, dnf và yum, `--non-interactive` cho zypper, `--no-progress` cho apk; dpkg giữ tệp cấu hình đang có trên host khi nó đã đổi thay vì hỏi lấy bản nào, và debconf không có màn hình để vẽ. Hộp xác nhận hiện đúng lệnh đó như khi nó chạy — có `-y`, `DEBIAN_FRONTEND=noninteractive`, `APT_LISTCHANGES_FRONTEND=none` và `Dpkg::Options::=--force-confdef --force-confold`, từ cùng bộ dựng lệnh mà lần chạy dùng — chứ không phải bản đã tỉa gọn, và những gì dpkg vẫn báo về tệp nó giữ đều nằm trong đầu ra. Đường terminal vẫn đúng từng byte là lệnh người dùng tự gõ, như trước.
- **Dòng cập nhật bảo mật trên thẻ server mở được Packages** (#705): "3 bản vá bảo mật chưa cài" chỉ là chữ, không bấm được. Giờ nó là nút — Tab tới được, Enter và Space mở — và mở cửa sổ Packages ở mục Có bản cập nhật của server đó, đúng chỗ nút trong thông báo đi tới.
- **Packages trên bản phân phối WSL: thay đổi chạy được ngay tại đó** (#705): app liệt kê chín bản vá bảo mật rồi báo host này không có sshd — vì mọi thay đổi gói đều được gõ vào terminal, mà bản phân phối không có terminal nào (không sshd thì không có PTY). Trên host như vậy, các nút giờ mở hộp xác nhận có đúng lệnh đó và những gói nó đụng tới, chạy lệnh ngay tại đó bằng root qua sudo (hỏi mật khẩu một lần mỗi phiên, như các app khác), rồi panel kết quả hiện những gì lệnh in ra, từng dòng, kèm mã thoát và đầu ra lỗi; lệnh vẫn nằm trong nhật ký lệnh như mọi lệnh khác. Một lần gỡ được diễn lại trên host trước khi mở hộp xác nhận — `apt-get -s remove`, `dnf remove --assumeno`, `zypper --dry-run remove`, `apk --simulate del` — nên danh sách có đủ mọi gói sẽ mất, kể cả những gói phụ thuộc vào chúng; host không liệt kê được thì nói rõ bằng lời của chính nó, thay vì chỉ nêu những gói đã chọn. Trên server SSH không có gì đổi: lệnh vẫn được gõ vào Terminal.
- **Packages: lần thay đổi hiện ra ngay khi đang chạy, và dừng được giữa chừng** (#705): lần nâng cấp chạy tới 8,6 giây mà panel không nói gì cho tới khi xong, nên cửa sổ trông như treo — không phân biệt được đang làm việc với đã đứng. Giờ cửa sổ nói "Đang chạy · 2,3 s" với đồng hồ chạy, in từng dòng của lệnh ngay khi host in ra và tự cuộn theo dòng cuối, còn các nút chờ trong lúc đó; xong thì nói "Xong, mã thoát 0 · 8,6 s" hoặc mã lỗi kèm thời gian. Trong lúc chạy có nút **Dừng**: nó hỏi trước, hiện lệnh đang chạy và cảnh báo rằng dừng trình quản lý gói giữa chừng có thể để dpkg với một gói cài dở, rồi mới dừng tiến trình, giữ trong panel những gì đã in và nói rõ là đã dừng, cùng việc trên host còn gì đang chạy (hỏi thẳng host; không hỏi được thì nói là không kiểm tra được) — không giả vờ đã dừng khi chưa dừng. Đường terminal của server SSH không đổi.
- **Bản ghi WSL mất `kind` vẫn trở về là bản phân phối** (#705): một bản dựng không biết trường này đã ghi lại `servers.json` mà không có nó, để lại máy chủ có bản phân phối nhưng không có host, đăng nhập hay auth — đọc như máy SSH thì kết nối thất bại với "unknown auth method". Kho dữ liệu tự khôi phục bản ghi đó và chuẩn hóa mọi bản ghi khi đọc, không chỉ khi lưu.
- **Bản phân phối mở được thư viện widget, và hộp thoại lệnh hiển thị đúng** (#705): widget đọc số liệu của monitor, thứ bản phân phối cũng có, nên không còn bị từ chối; còn máy WSL bị làm mờ trong hộp thoại chạy lệnh trên nhiều máy chủ, vì nó không có terminal.

### Thêm
- **Monitor: nhiệt độ CPU**: thẻ CPU hiện số đo của cảm biến mà máy tự báo — coretemp hay k10temp trên Linux, thermal zone của kernel khi không driver nào có kênh nhiệt, vùng ACPI trên Windows — kèm hai ngưỡng max và crit lấy từ chính cảm biến: qua max thì màu hổ phách, qua crit thì màu đỏ, rê chuột vào thấy số đo đến từ đâu. Thẻ server trong All servers hiện nó cạnh load và uptime; máy không có cảm biến thì không hiện gì, thay vì dấu gạch hay số 0.
- **Server là bản phân phối WSL** (#705): trên Windows, một server đã lưu có thể là bản phân phối Windows Subsystem for Linux ngay trên máy này: Davish chạy lệnh bằng `wsl.exe -d <distro> --exec sh -c`, bản phân phối chọn từ danh sách `wsl.exe -l -q` trả về. Những app chỉ chạy dòng lệnh vẫn dùng được (Services, Docker, Git, Ports, Disk, Security, Users, Database, Access, Deploy); Files, trình soạn thảo, truyền tệp, terminal và đường hầm nói rõ bản phân phối WSL không có sshd để mở chúng. SSH vẫn là mặc định, và những server có SSH không thay đổi gì.

### Thay đổi
- **Cron: chọn lịch bằng cách bấm, không cần biết cú pháp**: hộp thêm/sửa tác vụ có tab "Chọn lịch" (mỗi vài phút, hằng giờ, hằng ngày, hằng tuần với các thứ, hằng tháng với lưới ngày 1–31, khi khởi động) và tab "Mã cron"; sửa bên nào bên kia đổi theo, dán được cả dòng crontab. Lịch quá chi tiết để vẽ thì giữ nguyên mã. Nút "Chọn file trên server…" điền sẵn lệnh chạy một script.
- **Widget CPU: kéo cao không còn trống nửa dưới**: các biểu đồ giãn ra lấp phần trống, và từ hai hàng rưỡi trở lên có thêm biểu đồ lịch sử CPU.
- **Thẻ máy chủ: tên ngắn hơn cho bộ xử lý**: trong tiếng Nga, nhãn dưới thanh CPU rộng hơn cột của nó và chạy xuống dưới thanh; giờ là "Проц.", và mọi nhãn quá dài sẽ bị cắt bằng dấu ba chấm thay vì chồng lên thanh.
- **Widget CPU: nhiệt độ cạnh tải**: vòng tròn giữ phần trăm, dòng dưới giữ tải và thêm số đo của cảm biến, tô màu theo ngưỡng của cảm biến; tên tải dùng từ ngắn để vừa dòng.
- **Dịch vụ: đã kết thúc không phải đang chạy**: unit oneshot đã chạy xong (`active (exited)`) từng được liệt kê là "Đang chạy" với chấm xanh, nên một máy hiện 36 dịch vụ đang chạy trong khi chỉ 12 có tiến trình. Giờ unit đó hiện "Đã kết thúc" với chấm trung tính; nó vẫn nằm trong bộ lọc đang hoạt động vì không phải đã dừng, và bộ lọc được gọi là "Đang hoạt động" — đúng thứ nó đếm — nên app và widget không còn như lệch số nhau.
- **Widget: số đọc trước, đơn vị đứng sau và lặng hơn**: trên mọi widget trên màn hình, đơn vị (hoặc từ) sau con số được in cùng độ đậm và cùng màu với con số, nên dòng như "Đã dùng 584 MB" trông như một dải liền. Giờ đơn vị đi qua một component chung: nhỏ hơn con số một bậc, độ đậm nhẹ hơn và màu mờ hơn, còn con số giữ nguyên độ đậm — nhờ vậy con số nổi bật ngay từ cái nhìn đầu tiên.

## [1.21.0] - 2026-12-31

### Thêm
- **Khóa SSH: chép khóa qua cáp hoặc USB bằng file niêm phong**: chọn khóa → "Lưu ra file" để tạo file `.davishkey` chỉ mở được bằng mã 6 từ hiện trên màn hình (Argon2id + XChaCha20-Poly1305; mã không nằm trong file). Điện thoại mở bảng chia sẻ để lưu vào Files/USB và xóa bản sao của nó khi đóng; máy tính mở file qua menu "Mở file khóa…" hoặc "Dùng file thay thế…", điện thoại qua nút nhập khóa. Gõ sai một từ được báo ngay, sai mã 5 lần thì file đó bị khóa tới khi mở lại app.
- **Khóa SSH: gửi từ điện thoại sang máy tính**: trong Khóa SSH → Trên máy này, nút "Nhận từ điện thoại" hiện một mã QR; trên điện thoại chọn khóa, chạm "Gửi sang máy tính" rồi quét mã, sau đó gõ sáu số máy tính đang hiện. Khóa chỉ rời điện thoại khi số khớp, được niêm phong chỉ cho máy tính đó, davish.app chuyển tiếp nhưng không đọc được; thiết bị thứ hai quét cùng mã thì việc nhận dừng.
- **App Người dùng**: tài khoản Linux thật trên server, đăng nhập bằng khóa SSH cố định. Tạo tài khoản (tên, khóa công khai, ngày hết hạn), xem nhóm, số khóa, mật khẩu đã khóa chưa và sshd có cho vào không (`AllowUsers`/`AllowGroups`). Cấp quyền từng mục, mặc định là không: thư mục đọc hoặc đọc và ghi (ACL), start/stop/restart/reload từng service, kiểm tra và reload nginx, Docker, đọc log hệ thống, sudo, crontab riêng. Gỡ tài khoản liệt kê trước tiến trình, crontab, home và file ở ngoài home; home được giữ trừ khi chọn xóa. Mọi thay đổi hiện đúng lệnh trước khi chạy, và không bao giờ gỡ quyền quản trị của chính tài khoản Davish đang dùng. **Mời đăng nhập** bằng link, mã QR hoặc email: Davish của người được mời tự tạo khóa trên máy họ và chỉ gửi phần công khai; hai bên so 12 số an toàn trước khi khóa vào server. App làm mờ những gì tài khoản bạn đăng nhập không dùng được (kèm lý do), Services và Nginx dùng được đúng các lệnh sudo đã cấp. Davish Access giờ là các mục trong app này. Trên điện thoại: công tắc, dòng đủ lớn để chạm, và hộp thoại có nút Đóng thay cho đèn đỏ.
- **Tiếng Nga** (#733): giao diện có thêm tiếng Nga, chọn trong Cài đặt → Chung; cảm ơn @veneamin-hermes.
- **Terminal: lệnh đi vào tab đang chờ ở dấu nhắc** (#670, #757): các thao tác cần shell (nâng cấp gói, đọc bằng sudo, lệnh hay dùng…) gõ vào tab server đang đứng ở dấu nhắc thay vì mở một tab mới mỗi lần, nên sudo chỉ hỏi mật khẩu một lần. Davish hỏi server xem shell có đang ở phía trước không; tab đang chạy vim, đang gõ dở, chạy trong tmux hay có chút nghi ngờ nào thì vẫn mở tab mới; giữ Ctrl, Shift hoặc ⌘ khi bấm để luôn có tab mới. Lệnh cho server không bao giờ đi vào tab trên máy này. Cảm ơn @veneamin-hermes.
- **Điện thoại: mascot trên thanh đầu**: CPU, RAM và Disk trên thanh đầu điện thoại hiện mascot như menu bar desktop, đổi biểu cảm theo mức tải; chọn mascot (hoặc tắt để hiện số) trong Cài đặt → Thanh menu, giờ đã có trên điện thoại.
- **Deploy: báo khi xong qua Notify**: wizard Triển khai app có ô "Báo khi xong qua": dòng deploy gửi tin khi xong, hoặc khi dừng vì một bước lỗi, tới kênh Notify đã chọn; gửi tin hỏng không làm deploy bị tính là lỗi.
- **Cron: báo khi lỗi qua Notify**: khi thêm hay sửa một tác vụ cron, chọn một kênh Notify ở ô "Báo khi lỗi qua" là có tin nhắn khi lệnh thoát với lỗi; dòng crontab hiện đầy đủ trong hộp xác nhận, và mở sửa lại vẫn thấy lệnh gốc với kênh đã chọn.
- **Database: mở nhiều bảng bằng tab**, như MongoDB Compass: bấm một bảng (hay collection) là mở tab mới hoặc chuyển tới tab đã có của nó; tab đang xem nổi bật, mỗi tab có nút đóng, nút + quay về danh sách bảng để mở bảng khác. Tab nhớ cả database của nó, kể cả file SQLite.
- **Notify: dùng kênh trên server khác**: nút "Dùng trên server khác…" (cho cả app hoặc từng kênh) cài davish-notify và chép các kênh đã chọn sang những server được chọn trong một bước, file chỉ user đăng nhập đọc được; kênh trùng tên ở server đích được hỏi trước khi thay.
- **App mới: Bot thông báo (Notify)**: gửi tin tới Telegram, Zalo Bot, Discord, WeCom (WeChat công việc), ntfy hay một webhook từ cron job và deploy trên server. Davish cài một script nhỏ (`davish-notify`, chỉ cần sh và curl, không chạy nền) và một file cấu hình mỗi kênh chỉ user đọc được; app có logo từng kênh, hướng dẫn lấy token, nút Gửi thử, lệnh sẵn để dán vào cron, và gỡ sạch những gì nó đã ghi.
- **Terminal: chọn shell trên máy này** (#712): nút + liệt kê các shell trên máy thay vì chỉ một shell được đoán: trên macOS/Linux là shell của bạn và các shell trong /etc/shells; trên Windows là PowerShell, Windows PowerShell, Command Prompt, Git Bash và từng bản WSL (chỉ hỏi WSL khi mở menu). Shell chọn lần trước được nhớ cho "Tab trên máy này".
- **Files: kéo file sang cửa sổ Files khác** (#557): thả vào cửa sổ Files thứ hai (hoặc lên một thư mục trong đó) thì chuyển file tới thư mục đó, hỏi trước như khi kéo vào thư mục; cửa sổ của server khác thì chép sang. Cửa sổ đích sáng viền trong lúc kéo.
- **Files: icon riêng cho thư mục hệ thống**: trong sidebar, /etc, /var/log, /opt và /tmp có icon riêng (cấu hình, nhật ký, gói phần mềm, tạm) thay vì cùng một hình thư mục, dễ nhìn hơn như sidebar của macOS.
- **Tài khoản: tên và ảnh theo tài khoản davish.app**: khi đã đăng nhập, tên và ảnh trong Cài đặt → Tài khoản (và màn hình khóa) là của tài khoản davish.app, giống nhau trên web, desktop và điện thoại; đổi ở đâu thì lần đổi sau cùng thắng. Đổi trong app thì ảnh và tên lên tài khoản (ảnh hiện cạnh bình luận và trên hồ sơ công khai ở davish.app); chưa đăng nhập thì vẫn chỉ nằm trên máy.

### Sửa
- **Cột server bên trái: dòng đang chọn bo góc, chấm trạng thái một màu** (#777): nền xanh của server đang chọn giờ bo góc như các mục menu (QuickSwitch và hai ô trong Database cũng vậy), và chấm trạng thái không còn vòng xám bao quanh.
- **Terminal: đồ thị braille trong btop, bmon vẽ đều** (#779): các chấm braille giờ khớp đúng từng ô terminal ở mọi cỡ chữ, không còn khe ngang giữa các dòng hay chấm to nhỏ lệch nhau. Cảm ơn @veneamin-hermes.
- **Terminal: tab hiện đúng thư mục khi chạy script**: chạy một script từ biểu tượng trên desktop (hay một lệnh Davish gõ kèm thư mục) thì tab đổi ngay sang thư mục của script, thay vì giữ thư mục cũ tới khi chạy xong.
- **Davish Access và Người dùng: gỡ quyền thư mục không để lại ACL rỗng**: trước đây thư mục vốn không có ACL mặc định vẫn còn một ACL mặc định rỗng sau khi gỡ, khiến file tạo sau theo ACL đó thay vì umask. Giờ Davish xóa phần rỗng đó, nhưng chỉ khi việc xóa không làm rộng quyền của ai (mask người khác đã thu hẹp thì giữ nguyên).
- **Files: thư mục đầy vẫn chuột phải được vào chỗ trống**: cuối danh sách luôn chừa hai hàng trống, nên thư mục nhiều mục như `/dev` vẫn mở được menu Thư mục mới, Tệp mới.
- **Davish Access: hộp Thêm tài khoản nói vì sao chưa tạo**: tên hay thư mục không hợp lệ (như thư mục trong `/root`) trước đây chỉ báo "Thông tin chưa hợp lệ" phía sau hộp thoại, nên bấm Tạo như không có gì xảy ra. Giờ lỗi hiện ngay trong hộp, nói rõ sai ở đâu và nên làm gì; tên gõ chữ hoa được đổi sang chữ thường.
- **Monitor: hộp README của server có nút Đóng**: trước đây chỉ đóng được bằng đèn đỏ nhỏ ở góc hoặc phím Esc.
- **Xem thử: video nói rõ bản xem thử không có video thật**: mở một video trong bản xem thử (dữ liệu mẫu) trước đây báo hệ thống thiếu bộ giải mã; giờ Xem ảnh nói file mẫu chỉ có tên và cần kết nối server để phát.
- **Monitor: GPU không báo số liệu thì nói rõ driver nào** (#759): card chạy driver như nouveau chỉ có nhiệt độ; thay vì chỉ hiện "—" cho mức dùng và bộ nhớ, Monitor ghi rằng driver đó không báo các số này. Cảm ơn @veneamin-hermes.
- **Terminal: nút Mở lại sau khi mất kết nối bấm được** (#758): thanh "mất kết nối" bị các dòng terminal đè lên nên bấm không ăn; mở lại thì dấu nhắc mới hiện ngay, và dòng "Đang chờ kết nối server" là thanh trạng thái tự biến mất khi server trả lời, không còn nằm lại trong lịch sử. Cảm ơn @veneamin-hermes.
- **Linux: laptop có hai GPU (Intel/AMD cùng NVIDIA) dùng GPU để vẽ** (#185): trước đây máy có driver NVIDIA độc quyền luôn tắt GPU cho giao diện, kể cả laptop vẽ màn hình bằng GPU tích hợp; giờ những máy đó bật GPU (kèm WEBKIT_DISABLE_DMABUF_RENDERER=1), nhanh và mượt hơn hẳn. Máy chỉ có NVIDIA vẫn như cũ; DAVISH_WEBVIEW_GPU vẫn ghi đè được. Cảm ơn @uwascan đã thử.
- **Điện thoại: nút chọn trong Cài đặt không còn xuống hai hàng**: các lựa chọn (như Tự khóa: Không, 5 phút … 1 giờ) chia đều một hàng; ngôn ngữ nào nhãn không vừa thì thành menu thả xuống như iOS. Trong Thiết bị, "Đã đăng xuất" thành nhãn nhỏ cạnh tên máy thay vì một cột bị bẻ ba dòng.
- **Điện thoại: Khóa app nằm ngay trong Cài đặt → Bảo mật**: bật khóa, Khóa ngay, tự khóa, đổi mật khẩu và tắt khóa giờ ở Bảo mật, cạnh Face ID / vân tay trước hành động phá hủy, thay vì một nút dẫn sang Tài khoản.
- **Điện thoại: mở khóa bằng Face ID / vân tay sau khi app bị tắt**: trước đây Face ID chỉ hiện nếu mật khẩu khóa đã được nhập trong lần chạy đó, nên khi iOS hay Android tắt app chạy nền, mở lại chỉ còn ô mật khẩu. Giờ khóa dữ liệu được giữ trong Keychain (iPhone) hoặc Keystore (Android), chỉ đọc ra sau khi Face ID hoặc vân tay đạt, chỉ trên máy đó; thêm khuôn mặt hoặc vân tay mới thì phải nhập mật khẩu một lần.
- **Notify: chạy dòng lệnh mẫu trong Terminal**: trong Cách dùng, dòng lệnh gửi tin có nút Terminal gõ sẵn lệnh vào một tab (bạn đọc rồi bấm Enter); ô lệnh luôn rộng bằng nhau, dòng dài xuống dòng ở khoảng trắng và tối đa ba dòng; ở cửa sổ hẹp, các nút của kênh xuống dưới tên thay vì đè lên.
- **Widget đặt theo nửa hàng, thả đâu nằm đó** (#732): widget có chiều cao lẻ không còn để lại dải trống nửa hàng bên dưới, khoảng trống vừa chỗ là đặt được thêm widget; thả widget thì nó nằm đúng chỗ tay chỉ, widget bên dưới nhường xuống vừa đủ; nút + làm widget cao lên tại chỗ thay vì đẩy nó sang cột khác.
- **Terminal: giữ câu giải thích khi server từ chối mở shell**: với server như github.com (trả lời bằng một câu thay vì mở shell), câu đó đôi khi bị mất và chỉ còn "cannot start the shell"; giờ Davish đọc xong câu đó rồi mới đóng phiên.
- **Docker: chấm vàng khi container không khỏe**: container vẫn chạy nhưng health check báo unhealthy giờ có chấm vàng thay vì xanh, trong danh sách, thẻ stack, chi tiết và màu của cả nhóm compose.
- **Terminal: tab không còn nhảy chỗ, kéo để đổi thứ tự**: thanh tiến trình deploy (có nút Dừng) nằm nổi bên phải thay vì chen vào hàng tab, nên hàng tab đứng yên khi đổi tab; tab kéo sang trái/phải được để đổi thứ tự, các tab khác trượt nhường chỗ.
- **Widget Docker và Services**: hàng chấm container thẳng hàng với thanh của Services thay vì lệch xuống khi có "+N"; trạng thái Services tiếng Việt ngắn lại ("Đều chạy") để không bị cắt.
- **Hộp thoại có nút đóng đỏ**: mọi hộp thoại (như Tạo nhóm trong Davish Access) có thanh tiêu đề như cửa sổ, nút đóng đỏ bên trái, không còn form chỉ có nút xác nhận mà không thấy cách thoát (Esc vẫn đóng như trước). Tiền tố davish-g- không còn bị bẻ xuống dòng.
- **Ô nhập nhiều dòng giống macOS**: mọi ô nhiều dòng trong app có viền, bo góc, nền và vòng sáng khi đang gõ như ô nhập một dòng, thay vì khung vuông mặc định của trình duyệt.
- **Docker: mở thư mục gắn và thư mục dự án**: trong chi tiết container, đường dẫn thư mục gắn và thư mục dự án compose là link mở thẳng trong Files, kèm nút Mở file compose.
- **Điện thoại: Monitor cuộn được**: trang Tổng quan không cuộn dọc được mà lại bị kéo ngang; giờ cuộn dọc bình thường. Thẻ Ổ đĩa thành các ô theo phân vùng (dung lượng còn trống, thanh đã dùng, hệ thống file và tổng dung lượng, chip Docker), thẻ Mạng xếp địa chỉ dưới tên; thanh 1p/5p/15p không còn dính sát đường kẻ.
- **Tài khoản: loại hệ điều hành không hiện trên davish.app khi chưa bật đồng bộ**: công tắc bật được nhưng Davish chỉ ghi các lần kết nối khi đã bật đồng bộ, nên trang thiết bị trên davish.app trống mà không báo gì. Giờ chỉ cần đăng nhập và bật công tắc: server đang kết nối được tính ngay, không cần bật đồng bộ.
- **Ổ đĩa: cài smartmontools ngay trong app**: khi server chưa có smartctl, mục Sức khỏe ổ cứng hiện lệnh cài đúng cho bản Linux đó và nút Chạy trong Terminal (Davish không tự chạy lệnh cần sudo), rồi Kiểm tra lại.
- **Điện thoại: ô tìm kiếm**: trong các app có thanh chip (Ổ đĩa, Dịch vụ, Docker…) ô tìm chiếm cả hàng thay vì chỉ một nửa khi không có nút nào bên cạnh.
- **Điện thoại: nhận server và khóa bằng mã QR khi đã có server** (#706): máy quét trước chỉ có ở màn chào mừng; giờ có "Quét từ máy tính" trong ngăn chọn server và Cài đặt → Chung, còn ô chọn khóa khi sửa server có "Nhận từ máy tính" để nhận khóa gửi từ máy tính và dùng luôn cho server đó.
- **Nút cuối hộp thoại trên máy tính**: nhãn nút không còn bị bẻ đôi ("Save and / connect", "Delete / server"); khi một ngôn ngữ không đủ chỗ trên một hàng, cả nút xuống hàng. Trong Sửa server, Hủy, Lưu và Lưu và kết nối luôn đứng cùng nhau bên phải, Xóa server nhường lên hàng trên khi chật.
- **Điện thoại: sắp xếp màn hình chính**: chạm vào chỗ trống để xong, không còn nút Xong; nút + Widget nhỏ lại; widget kéo sang trang khác được như app (giữ ở mép màn hình để lật trang), trang chỉ có widget vẫn được giữ.
- **Điện thoại: hộp thoại cập nhật**: trên iPhone, hộp thoại nói rõ Apple không cho app tự cài bản mới và nút chính tải thẳng file .ipa để cài đè; trên điện thoại các nút xếp dọc, rộng hết khung, thay vì ba nút chen một hàng với chữ xuống dòng.
- **Điện thoại: màn hình chính khi sắp xếp**: nhấn giữ để sắp xếp không còn đẩy hàng app cuối sang trang sau (4×4 thành 3×4); nút + Widget và Xong nằm đè lên thanh trên cùng như trên iPhone.
- **Điện thoại: Database**: danh sách bảng không còn bị kéo ngang cả khung, tên dài xuống dòng và số dòng, dung lượng nằm ở dòng dưới; bảng dữ liệu mỗi lần vuốt chỉ cuộn theo một hướng; kính lúp và nút làm mới lên cùng hàng với tên, các nút thao tác chia đều hàng dưới.
- **Điện thoại: cuộn mượt hơn trong mọi app**: màn hình chính (luôn nằm dưới các app) giữ một bộ nghe chạm trên cả cửa sổ khiến iOS phải chờ JavaScript trước mỗi lần cuộn; giờ nó chỉ nghe trong màn hình chính.
- **Điện thoại: nút cuối hộp thoại**: hộp thoại có từ ba nút trở lên (như Sửa server) xếp nút dọc, rộng hết khung, nút chính trên cùng, thay vì chen một hàng với chữ xuống dòng; thẻ mở khóa đồng bộ cũng vậy: Mở khóa một hàng, hai liên kết dưới nó.

## [1.20.0] - 2026-12-29

### Thêm
- **Ổ đĩa: sức khỏe ổ cứng (S.M.A.R.T.)** (#704): mục mới trong app Ổ đĩa liệt kê các ổ vật lý với model, dung lượng, loại (HDD, SSD SATA, SSD NVMe), kết luận sức khỏe và nhiệt độ; chọn một ổ để xem bảng thuộc tính như `smartctl -A`, hoặc nhật ký sức khỏe của ổ NVMe. Chỉ đọc bằng `smartctl -a` (cần smartmontools và quyền root), không đánh thức ổ đang ngủ.
- **Ổ đĩa: bản đồ dung lượng** (#707, cảm ơn @veneamin-hermes): tab Bản đồ cạnh Thư mục và File lớn vẽ thư mục thành các ô theo kích thước, bấm để vào trong; phần chưa đo được và phần bị gộp hiện rõ, không bị giấu.
- **Chạy lệnh trên nhiều server: chọn được cả server chưa kết nối** (#710, cảm ơn @veneamin-hermes): Davish kết nối trước rồi mới chạy; server không vào được thì được bỏ qua và báo tên.
- **Tất cả server: sửa mà không phải kết nối** (#711, cảm ơn @veneamin-hermes): form có nút Lưu riêng bên cạnh Lưu và kết nối; kéo một hay nhiều server thả vào tiêu đề nhóm để đổi nhóm; khi nhập từ ~/.ssh/config, Git remote như github.com được đánh dấu và không nhập thành server.
- **Docker: container không khỏe nói lý do** (#716, cảm ơn @veneamin-hermes): dòng cuối của healthcheck hiện ngay dưới trạng thái trong danh sách và trong khung chi tiết, kèm lệnh kiểm tra và số lần lỗi liên tiếp; thêm bộ lọc Vấn đề.
- **Widget: chỉnh chiều cao theo nửa hàng** (#677, #703, cảm ơn @veneamin-hermes): khi sắp xếp, widget Ổ đĩa và Docker có nút − và + trên đầu để cao thêm hoặc thấp đi nửa hàng (từ 1 tới 6 hàng), hiện thêm ổ đĩa hoặc hàng chấm container; thư viện vẫn chọn S/M/L khi thêm, và Davish bản cũ vẫn mở được bố cục đã chỉnh.
- **Database: PostgreSQL trong Docker** (#676): khi máy chủ không có người dùng hệ thống `postgres` và đúng một container chạy image `postgres` (hoặc `postgis`) chính thức, Database vào bằng `docker exec` với `POSTGRES_USER` của container, không cần mật khẩu: chỉ đọc: xem database, bảng và xuất bảng. Sao lưu, khôi phục, tạo và xóa database chưa dùng được ở đây. Cũng sửa việc thông báo "chạy trong container" của bản trước không bao giờ hiện.
- **Security: số liệu của fail2ban** (#672, #699, cảm ơn @veneamin-hermes): ô fail2ban cho biết số lần bị chặn và số lần thất bại jail sshd đã đếm kể từ khi fail2ban khởi động, cùng thời gian mỗi lần chặn, nên danh sách chặn trống không còn bị đọc nhầm là chưa từng chặn ai; jail chưa đếm lần thất bại nào trong khi nhật ký có thì app nhắc kiểm tra journalmatch.
- **Davish Access: duyệt gộp và báo khi có người vào** (ADR 0054, bước 4): Duyệt yêu cầu liệt kê các yêu cầu đang chờ (người, nhóm, server, tài khoản, lý do); chọn những người đã so số rồi duyệt một lần, một lần quét vân tay cho mỗi server, mỗi người vẫn nhận chứng chỉ riêng. Khi đang kết nối tới server có chứng chỉ cấp trong ngày, Davish đọc log sshd mỗi phút và báo ai vừa vào, lúc nào, từ đâu, kèm nút Thu hồi; chỉ báo được khi đang kết nối tới server đó, và các lần đọc này không ghi vào Nhật ký lệnh.
- **Tài khoản: hiện loại hệ điều hành trên davish.app** (mặc định tắt): công tắc mới dưới danh sách thiết bị cho trang tài khoản trên davish.app hiện thiết bị này đã kết nối những loại hệ điều hành nào (Ubuntu, Linux, Windows…). Khi bật, davish.app đọc được các loại đó, không có tên server, địa chỉ, số lượng hay thời gian. Bật riêng trên từng thiết bị; tắt đi thì danh sách được gỡ khỏi davish.app.
- **Tài khoản: mỗi thiết bị đã kết nối server nào**: Cài đặt → Tài khoản liệt kê dưới từng thiết bị các server nó kết nối gần nhất, kèm logo hệ điều hành (Ubuntu, Debian, Windows…) và bao lâu trước. Tên được che cho tới khi bấm Hiện tên server. Danh sách mã hóa đầu cuối, davish.app không đọc được. Mỗi thiết bị cần bản này, và danh sách bắt đầu từ lần kết nối kế tiếp.
- **Link davish:// mở thẳng Davish**: link `davish://join#…` (và `davish://access#…`) mở Davish trên macOS, Windows (bản cài), Linux (bản .deb và `install-desktop.sh`), Android và iPhone, vào thẳng app Quyền truy cập với lời mời hoặc yêu cầu đã điền sẵn ở đúng mục; vẫn phải đọc và bấm chấp nhận như khi dán. Trên desktop, mở Davish lần thứ hai thì chuyển sang cửa sổ đang mở thay vì chạy thêm một bản.
- **Davish Access: mời vào nhóm bằng link hoặc QR** (ADR 0054, bước 3): mời một người vào nhóm truy cập bằng link `davish.app/join#…` (gửi email, chat) hoặc mã QR; link không chứa mật khẩu, khóa hay thông tin server, dùng một lần. Người được mời bấm Tham gia, chủ server so 12 số an toàn với họ qua kênh khác rồi mới cho vào nhóm; tạo tài khoản cho họ trên từng server thì lời mời server được gửi qua tài khoản davish.app.
- **Davish Access: nhóm truy cập trong app** (ADR 0054, bước 2): thẻ Nhóm truy cập trong Server này để tạo nhóm, thiết lập nhóm lên server khác, đổi thư mục của nhóm (hộp xác nhận ghi rõ thư mục cho thêm, lấy lại và thành viên bị ảnh hưởng) và gỡ nhóm; khi thêm tài khoản truy cập có thể chọn nhóm.
- **Davish Access: nhóm quyền trên server** (ADR 0054, bước 1): một nhóm Linux `davish-g-<tên>` giữ quyền đọc các thư mục cho cả nhóm, mỗi thành viên vẫn là một user riêng; gỡ nhóm chỉ lấy lại đúng quyền của nhóm trên các thư mục đã ghi. Giao diện ở bước sau.
- **Gửi khóa SSH sang điện thoại bằng mã QR** (ADR 0053): Khóa SSH → chọn khóa → **Gửi sang điện thoại** hiện mã QR không chứa khóa; điện thoại quét trong Khóa SSH → Trên máy này, rồi hiện 6 số để bạn gõ trên máy tính. Chỉ khi số khớp, khóa mới được mã hóa riêng cho đúng điện thoại đó và đi qua davish.app (davish.app không đọc được). Có thiết bị thứ hai quét cùng mã thì dừng và không gửi gì; sai 3 lần hoặc quá 3 phút cũng dừng.
- **Điện thoại: hướng dẫn kết nối ngay trên màn hình chào**: dưới nút Quét từ máy tính có dòng mở trang hướng dẫn trên davish.app, từng bước có ảnh: nhận server từ máy tính, tạo khóa trên điện thoại, đưa khóa lên server và đăng nhập. Nút Quét không còn đè lên chữ cuối màn hình.
- **Android: bản build cho F-Droid** (#678): mỗi bản phát hành có thêm `Davish-…-fdroid.apk`, cùng app đó nhưng không tự kiểm tra cập nhật và không xin quyền cài ứng dụng, vì F-Droid lo việc cập nhật. F-Droid build từ mã nguồn ra đúng file này, nên có thể phát hành Davish với chữ ký của dự án. Davish chưa có trong kho chính của F-Droid.

### Sửa
- **Server FreeBSD có logo FreeBSD** (#709, cảm ơn @veneamin-hermes) trong các danh sách server.
- **Cột server hiện nhãn và màu của server** (#714, cảm ơn @veneamin-hermes), như danh sách và menu.
- **Điện thoại: hàng icon cuối không còn bị cắt**: màn hình chính đo số hàng vừa với chiều cao máy; app không vừa chuyển sang trang kế tiếp thay vì bị cắt nửa phía trên Dock (máy thấp như iPhone SE, hoặc chữ hệ thống to). Thứ tự đã sắp xếp giữ nguyên, và các hàng giãn đều cho vừa trang thay vì để trống một khoảng dưới hàng cuối; lề trái phải đều nhau; khi chỉ có một trang, lưới dùng luôn chỗ của hàng chấm trang nên 4 hàng vẫn vừa trên màn hình thấp hơn.
- **Gói: không còn ghi "cần root" khi đăng nhập bằng root** (#708, cảm ơn @veneamin-hermes).
- **Dock: ô server hiện ba chữ cái đầu tên** (#717, cảm ơn @veneamin-hermes), thay vì hai.
- **Kết nối: known_hosts của OpenSSH hiện lệnh gỡ**: khi `known_hosts` của OpenSSH giữ khóa khác cho host, hộp lỗi hiện đúng lệnh `ssh-keygen -R` để chọn và sao chép, kèm host, cổng nếu khác 22, và đường dẫn file. Hộp thoại cũng ghi rằng trên Windows lệnh chạy trong PowerShell hoặc Command Prompt. Khóa bị OpenSSH đánh `@revoked` thì không đưa lệnh gỡ. Ô báo lỗi vẫn không chứa host, tên user hay đường dẫn.
- **Điện thoại: số liệu trên thanh đầu thẳng hàng**: RAM kiểu "3,8 GB" không còn xuống dòng và đẩy chữ RAM thấp hơn CPU, Disk; tên server nhường chỗ bằng dấu "…". Widget Ổ đĩa nhỏ trên điện thoại cũng không còn để "431 GB" đè lên vòng phần trăm.
- **Điện thoại: server nhận từ máy tính không có khóa dùng được** (#668, cảm ơn @veneamin-hermes): form server trên điện thoại không còn chế độ “tự động” (điện thoại không có agent SSH hay ~/.ssh); chọn một khóa trên điện thoại, nhập file khóa hoặc dán khóa ngay trong form. Server nhận từ máy tính đang để “tự động” sẽ được chuyển sang chọn khóa, kèm dòng giải thích.
- **Widget báo đúng khi không kết nối được** (#668): thay vì “Đang chờ số liệu đầu tiên” mãi, widget ghi đang kết nối, chưa kết nối, hoặc không kết nối được kèm mã lỗi; trên điện thoại, khi mạng thay đổi, server lỗi vì mạng tự thử kết nối lại.
- **Database: PostgreSQL hoặc MySQL chạy trong Docker** (#676, cảm ơn @veneamin-hermes): khi server không có user hệ thống `postgres`/`mysql` mà cổng database vẫn đang mở, app nói rõ database chạy trong container và gợi ý `docker exec`, thay vì bảo cần root và đưa ra lệnh client không chạy được.
- **Security: không đọc được log sshd mà không có nút sudo** (#674, cảm ơn @veneamin-hermes): nút đọc bằng sudo giờ nằm ngay cạnh thông báo thiếu log ở Đăng nhập lỗi, Người dùng, Đăng nhập thành công và Tổng quan, chỉ hiện khi tài khoản dùng được sudo.
- **Ports: đọc lại bằng root** (#675, cảm ơn @veneamin-hermes): khi không có root, cổng của người dùng khác không có tên tiến trình và ufw không trả lời; giờ có nút đọc lại bằng sudo ngay chỗ báo thiếu, hỏi mật khẩu một lần cho cả phiên.
- **Nhập file setup mã hóa đứng ở màn hình passphrase**: Preview thành công, nhưng các danh sách trống (khi Merge thì không xoá gì) tới dưới dạng JSON `null`, hộp thoại lỗi khi đọc độ dài, nên không hiện preview và cũng không báo lỗi.
- **Disk: dọn dẹp bớt rủi ro** (#680, cảm ơn @veneamin-hermes): ~/.cache giữ lại model đã tải và trình duyệt để test (huggingface, torch, whisper, puppeteer, ms-playwright, selenium) và được đánh dấu nguy hiểm; image Docker tách làm hai dòng, image treo (`docker image prune -f`) và image không container nào dùng (`prune -a`, đánh dấu nguy hiểm, liệt kê trước từng image); dòng xóa volume ẩn khi chỉ được dưới 500 MB; dọn journal giữ 500 MB thay vì 100 MB.
- **Điện thoại: màn hình quét khi nhận khóa** ghi đúng việc đang làm (Nhận khóa từ máy tính, mở Khóa SSH trên máy tính) thay vì hướng dẫn gửi server từ All servers.
- **Connect all: "Chưa lưu mật khẩu hay passphrase" với server đã lưu** (#666, cảm ơn @veneamin-hermes): trên Windows, agent SSH chỉ phục vụ một kết nối mỗi lúc nên khi kết nối nhiều server cùng lúc, Davish chờ agent thay vì báo thiếu passphrase; nếu agent vẫn không trả lời, lỗi nói đúng là agent không trả lời.
- **Cập nhật tất cả không cài kernel mới**: nút dùng `apt-get upgrade --with-new-pkgs`, nên gói mới mà bản nâng cấp cần (như kernel) được cài thay vì bị giữ lại trong khi app báo thành công. Lệnh không gỡ gói nào; Fleet cũng vậy.
- **Điện thoại: Cài đặt**: trang Bàn phím không còn trượt ngang, dấu − và + của các ô tăng giảm nằm giữa nút, và ảnh hồ sơ có nút máy ảnh để biết là chạm vào để đổi ảnh.

### Đổi
- **Icon app: đèn đỏ, xanh lá, vàng**: ba đèn trên icon Davish (desktop, Android, iOS) giờ là đỏ, xanh lá và vàng thay vì trắng, xanh lá, trắng.
- **Điện thoại: tab Terminal trong ngăn kéo**: dải tab nhỏ thay bằng một nút hiện thư mục của tab đang mở và số tab; chạm vào thì ngăn kéo bên trái liệt kê các tab (thư mục, server, một chấm trạng thái), có nút đóng từng tab luôn hiện và nút Tab mới. Back hoặc chạm ra ngoài thì đóng.
- **Dock: bấm lần nữa để ẩn app**: bấm biểu tượng của app đang ở trước nhất thì thu nhỏ các cửa sổ của nó trên server này; bấm lại thì chúng hiện lại như cũ. App khác vẫn được mở hoặc đưa lên trước như trước. Launchpad và Spotlight chỉ mở.


## [1.19.1] - 2026-12-28

### Sửa
- **Điện thoại: ô nhập chữ tối thiểu 16px**: mọi ô nhập, ô văn bản và ô chọn trên điện thoại có cỡ chữ ít nhất 16px, nên iPhone không phóng to khi chạm vào, kể cả nếu WebView bỏ qua giới hạn phóng to.
- **Điện thoại: giao diện bị phóng to**: iPhone tự phóng to khi chạm vào một ô nhập chữ nhỏ và không thu lại, làm khuất mép màn hình. App điện thoại không còn phóng to, kể cả khi chụm hai ngón; cỡ chữ chỉnh trong Cài đặt.
- **iPhone: app mở ra chỉ có màn hình đen**: WebView đọc nhầm cả thư mục giao diện thay vì `index.html` ở lần tải đầu, nên bản IPA 1.19.0 không hiện gì trên iPhone thật.

## [1.19.0] - 2026-12-27

### Thêm
- **Davish Access: quyền vào server có hạn giờ, chỉ xem, bằng chứng chỉ SSH** (ADR 0051): app mới cho một người (intern, người làm thuê) một tài khoản Linux trên server mà chỉ chứng chỉ ngắn hạn mở được, do máy bạn ký sau khi so mã an toàn, sống 1 đến 8 giờ, không cần đưa mật khẩu hay khóa nào. Server chỉ thêm một file cho sshd, một user không sudo, quyền đọc các thư mục bạn chọn; Davish liệt kê trước những gì tài khoản đó vốn đọc được, kiểm tra đăng nhập của chính bạn trước và sau khi đổi sshd (server tự hoàn tác nếu Davish không xác nhận), thu hồi khi cần, và cho xem ai đã vào. Yêu cầu và chứng chỉ trao bằng mã QR, hoặc qua davish.app khi cả hai đã đăng nhập, mã hóa đầu-cuối. Mô hình đe dọa ở docs/access-spec.md.
- **Gửi danh sách máy chủ sang điện thoại bằng mã QR**: All servers → **Gửi sang điện thoại** hiện mã chứa các máy chủ đang liệt kê và các máy nhảy chúng cần; app điện thoại quét (từ All servers, hoặc ngay màn hình đầu) là có. Mã không chứa mật khẩu, passphrase, khóa, đường dẫn file khóa, ProxyCommand hay ghi chú: trên điện thoại bạn đăng nhập bằng khóa tạo hoặc nhập ở đó, hoặc bằng mật khẩu. Hộp thoại nói rõ mã để lộ gì: tên, địa chỉ và user.
- **Wake-on-LAN**: All servers có nút **Wake** cho server đang không kết nối. Davish ghi nhớ địa chỉ MAC của server khi nó kết nối (chỉ đọc, của card mạng theo tuyến mặc định) rồi phát gói đánh thức từ máy tính hoặc điện thoại; gói chỉ tới được server trong cùng mạng. Không có trên iPhone, vì Apple chỉ cho phát broadcast khi có quyền đặc biệt.
- **Davish trên Android và iPhone (bản xem trước)** (#591–#605): mỗi bản phát hành có thêm file APK ký bằng khóa của dự án, cho Android 8 trở lên. Cùng mã Go và các app như bản desktop, sắp xếp lại cho điện thoại: màn hình chính kính mờ cho mỗi server với widget trực tiếp, Dock bốn app tự chọn trong Settings → Appearance, danh sách server trong ngăn kéo từ mép, mở một app toàn màn hình kèm nút Back của Android, hàng phím phụ (Esc, Tab, Ctrl, mũi tên, `|`, `~`) trên Terminal, và Settings dạng danh sách. Mật khẩu đã lưu được mã hóa bằng khóa trong Android Keystore, khóa app mở bằng vân tay và tự khóa sau khi nằm nền quá lâu, nhập được khóa riêng từ file trên điện thoại. Tự kết nối lại khi quay về từ nền, kiểm tra cập nhật như bản desktop và cài APK mới qua trình cài đặt của Android, thanh trạng thái theo giao diện sáng/tối, vuốt ngang để đổi server, nhận văn bản chia sẻ từ app khác vào dấu nhắc Terminal (gõ sẵn, không chạy), giữ tab Terminal trong tmux để rớt mạng vẫn còn việc đang chạy, hàng phím phụ có Alt, chạm đúp khóa Ctrl/Alt và tự sắp được, có phím Dán và phím tăng giảm cỡ chữ, mở lệnh đã lưu từ hàng phím, phím tắt Terminal trên icon, kéo danh sách xuống để làm mới, rung nhẹ khi xác nhận hành động phá hủy, duyệt Files và sửa nhanh file nhỏ với nút Lưu, có Security (đăng nhập lỗi, phiên đang mở, luật ufw và gỡ chặn fail2ban) và Web server (kiểm tra và reload Nginx, Apache, Caddy, bật tắt site), có Nhật ký lệnh, duyệt cơ sở dữ liệu (MySQL/MariaDB, PostgreSQL, MongoDB, SQLite) theo kiểu danh sách rồi từng bảng, lưu file tải về qua bảng chia sẻ, tải lên file chọn trên điện thoại và file chia sẻ từ app khác (trên iPhone, Davish trong bảng chia sẻ giữ file tới khi bạn mở app) vào thư mục bạn chọn, mở trang web của server ngay trong app Browser của Davish qua SSH (cả nút Mở trong trình duyệt của Ports), nhận phím tắt của các app từ bàn phím rời (⌘/Ctrl+1…9 chọn server, ⌘/Ctrl+M về màn hình chính), nhường màn hình cho Terminal khi xoay ngang và đang mở bàn phím, giữ số liệu lần cuối của từng server trên điện thoại và hiện kèm thời điểm khi mất mạng hoặc server chưa kết nối (có mạng lại thì tự kết nối, không báo lỗi khi đang không có mạng), hiện cảnh báo thành thông báo của điện thoại khi chạy nền, chạm vào thì mở đúng server và thứ cảnh báo nói tới, như log của dịch vụ lỗi (trên Android app tiếp tục theo dõi kèm một thông báo thường trực, tắt được trong Settings → Alerts; không ghi tên server khi bật khóa app), có thể hỏi vân tay hoặc Face ID trước hành động phá hủy, dàn danh sách và chi tiết cạnh nhau trên máy tính bảng hoặc khi xoay ngang, có phím tắt Terminal và widget màn hình khóa trên iPhone, chia sẻ trạng thái server thành ảnh (không có host hay địa chỉ), đồng bộ với tài khoản davish.app như bản desktop, và widget màn hình chính hiện trạng thái server lần cuối, dạng danh sách hoặc mỗi widget một server (ẩn khi bật khóa app). Không có trên Google Play. **Trên iPhone** (iOS 16 trở lên) cùng app đó được build từ mã nguồn: mỗi bản phát hành có file IPA chưa ký để bạn ký bằng Apple ID của mình trong công cụ sideload, hoặc build bằng Xcode; mật khẩu nằm trong Keychain, mở khóa bằng Face ID, có cùng widget màn hình chính, và Siri hoặc app Phím tắt trả lời "Trạng thái server trong Davish" bằng trạng thái app thấy lần cuối (chỉ đọc: không chạy gì trên server, không kết nối; phải mở khóa điện thoại, và khi bật khóa app thì Siri chỉ nhắc mở Davish).
- **Web server kiểm tra và reload Apache, Caddy** (#278): nút kiểm tra cấu hình (`apache2ctl -t`, `apachectl -t`, `caddy validate`) và reload sau khi kiểm tra đạt, hiện lệnh trong hộp xác nhận trước; lỗi chỉ ra file và dòng, không reload. Trên Debian và Ubuntu bật/tắt được site Apache bằng link trong `sites-enabled`, tắt chỉ xóa đúng link đó.
- **Trợ lý AI trong Davish**: app mới trên Launchpad để hỏi về máy chủ đang mở bằng lời của bạn ("vì sao chậm?", "cái gì làm đầy ổ đĩa?"). Davish chạy Claude Code đã cài và đăng nhập trên máy bạn, không cần khóa API; agent chỉ đọc được máy chủ này qua các công cụ chỉ đọc của Davish, không có shell, không đọc hay ghi file, không dùng cài đặt của bạn và không lưu phiên. Mỗi bước agent đọc gì hiện ngay trong câu trả lời, lệnh có trong Nhật ký lệnh; lệnh một dòng trong câu trả lời có nút Chạy trong Terminal (gõ sẵn, bạn tự nhấn Enter). Những gì công cụ đọc được đi tới nhà cung cấp AI của Claude Code và tính vào gói của bạn; Davish không tự gửi gì.
- **Widget Máy chủ**: widget mới liệt kê mọi server theo thứ tự của menu, mỗi server có logo hệ điều hành của nó và chấm kết nối, server đang dùng có viền. Bấm để chuyển server; server còn lại mở trong hộp chuyển máy chủ. Cỡ nhỏ là một hàng logo, cỡ vừa có tên. Không đọc gì từ server.

### Đổi
- **Cột máy chủ thành ngăn kéo ở mép màn hình**: thay cột chấm luôn nằm đó, giờ chỉ còn một tay nắm nhỏ (có chấm cam khi có cảnh báo chưa đọc); bấm vào thì danh sách server trượt ra liền với tay nắm, bấm lần nữa, bấm ra ngoài hoặc Esc thì cất vào. Kéo tay nắm lên xuống hoặc sang mép phải, vị trí được nhớ; Dock bên trái thì tay nắm mặc định ở mép phải. Danh sách cao vừa số server, dòng server đang xem được tô rõ, không còn tooltip đè lên tên. Cột chỉ được tải khi bật.
- **Mở thêm tab Terminal khi server đã đủ phiên**: server chỉ cho một số phiên trên mỗi kết nối (`MaxSessions` của sshd, mặc định 10). Trước đây tab mới báo "không mở được phiên" như mất kết nối; giờ Davish báo đúng lý do và hiện danh sách tab Terminal đang mở trên server đó (mọi cửa sổ) để đóng bớt, đóng xong thì tab mới tự mở. Logs và các app khác cũng báo đúng lỗi này.
- **Ô máy chủ trên Dock** giờ hiện logo hệ điều hành của server đang dùng kèm nhãn nhỏ hai chữ đầu tên ở góc, thay vì icon giống hệt app Tất cả server. Nhấp phải chọn **Bỏ khỏi Dock**, hoặc tắt trong Cài đặt → Dock; menu máy chủ và phím tắt vẫn chuyển được server.

### Sửa
- **Database không còn liệt kê file nội bộ của Podman là cơ sở dữ liệu SQLite**: lúc tìm, bỏ qua kho của Podman (`/var/lib/containers`, `~/.local/share/containers`) như đã bỏ qua của Docker.
- **Đăng nhập bằng root không còn bị gõ `sudo`** (#596): các nút trong app Packages, nút cài công cụ còn thiếu (Docker, nginx, certbot…) và lượt cập nhật gói trên nhiều server dùng lệnh không có `sudo` khi login là root, nên chạy được trên server không cài `sudo`. Cảm ơn @veneamin-hermes.
- **Cài bằng Homebrew không còn cảnh báo `postflight` is deprecated** (#583): cask dùng `postflight_steps` mới của Homebrew để gỡ cờ quarantine của app chưa ký.
- **Tất cả server giữ thứ tự bạn đã xếp** (#582): thêm kiểu xếp **Như đã xếp**, giờ là mặc định, cạnh Cảnh báo trước và Theo tên, nên server không còn nhảy lên đầu khi vừa kết nối kèm cảnh báo; thứ tự khớp menu, cột server và ⌘1…⌘9. Lựa chọn được nhớ. Cảm ơn @veneamin-hermes.
- **Widget Ổ đĩa không còn cắt phân vùng cuối, thêm cỡ Cao** (#581): cỡ vừa hiện 4 phân vùng, cỡ **Cao** mới (rộng như cũ, cao thêm một hàng) hiện 6, phần còn lại đếm ở "+n nữa". Thêm bằng **Thêm dạng cao** trong app Widget hoặc đổi cỡ lúc sửa widget. Cảm ơn @veneamin-hermes.

## [1.18.0] - 2026-12-24

### Thêm
- **Khung chi tiết trong Files**: nút **i** trên thanh công cụ (`⌘I`, `Ctrl+I` trên Windows và Linux) mở một khung cạnh danh sách, như Finder và Explorer. Với mục đang chọn, khung cho biết loại, dung lượng (của thư mục khi bật Hiện dung lượng thư mục), ngày sửa, quyền dạng `rwxr-xr-x` và bát phân, chủ và nhóm theo tên, link trỏ tới đâu và đường dẫn đầy đủ, kèm nút mở, chép đường dẫn hoặc mở menu. Phía trên, cao tối đa bằng khung, là bản xem trước: ảnh, hoặc 400 dòng đầu của file văn bản tới 256 KB; Markdown (`.md`) hiện đã định dạng, có **Mã nguồn** để xem chữ gốc, và bôi đen chép được. Cuộn khung xuống để xem chi tiết. File có tên thường chứa bí mật (`.env`, `*.pem`, `*.key`, `id_rsa`, `*credentials*` và vài tên khác) không được đọc cho tới khi bạn bấm **Hiện**, nên lỡ chọn nó lúc chia sẻ màn hình cũng không lộ gì. Kéo mép khung để đổi độ rộng. Chọn nhiều mục thì hiện số mục và tổng dung lượng; không chọn gì thì mô tả thư mục đang mở. Khung tự ẩn khi cửa sổ quá hẹp, và chỉ dùng những gì danh sách đã có, cộng tên user và nhóm đọc từ `/etc/passwd` và `/etc/group` qua SFTP và, để xem trước, chính file đang chọn.
- **Chạy trong Terminal từ Files**: chuột phải file chạy được, hoặc file `.sh`, rồi chọn **Chạy trong Terminal**. Một tab terminal mở ở thư mục của file với `./tên` gõ sẵn (`sh ./tên` khi không có quyền chạy); không có gì chạy cho tới khi bạn bấm Enter.
- **Dung lượng thư mục trong Files**: bật **Hiện dung lượng thư mục** trong Cài đặt → Files thì thư mục cũng có dung lượng ở cột Dung lượng như file; sắp xếp theo dung lượng và tổng của các mục đang chọn cũng tính cả thư mục. `≥` nghĩa là có phần bên trong không đọc được hoặc nằm trên ổ đĩa khác; `--` nghĩa là không rõ dung lượng, di chuột vào để xem lý do. Mỗi thư mục mở ra được đo bằng `du`, tối đa 30 giây, rời đi thì ngừng đo. Mặc định tắt, vì đo là phải đọc mọi thứ trong thư mục. Không có trên server chỉ có SFTP và Alpine.
- **Web server đọc được Apache và Caddy** (#278): app Nginx đổi tên thành Web server. Server có Apache (`/etc/apache2` hoặc `/etc/httpd`) hay Caddy (`/etc/caddy/Caddyfile` và các file nó `import`) thì chọn ở đầu thanh bên để xem site: tên miền, địa chỉ lắng nghe, thư mục gốc, proxy, chứng chỉ TLS và hạn, mở file trong Editor đúng dòng. Chỉ đọc qua SFTP, không chạy lệnh; bật/tắt, kiểm tra và reload vẫn chỉ cho nginx.
- **Web server đọc được OpenLiteSpeed** (#278): server có `/usr/local/lsws/conf/httpd_config.conf` thì OpenLiteSpeed có trong danh sách chọn ở thanh bên, cạnh Apache và Caddy. Mỗi virtual host hiện tên miền và địa chỉ lắng nghe (lấy từ dòng `map` của listener), thư mục gốc, ứng dụng proxy và chứng chỉ TLS, mở file cấu hình của nó trong Editor. Virtual host không listener nào trỏ tới thì hiện là tắt. Chỉ đọc qua SFTP, không chạy lệnh.
- **AI agent đọc server qua Davish (MCP)**: Cài đặt → AI agent (MCP) cho Claude Code, Codex, Cursor hoặc agent nào nói được MCP đọc các server bạn đánh dấu, qua Davish đang mở: tổng quan, tiến trình, ổ đĩa, container và log, dịch vụ và journal, site nginx, cổng, cron. Chỉ đọc, tắt mặc định, chỉ server được đánh dấu, đang kết nối và Davish không khóa; không có tool chạy lệnh tùy ý, ghi, đọc file hay sudo; mọi lệnh có trong Nhật ký lệnh. Davish không gọi nhà cung cấp AI nào và không mở cổng mạng.
- **Lọc bảng MySQL/MariaDB và PostgreSQL theo cột**: trong Database, ô lọc của SQLite giờ có cả ở bảng MySQL/MariaDB và PostgreSQL: chọn cột, gõ chữ cần tìm, giữ các dòng có cột đó chứa chữ ấy (không phân biệt hoa thường; `%` và `_` là ký tự thường). Xuất bảng (CSV, JSON, XML, SQL) theo luôn bộ lọc đang áp dụng.
- Trong Cài đặt → Thanh menu, bạn có thể chọn thêm bốn linh vật báo tải gồm Gecko (Tắc kè), TL Dragon (Rồng TL), Fox (Cáo) và Sdog (Chó).
- **Davish portable lưu dữ liệu cạnh app** (#562): trên Windows và Linux, tạo thư mục `davish-data` cạnh file chạy rồi mở lại Davish thì server và cài đặt được lưu ở đó thay vì `%AppData%` hay `~/.config`, nên một Davish đặt trong thư mục chia sẻ hiện cùng danh sách server trên mọi máy. Mật khẩu vẫn ở kho mật khẩu của từng máy, tài khoản davish.app tắt khi chạy portable, và không nên mở từ cùng thư mục trên hai máy cùng lúc. Cài đặt → Giới thiệu cho biết dữ liệu đang ở đâu.
- **Cột server bên trái** (#563): bật trong Cài đặt → Dock (tắt sẵn). Thu gọn, mỗi server là một chấm (xám chưa kết nối, xanh đã kết nối, đỏ lỗi, vàng đang kết nối) kèm số ⌘1…⌘9, có vòng quanh server đang xem và quầng sáng khi server có cảnh báo chưa đọc. Rê chuột hoặc Tab tới thì cột mở rộng đè lên màn hình nền, hiện tên và `user@host`, không cửa sổ nào bị đẩy đi. Bấm để chuyển server; nhấp phải để Sửa, Nhân bản, Kết nối hoặc Ngắt kết nối; kéo để đổi thứ tự server.
- **Nhiều cửa sổ Terminal, Files và Logs trên cùng một server** (#557): **Cửa sổ mới** (⌘N, Ctrl+N trên Windows và Linux, trong menu File hoặc menu nhấp phải của app trên Dock) mở thêm một cửa sổ của app đang dùng, đặt cạnh cửa sổ cũ để kéo ra hai nửa màn hình. Files mới mở đúng thư mục đang xem, tiện kéo thả giữa hai thư mục. Từ cửa sổ thứ hai, tiêu đề có số (Files 2) để phân biệt trong menu Window và Ctrl+Tab. Bố cục của server nhớ và mở lại đủ các cửa sổ. Bấm vào app trên Dock vẫn đưa cửa sổ trên cùng lên trước. Trong terminal trên Windows và Linux, Ctrl+N vẫn đi vào shell; dùng menu File.
- **Chuyển server bằng bàn phím và ô Máy chủ trên Dock** (#521): ⌘⇧O (Ctrl+Shift+O trên Windows và Linux, hoặc mục **Chuyển máy chủ…** trong menu View) mở ô tìm theo tên, host hoặc tag; mũi tên để chọn, Enter để chuyển, app dùng gần nhất của server đó hiện lên. Không giới hạn chín server như ⌘1…⌘9. Ô Máy chủ ở cuối Dock mở cùng ô tìm đó.
- **Bật và tắt ufw trong Security** (#325): ô ufw ở Security → Firewall có nút **Bật…** hoặc **Tắt…**. Trước khi bật, Davish kiểm tra có rule nào chắc chắn cho cổng SSH đang dùng vào không; không có thì từ chối và đề nghị thêm rule cho cổng đó. Bật đi qua Terminal (`sudo ufw enable`) để ufw tự hỏi xác nhận. Tắt hiện đúng lệnh và tác động (mọi cổng server đang nghe đều vào được, rule vẫn được giữ).
- **Thêm rule ufw trong Security** (#325): **Thêm rule…** ở Security → Firewall mở một form: hành động (Cho phép, Chặn, Từ chối, Giới hạn), cổng, dải hoặc danh sách cổng, giao thức, và địa chỉ nguồn. Davish tự dựng lệnh `ufw` từ các trường đã kiểm tra, hiện đúng lệnh và tác động trước khi chạy (rule mới đứng sau các rule hiện có, rule khớp đầu tiên quyết định). Rule chặn hoặc từ chối có thể chặn chính kết nối SSH Davish đang dùng sẽ bị từ chối.
- **Xóa rule ufw trong Security** (#325): Security → Firewall liệt kê các rule ufw đúng như lệnh đã thêm chúng (`ufw show added`), mỗi rule có nút **Xóa…**. Hộp xác nhận nói rule đó đang làm gì và việc xóa thay đổi gì, hiện đúng lệnh sẽ chạy. Rule được chọn theo nội dung chứ không theo số thứ tự (số thứ tự có thể đổi giữa lúc xem và lúc xóa). Lệnh kiểm tra rule còn trong danh sách trước khi xóa và đã mất sau khi xóa. Davish từ chối xóa rule có thể là thứ đang cho SSH vào khi không rule nào khác chắc chắn làm việc đó. Rule `route` chưa xóa được từ đây.

### Sửa
- **Terminal trên macOS gõ được các ký tự cần phím Option** (#570): với bàn phím Pháp, Đức, Tây Ban Nha và nhiều bố cục khác, `|`, `~`, `{`, `[` và `\` từng tới shell dưới dạng chuỗi Escape nên không hiện gì; giờ gõ được như trong mọi app khác. Vì vậy Option không còn là phím Meta theo mặc định: nếu bạn dùng ⌥B, ⌥F hoặc ⌥. trong shell, hãy bật Cài đặt → Terminal → **Dùng Option làm phím Meta**. ⌥← ⌥→ và ⌥⌫ vẫn như cũ.
- **GPU không đọc được chỉ số hiện "không rõ" thay vì -1**: trên server có GPU tích hợp của Intel, popup GPU ở menu bar từng ghi `-1 %`, `-1 B / -1 B` và `-1 °C`, biểu đồ tụt dưới 0. Giờ tải ghi "không rõ", dòng phụ chỉ còn tên card, biểu đồ dừng ở 0. Card thật đang rảnh vẫn hiện 0 %.
- **Linux không có GPU cuộn và kéo cửa sổ mượt hơn**: trên máy không có driver GPU (máy ảo, container), Davish tự đặt `WEBKIT_DISABLE_DMABUF_RENDERER=1` trừ khi bạn đã tự đặt. Ở đó WebKitGTK vẽ bằng CPU, và đường DMA-BUF làm cuộn danh sách, kéo cửa sổ chậm gấp 2 đến 3 lần trong lúc đo. Log có dòng `linux webview gpu` ghi lý do.

## [1.17.2] - 2026-12-21

### Thêm
- **Server FreeBSD trong Monitor** (#514): Monitor và danh sách tiến trình giờ đọc được server FreeBSD (CPU, bộ nhớ, swap, ổ đĩa, mạng, thời gian chạy, trang Thông tin), từ 9.x tới 14.x, thay vì chờ mãi số liệu đầu tiên. Terminal, Files, Cron, Keys, Git, Database và Logs cũng mở được trên FreeBSD; các app dựa vào systemd, apt, Docker hay công cụ GNU (Services, Packages, Docker, Ports, Disk, Security, Nginx, Ollama) tạm thời vẫn bị xám ở đó.

### Sửa
- **Dock đều hai bên như macOS**: dấu chấm báo app đang mở giờ nằm trong khoảng đệm phía mép màn hình, nên Dock không còn dày hơn về phía đó; ở cả bốn cạnh.
- **Tiêu đề bảng Monitor → Tiến trình và Ollama không còn lộ dòng bên dưới**: khi cuộn, các dòng hiện mờ xuyên qua hàng tiêu đề (và ở khe phía trên nó trong Ollama), như đã sửa cho Docker ở 1.17.0.
- **Cảnh báo bản vá bảo mật tự hết sau khi đã cài** (#546): khi Packages làm mới và thấy ít bản vá bảo mật hơn, hoặc không còn, thông báo trên menu bar và dấu trên Tất cả server giờ cập nhật hoặc biến mất. Trước đây chúng ở lại cho đến khi tự bỏ hoặc khởi động lại Davish.
- **Server cũ khai báo AES-GCM lại kết nối được**: OpenSSH 6.2 build với OpenSSL cũ hơn 1.0 (như trên FreeBSD 9.2) liệt kê `aes*-gcm@openssh.com` nhưng không dùng được, và cắt kết nối khi client chọn nó. Khi server ngắt lúc trao đổi khóa, Davish giờ thử lại một lần với thứ tự cipher của OpenSSH (chacha20-poly1305 và AES-CTR trước AES-GCM). Server đang kết nối được vẫn giữ thứ tự của Go.

## [1.17.1] - 2026-12-19

### Thêm
- **Nhấp chuột phải trong terminal để sao chép hoặc dán** (Windows): phần đang chọn được sao chép và bỏ chọn, khi không chọn gì thì dán từ clipboard, như trong mintty và PuTTY; menu mở bằng Ctrl hoặc Alt, và vẫn tự mở ở nơi chương trình trong tab đọc chuột (tmux, vim, mc). Mặc định bật trên Windows, tắt trên Linux nơi menu là thói quen; đổi trong Cài đặt → Terminal.
- **Vạch ngăn trong Dock** (#525): như Dock của macOS, một vạch mảnh tách các app giữ trong Dock với các app đang mở nhưng chưa giữ, nên dễ thấy icon nào sẽ biến mất khi đóng cửa sổ. Vạch chỉ hiện khi có app như vậy đang mở, và theo Dock ở mọi cạnh màn hình.
- **Ghim Dock theo từng server**: giữ một app trên Dock ở mọi server hoặc chỉ ở server đang mở, từ menu chuột phải của Dock hoặc nút + trong Launchpad; bỏ ra cũng hỏi như vậy. Các biểu tượng giữ một thứ tự chung cho mọi server, và app chỉ ghim ở một server vẫn giữ chỗ của nó ở các server khác mà không hiện ra. Launchpad đánh dấu các app chỉ ghim ở server này, và **Khôi phục Dock mặc định** áp dụng cho mọi server hoặc chỉ server này. Các app bạn đã ghim trở thành ghim ở mọi server, nên Dock của bạn vẫn như cũ.
- **Remote Desktop** (#478): server có thể lưu ở dạng **RDP**, cạnh SSH và Chỉ SFTP. Thẻ của nó mở chương trình Remote Desktop của máy (Remote Desktop Connection trên Windows, FreeRDP trên Linux) thay vì desktop của Davish, và Davish không tự nói RDP. Host, cổng (3389 nếu để trống), user, miền không bắt buộc và mật khẩu không bắt buộc. Mật khẩu nằm trong keychain hệ thống, cùng chỗ với mật khẩu SSH. Trên Windows nó còn được ghi vào Credential Manager của server đó (`TERMSRV/…`) qua API Credential Manager, và chỉ khi mục đó do Davish ghi (phần ghi chú là Davish) hoặc chưa có. Mật khẩu người dùng đã lưu trong Remote Desktop được giữ nguyên. Hộp thoại nói bản sao này nằm ngoài khóa của Davish. Mật khẩu không bao giờ lên dòng lệnh, vào file `.rdp`, file tạm, hay cấu hình của Davish. Trên Windows, để trống mật khẩu thì Remote Desktop Connection sẽ hỏi. Trên Linux phải lưu mật khẩu, vì FreeRDP sẽ chờ một câu trả lời không ai trả lời được; chứng chỉ đầu tiên được nhớ và chứng chỉ khác sau đó bị từ chối. macOS chưa được hỗ trợ. Server lưu từ trước vẫn là SSH đầy đủ.
- **Chọn nhiều file trong Files** (#529): Shift+Click chọn một dải, Ctrl+Click (Cmd trên macOS) thêm hoặc bớt từng mục, Ctrl+A chọn mọi mục đang hiện, Shift+↑/↓ mở rộng bằng bàn phím; thanh đường dẫn ghi số mục và dung lượng file đã chọn. **Tải về**, **Xóa**, **Nén** (vào một file `Archive.zip`, `.tar.gz` hoặc `.tar` cạnh chúng, chỉ gồm đúng các mục đã chọn) và **Chép sang server khác** (từ menu, hoặc kéo cả nhóm thả vào thư mục của server khác ở thanh bên) áp dụng cho cả nhóm. Khi xóa, hộp xác nhận liệt kê từng mục, đánh dấu thư mục còn nội dung, hiện đúng các lệnh sẽ chạy lần lượt và dừng ở mục đầu tiên bị lỗi; có thư mục còn nội dung thì phải gõ số mục để xác nhận. Mục bị ô lọc ẩn đi sẽ tự ra khỏi lựa chọn.
- **Chuyển cửa sổ bằng bàn phím** (#530): giữ Ctrl và bấm Tab để hiện các cửa sổ của server đang mở (icon app và tiêu đề), cửa sổ dùng gần nhất đứng trước; bấm Tab tiếp để đi tới, Shift+Tab để lùi, buông Ctrl để chuyển sang cửa sổ đang chọn (cửa sổ thu nhỏ cũng được mở lại), Esc để thôi. Bấm nhanh một lần là về cửa sổ vừa dùng. Chạy cả khi đang ở trong Terminal, và trên macOS cũng là Ctrl vì ⌘Tab thuộc về hệ thống. Có trong menu Cửa sổ (Cửa sổ kế tiếp, Cửa sổ trước), và đổi phím được trong Cài đặt → Phím tắt.
- **Quyền của file trong Files** (#529): **Quyền…** trong menu chuột phải (một mục hoặc cả nhóm đã chọn) đổi mode bằng lưới Đọc/Ghi/Chạy cho chủ sở hữu, nhóm và người khác hoặc gõ số như 644, và đổi chủ sở hữu, nhóm từ danh sách user và group của server. Chỉ các mục đã chọn thay đổi, không đi vào trong thư mục; đúng lệnh `chmod`/`chown` hiện trước khi chạy. Liên kết được bỏ qua, và thư mục mà người khác đổi tên được bên trong thì bị từ chối, vì một tên có thể bị tráo thành liên kết. Mục trong thư mục `.ssh` có cảnh báo, vì quyền sai ở đó có thể khiến không đăng nhập được.
- **Chuyển file sang thư mục khác trong Files** (#529): **Chuyển tới…** trong menu chuột phải (một mục hoặc cả nhóm), hoặc kéo cả nhóm đã chọn thả lên một thư mục trong danh sách, mở hộp chuyển liệt kê từng mục với thư mục đích. Không bao giờ ghi đè: nếu một tên đã có ở thư mục đích, hộp chuyển chỉ ra và không mục nào được chuyển. Thư mục đích mà người khác đổi tên được bên trong thì bị từ chối, và một thư mục không thể chuyển vào chính nó. Dùng được cả trên server chỉ SFTP.
- **Tự gia hạn HTTPS trong app Nginx**: thẻ ở thanh bên cho biết chứng chỉ Let’s Encrypt có tự gia hạn không (timer của certbot kèm lần chạy kế, hoặc file cron), đọc không cần root. Chưa bật thì có nút **Bật tự gia hạn**: bật timer certbot đã cài, hoặc ghi `/etc/cron.d/davish-certbot-renew` (không bao giờ ghi đè file có sẵn); lệnh hiện đầy đủ và chạy trong Terminal với sudo. **Thử gia hạn** chạy `certbot renew --dry-run`. Thông báo chứng chỉ Let’s Encrypt sắp hết hạn giờ nói rõ việc tự gia hạn có thể không chạy.
- **Đưa dịch vụ đang chạy lên domain với HTTPS**: trong app Ports (một cổng đang lắng nghe) và Docker (một cổng container publish ra máy chủ) có nút **Đưa lên domain với HTTPS…**, mở hộp Site mới của Nginx đã điền sẵn reverse proxy tới cổng đó; chỉ cần nhập domain. Hộp Site mới có thêm ô **Bật HTTPS sau khi tạo site**: tạo xong là mở hộp HTTPS, kiểm tra DNS rồi gõ sẵn lệnh certbot vào Terminal như trước.
- **README cho từng server**: Monitor → Tổng quan → thẻ Hệ thống → **README…** viết một file Markdown về server từ những gì Davish đọc được lúc đó, chỉ đọc, không cần AI: hệ thống, website Nginx (domain, chạy gì, HTTPS tới ngày nào), dịch vụ đang chạy, container, cổng đang lắng nghe, việc cron (chỉ tên chương trình, không bao giờ ghi tham số vì có thể chứa mật khẩu). Phần nào không đọc được thì ghi rõ. **Sao chép** hoặc **Lưu…** về máy. Cuối README là **Ghi chú** của bạn: ô mới trong cài đặt server, lưu trên máy, đi theo đồng bộ và file `.davish`, không dùng cho mật khẩu.
- **Thư mục gần đây trong Files**: thanh bên có nhóm **Gần đây** liệt kê tối đa 15 thư mục mở gần nhất của server đó, mới nhất ở trên, bấm để mở lại; nút **Xóa** quên danh sách. Lưu trên máy này, riêng từng server.
- **Tab trong Files**: mở nhiều thư mục trong một cửa sổ Files, mỗi tab giữ thư mục và lịch sử Quay lại/Tiến riêng. **Ctrl/Cmd+Shift+T** mở tab mới, **Ctrl/Cmd+Shift+W** đóng tab, **Ctrl+PageDown/PageUp** (macOS: **Cmd+Option+→/←**) chuyển tab; đổi được trong Cài đặt → Phím tắt. Ctrl/Cmd+bấm một thư mục ở thanh bên, hoặc **Mở trong tab mới** ở menu chuột phải của thư mục, mở nó ở tab mới. Thanh tab hiện từ tab thứ hai, như Finder, và các tab được nhớ cho lần mở sau.

### Sửa
- **Cột số dòng của Editor không còn bị chữ đè**: khi cuộn ngang một dòng dài, chữ trôi dưới cột số dòng và lộ ra xuyên qua nó. Cột giờ có nền riêng che kín.
- **Xóa server đang mở không còn tự chạy Remote Desktop**: server đang dùng bị xóa thì server kế tiếp được mở. Nếu server đó là RDP, hoặc mọi server còn lại đều là RDP, chương trình không được khởi động. Mở Davish khi server đang chọn là RDP cũng không khởi động nó. Kết nối tất cả bỏ qua server RDP.
- **Bật được đồng bộ trong Cài đặt**: 1.17.0 có sẵn phần đồng bộ qua tài khoản davish.app nhưng chỉ bật được bằng biến môi trường. Giờ Cài đặt → Tài khoản có mục **Tài khoản davish.app (Beta)** với công tắc **Đồng bộ giữa các máy**, mặc định tắt; bật lên thì nút Tạo tài khoản và Đăng nhập hiện ngay bên dưới. Công tắc cũ trong Bảo mật chuyển về đây.
- **Nút Liên kết máy này hoạt động trở lại**: bấm **Liên kết máy này…** trong Cài đặt → Tài khoản không hiện gì khi bản xem trước có một nhóm rỗng (gần như mọi lần). Khôi phục bản sao lưu cũng gặp lỗi tương tự.
- **Cửa sổ giữ kích thước sau khi mở lại app** (#522): cửa sổ để cao lại bị thấp đi mỗi lần khởi động Davish và cứ thế cho tới khi kéo lại. Giờ cửa sổ lấy lại kích thước đã lưu ngay khi màn hình nền đo xong.
- **CPU và bộ nhớ container trong Docker tự cập nhật** (#531): trước đây hai cột này chỉ đọc một lần rồi đứng yên tới khi bấm Làm mới. Giờ chúng đọc lại mỗi 5 giây khi cửa sổ Docker đang hiện, và danh sách container (trạng thái, health) mỗi 30 giây; cửa sổ thu nhỏ, bị ẩn hoặc ở server khác thì không đọc gì.
- **Secret Key nào cũng gõ được khi bỏ tiền tố DK1**: khoảng một trên 32.768 khóa bị báo gõ sai khi nhập kiểu đó; gõ đủ tiền tố thì vẫn luôn đúng.

## [1.17.0] - 2026-12-16

### Thêm
- **Server chỉ SFTP** (#478): khi thêm hoặc sửa server, chọn **SSH** (đầy đủ như trước) hoặc **Chỉ SFTP**. Server chỉ SFTP vẫn kết nối qua SSH, kiểm tra host key và đăng nhập như thường, rồi chỉ mở subsystem SFTP: Files, gồm tải lên, tải xuống, đổi tên và xóa file hoặc thư mục trống (qua SFTP, không dùng `rm`; thư mục còn nội dung thì giữ nguyên), cùng Editor và trình xem ảnh. Tìm cả cây thư mục, nén và sudo cần shell, nên không dùng được, kèm dòng giải thích. Davish không mở shell và không chạy lệnh nào trên server đó, nên dùng được với tài khoản hosting bị giới hạn bằng `ForceCommand internal-sftp`. Terminal và các app khác không được mở. Mở server này là vào Files, và thẻ của nó ghi SFTP. Server lưu từ trước, và server nhập từ app khác, vẫn là SSH đầy đủ.
- **Security: mọi jail của fail2ban** (#325): ngoài `sshd`, ô fail2ban liệt kê từng jail (nginx, recidive…) cùng các địa chỉ đang bị ban, và gỡ ban được ở bất kỳ jail nào. Như trước, đúng lệnh `fail2ban-client set <jail> unbanip <địa chỉ>` được hiện trước khi chạy.
- **Tự deploy khi push từ GitHub Actions** (ADR 0012): **Khi push…** trong hộp Deploy thêm một khóa giới hạn bằng `restrict` vào `authorized_keys` của user deploy (hiện lệnh trước), đưa năm secret để dán vào repository một lần, và ghi `.github/workflows/deploy.yml`, chỉ dùng `ssh` và kiểm host key mà Davish đã ghim. Private key không bao giờ được ghi ra đĩa. Gỡ thì liệt kê đúng các dòng Davish đã thêm và chỉ gỡ những dòng đó.
- **Ủng hộ Davish** trong Cài đặt → Về Davish: một nút mở trang GitHub Sponsors bằng trình duyệt, kèm một dòng trong README.
- **Xuất bảng** ra CSV, JSON, XML hoặc câu lệnh SQL INSERT: Database → một bảng → Xuất… ghi cả bảng, theo thứ tự đang hiện (với SQLite thì theo cả bộ lọc), vào một file trên máy này. Mọi giá trị đều đầy đủ, dữ liệu nhị phân ghi base64 ở chỗ chỉ chứa được chữ; có thể dừng giữa chừng, và tự dừng ở 1.000.000 dòng hoặc 500 MB. Chọn **Lưu vào: Máy này** hoặc **Server**: trên server, file mới chỉ user SSH của bạn đọc được và không bao giờ ghi đè file đã có. Xuất xong, hộp xuất cho biết file nằm ở đâu, với nút Xem file và Hiện trong Finder (trên máy) hoặc Mở trong Editor và Hiện trong Files (trên server).
- **Nhập các host mà ssh từng kết nối** (#283): tab `~/.ssh/config` của hộp nhập giờ liệt kê thêm các host trong `~/.ssh/known_hosts` mà config chưa có, gắn nhãn known_hosts, với user của bạn, cổng 22 hoặc cổng ghi trong dòng, và không có cài đặt nào khác. Dòng đã băm (HashKnownHosts) không đọc được nên bị bỏ qua, cũng như @cert-authority, @revoked và các mẫu. Davish chỉ đọc file.
- **Thông tin đăng nhập đã lưu** (#279, ADR 0045): tích **Lưu thông tin đăng nhập này cho server khác** trong form server thì user, cách đăng nhập, đường dẫn khóa và mật khẩu hoặc passphrase được giữ lại; lần sau chọn nó ở **Thông tin đăng nhập đã lưu** là các ô được điền sẵn, mật khẩu hoặc passphrase được chép sang server đó khi bạn lưu. Bí mật nằm trong keychain hệ thống, được khóa app bọc như mật khẩu server. Mỗi server giữ bản riêng, nên sửa hay xóa thông tin đăng nhập đã lưu (Cài đặt → Bảo mật) không đổi server nào.

### Thay đổi
- **Database giống Files và Monitor**: thanh bên liệt kê database của từng engine và, dưới database đang chọn, các bảng của nó (có ô lọc), nên mở một bảng chỉ cần một cú bấm, không còn nút Quay lại. Dump, Khôi phục và các thao tác khác nằm trên thanh công cụ và menu ⋯; dữ liệu hiện trong bảng có dòng xen kẽ, cột số thứ tự, kiểu dữ liệu trên header, NULL tách biệt, phân trang ở chân bảng.
- **Thanh tiêu đề cửa sổ không còn nhãn server**: nhãn của server đang mở (PROD…) hiện ở thanh tiêu đề của mọi cửa sổ, trùng với nhãn cạnh tên server và vạch màu trên thanh menu. Giờ nhãn chỉ còn ở thanh menu.

### Sửa
- **Tailscale SSH ở chế độ check kết nối được** (#432): khi server yêu cầu hoàn tất đăng nhập qua một link rồi mới cho vào, Davish giờ hiện link đó kèm nút mở và chờ tối đa 5 phút, thay vì bỏ qua link và bỏ cuộc sau vài giây với lỗi "ssh handshake failed". Nếu đăng nhập không xong kịp, thông báo lỗi nói rõ điều đó.
- **Viewer mở được trong bản dùng thử trên trình duyệt**: trong bản demo "Dùng thử", mở ảnh hay video từ Files làm hỏng cửa sổ.
- **Cửa sổ kéo xuống dưới Dock được**: trước đây không thể di chuyển hay kéo dãn cửa sổ quá mép trên của Dock, như thể vùng bên dưới không chạm tới được. Giờ Dock chỉ nổi phía trên cửa sổ như macOS; snap, phóng to và cửa sổ mới vẫn chừa chỗ cho Dock.
- **Dock sát viền màn hình, rê chuột không còn mất**: Dock cách viền 4px thay vì 14px như Dock của macOS, và khoảng hở giữa Dock với viền vẫn tính là Dock, nên chuột lướt quá icon về phía viền không còn làm tắt phóng to hay làm Dock tự ẩn.
- **Tiêu đề bảng của Docker không còn lẫn với dòng bên dưới**: khi cuộn Containers, Images hay Volumes, các dòng hiện lờ mờ qua hàng tiêu đề và lộ ra trong một dải hở phía trên nó.
- **Dock tự ẩn hiện đúng lúc**: với Dock ở trên, đưa chuột nhanh lên mép có lúc không làm nó hiện, còn Dock đã hiện mà chuột rời đi không vào Dock thì nó kẹt lại; khi ẩn nó biến mất thay vì trượt đi. Giờ chạm mép (kể cả lướt qua) là hiện, rời đi là trượt ẩn.
- **Danh sách bảng của database MySQL, PostgreSQL cuộn được**: database có nhiều bảng hơn cửa sổ hiện được thì các bảng cuối bị cắt mất, không cách nào tới được.
- **Không còn dải màu cam trên thanh menu**: phần bên phải thanh menu (chỉ số, thông báo, đồng hồ) hiện thành một dải cam bo tròn do lỗi CSS của chấm đồng bộ.
- **Kéo viền để đổi cỡ cửa sổ không còn tô chọn chữ**: kéo nhanh viền cửa sổ có thể làm chữ của app bên dưới con trỏ bị tô xanh, như bảng trong Database, cho tới lần bấm sau.
- **Widget Docker không còn tràn**: hàng ô trạng thái container ở widget cỡ nhỏ có thể chạy quá mép phải của widget; giờ nó co lại vừa khung.
- **Files không còn xóa file đăng nhập SSH bằng quyền root**: mẹo trong app nói thư mục hệ thống và các file cần để đăng nhập không bao giờ bị xóa bằng root, nhưng thư mục `.ssh` của root và của từng user (chứa `authorized_keys`) vẫn xóa được. Giờ xóa chúng qua sudo bị từ chối, như `/etc/ssh` và `/etc/passwd`; bạn vẫn tự xóa được của chính mình bằng quyền của mình, và vẫn sửa `authorized_keys` bằng root trong Editor.

## [1.16.2] - 2026-12-12

### Bảo mật
- **Build bằng Go 1.27.5**, bản sửa lỗi tốn CPU quá mức trong phần HTTP/2 của Go khi bên kia gửi nhiều trailer ([GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052)); proxy của Browser và tunnel cổng của Davish có phục vụ HTTP trên máy này.

### Thêm
- **Nhập mật khẩu từ file xuất Voltius** (#459): tab Voltius của hộp nhập có ô **Nhập cả mật khẩu**, mặc định tắt. Khi bật, các server đăng nhập bằng mật khẩu mang theo mật khẩu từ file xuất (của chính kết nối, hoặc của identity nó dùng), và mỗi mật khẩu đi thẳng vào mục của server đó trong keychain hệ thống, không bao giờ vào file hay log. Danh sách đánh dấu server nào nhận mật khẩu. Chỉ server do lần nhập này thêm vào mới nhận mật khẩu; server đã có giữ nguyên. Đổi ô này sẽ đọc lại file, nên file mã hóa sẽ hỏi lại passphrase.

### Sửa
- **Xoá server trên Linux không có keyring lại báo lỗi**: trên desktop không có Secret Service (i3, sway, máy không giao diện), server đã bị xoá nhưng Davish báo không dọn được keychain, và xoá lần nữa thì báo không tìm thấy server. Keychain không tồn tại thì không thể có mật khẩu nào được lưu, nên đây không còn là lỗi; keychain có mà không xoá được mật khẩu thì vẫn báo như cũ.
- **Linux: thông báo rõ ràng thay cho "panic: failed to init GTK"** (#471): khi được mở mà không có phiên giao diện (qua SSH, từ màn hình console, qua `sudo`), Davish giờ báo là cần một phiên giao diện và cách truyền màn hình vào, và log của app ghi lại loại phiên nó tìm thấy.
- **Tailscale SSH và các server không cần khoá** (#432): ở chế độ đăng nhập Tự động mà không có khoá nào trong SSH agent hay `~/.ssh`, Davish bỏ cuộc trước khi kết nối. Giờ Davish vẫn kết nối và để server quyết định, như lệnh `ssh`, nên host dùng Tailscale SSH (cho vào theo danh tính trong tailnet) chạy được. Server đòi khoá thì vẫn báo "không có khoá trong SSH agent" như trước.
- **Menu kéo thả trong Files che mất lựa chọn ZIP**: ô hiện tên file và gợi ý nằm đè lên vòng ngoài, nên trong ba lựa chọn ZIP, GZ và TAR của Nén, lựa chọn nằm ngay dưới menu bị che mất, và dòng gợi ý tràn ra hai bên ô. Giờ ô dời xuống dưới vòng ngoài khi vòng ngoài mở ra (#464), và dòng gợi ý tự xuống dòng bên trong ô.

## [1.16.1] - 2026-12-10

### Bảo mật
- **Bản vá bảo mật, nên cập nhật ngay** (cảm ơn @cytostatic đã tìm ra lỗi và viết phần lớn bản vá): bản này sửa tám lỗi bảo mật, trong đó một lỗi nghiêm trọng trên Linux. Chi tiết sẽ được công bố trong GitHub security advisory khi phần lớn người dùng đã cập nhật.

### Thêm
- **Font mono đã cài trên máy** (#445, cảm ơn @kotsiossp97): sau khi chọn font Hệ thống ở Cài đặt → Giao diện, có thể nhập tên một font đã cài trên máy (ví dụ một Nerd Font) cho Terminal, Editor và Logs. Lựa chọn và tên font được lưu; font riêng ở Cài đặt → Terminal vẫn chỉ áp dụng cho Terminal và được ưu tiên ở đó.
- **Bình luận trên davish.app**: dưới mỗi bài blog, mỗi phiên bản trong changelog và mỗi trang tài liệu giờ có phần bình luận, dùng tài khoản Davish. Ai cũng đọc được; muốn viết thì đăng nhập, xác nhận e-mail và chọn username trong trang tài khoản. Bình luận hiện username, họ tên và ảnh, không bao giờ hiện e-mail. Trả lời được một cấp, sửa và xóa bình luận của mình, báo cáo bình luận của người khác (bị ba tài khoản báo cáo thì tự ẩn). Máy chủ tài khoản giữ thêm nội dung bình luận, trang và thời điểm viết; xóa tài khoản sẽ xóa nội dung các bình luận, và file xuất dữ liệu ở trang tài khoản có danh sách bình luận ([Quyền riêng tư](https://davish.app/vi/privacy/)).
- **Xóa tất cả thông báo** (#440, cảm ơn @tian2992): menu thông báo trên menu bar có nút **Xóa tất cả** khi có từ hai thông báo trở lên, dọn cả danh sách lẫn các banner ở góc màn hình. Chỉ dọn thông báo trong Davish, không đổi gì trên server.

### Đổi
- **Trên Linux, Browser mở trang của server bằng trình duyệt mặc định**, qua cùng proxy trên máy này, mỗi trang ở một địa chỉ riêng (`s….localhost`); cửa sổ Davish không còn hiện các trang đó. macOS và Windows không đổi.
- **Khóa app giờ bảo vệ cả mật khẩu đã lưu**: khi bật khóa, mật khẩu server đã lưu được mã hóa bằng khóa mà chỉ mật khẩu khóa app mở được. Touch ID mở khóa được sau khi đã gõ mật khẩu khóa app một lần kể từ lúc mở Davish. Nếu mục keychain của khóa bị xóa, hãy gõ lại các mật khẩu đã lưu.
- **Host key từ OpenSSH**: Davish tin thêm các host key trong `~/.ssh/known_hosts` (và `/etc/ssh/ssh_known_hosts` trên macOS và Linux), chỉ đọc, và từ chối khóa mà OpenSSH đánh dấu `@revoked`. Khóa khác với dòng của OpenSSH bị từ chối, và log ghi dòng cần xóa bằng `ssh-keygen -R`.
- **Tải lên hoặc chép cả thư mục** vào thư mục mà người dùng khác đổi tên được đồ bên trong sẽ bị từ chối; hãy tải từng file, hoặc vào thư mục chỉ bạn thay đổi được.
- **File tải về trên macOS** mang dấu quarantine, như file trình duyệt tải về.
- **Proxy command luôn được hỏi xác nhận** trước lần chạy đầu, dù server được lưu bằng cách nào.
- **Kéo được mép thanh bên trong Git, Services, Docker và các app cùng bố cục**: kéo viền giữa thanh bên và danh sách để nới rộng tới 420px hoặc thu hẹp còn 150px (phím ← → khi viền đang focus); mỗi app nhớ độ rộng riêng, nhấp đúp để trả về mặc định. Ô tìm kiếm nằm giữa thanh công cụ và rộng hơn, và vạch xanh khi rê chuột lên viền nhạt hơn.
- **Nút gọn trong app Git**: các nút của panel chi tiết và thanh công cụ là nút viền mảnh, thấp hơn; Fetch và Pull chung một cụm, Pull hiện số commit đang chậm so với remote; Cài dependency chuyển vào menu ⋯ cạnh Deploy; thanh công cụ có cụm Thêm thư mục | Clone | ⋯ kèm chữ thay vì chỉ có icon.

### Sửa
- **File `.davish` không mang theo cài đặt giao diện nào**: từ 1.16.0, **Xuất cấu hình ra file mã hóa…** tìm theme, cỡ Dock, font Terminal… sai chỗ trong `settings.json` nên file chỉ có danh sách server, và nhập một file có cài đặt thì ghi chúng ra chỗ app không đọc. Giờ file mang theo các cài đặt giao diện như đã hứa, và nhập thì áp dụng ngay, không cần mở lại app. *Thay thế* ghi mọi cài đặt có trong file; *Gộp* chỉ điền cài đặt máy này chưa từng lưu, nên trên máy đã chỉnh cài đặt thì chọn Thay thế để lấy chúng. Khóa app, hỏi sudo, tự cập nhật và GPU vẫn không bao giờ đi theo file. File xuất từ 1.16.0 không có cài đặt; xuất lại sau khi cập nhật để mang chúng theo.
- **Tên icon trên desktop khó đọc trên ảnh nền tối**: menu bar đã tự đổi chữ trắng trên ảnh tối, nhưng tên các icon trên desktop vẫn giữ màu theo theme nên chữ đen trên nền tối. Giờ tên icon theo độ sáng của cả bức ảnh: chữ sáng kèm bóng mờ trên ảnh tối, chữ tối kèm viền sáng trên ảnh sáng.
- **Terminal báo `__davish_mark: command not found` sau mỗi lệnh**: sau khi bấm Deploy trong app Git hoặc chạy một lối tắt script, mọi lệnh gõ tiếp trong tab đó in ra dòng lỗi này. Nguyên nhân là prompt của Terminal và dấu tiến độ của Deploy dùng chung một tên hàm, và Deploy xóa hàm đó khi chạy xong. Tab mở sau khi cập nhật không còn lỗi; tab đang lỗi thì mở tab mới, hoặc gõ `trap - DEBUG`.
- **Thay host key đã đổi ngay trong app** (#447, cảm ơn @tian2992): khi host key của server đổi, Davish vẫn từ chối kết nối, nhưng hộp lỗi giờ có nút **Xem key mới…**: nó cho thấy vân tay key cũ sẽ bị xóa khỏi known_hosts riêng của Davish, vân tay key mới server đưa ra, lệnh để so trên server, và chỉ thay khi bạn gõ đúng tên host. Trước đây phải tự sửa `~/.config/davish/known_hosts`; xóa key trong `~/.ssh/known_hosts` không có tác dụng với Davish. Dòng `@revoked` và key của host khác không bao giờ bị đụng.

## [1.16.0] - 2026-12-08

### Thêm
- **Nhập server từ FinalShell**: hộp nhập có thêm tab FinalShell, tự tìm thư mục dữ liệu ở chỗ quen thuộc (`~/Library/FinalShell` trên macOS, `~/.finalshell` trên Linux, `%LOCALAPPDATA%\finalshell` trên Windows) hoặc để bạn chọn. Thư mục trong FinalShell thành nhóm trong All servers. Davish chỉ đọc: không bao giờ đọc mật khẩu hay khóa FinalShell giữ, dù có mã hóa hay không, và server đăng nhập bằng mật khẩu sẽ hỏi mật khẩu khi kết nối. Kết nối remote desktop bị bỏ qua, có ghi lý do.
- **Giao diện tiếng Bồ Đào Nha (Brazil), bản xem trước** (#430, cảm ơn @karlmarxmint): Cài đặt → Chung → Ngôn ngữ có Português (Brasil), và máy dùng tiếng Bồ Đào Nha (pt-BR, pt-PT…) sẽ tự chọn nó ở lần mở đầu tiên. Mọi chuỗi do AI (Claude) dịch từ bản tiếng Anh, chưa qua người dịch chuyên nghiệp, nên có chỗ câu chữ còn vụng; người nói tiếng Bồ Đào Nha cứ góp ý sửa.
- **Xuất và nhập cấu hình ra file `.davish` mã hóa** (ADR 0041): **Tệp → Xuất cấu hình ra file mã hóa…** lưu danh sách server (tên, địa chỉ, người dùng, nhóm, thẻ, máy nhảy, lệnh proxy) và vài cài đặt giao diện vào một file khóa bằng passphrase (Argon2id và XChaCha20-Poly1305), để mở trên máy khác mà không cần server hay tài khoản. Mật khẩu, passphrase của khóa và khóa riêng không bao giờ có trong file. **Nhập cấu hình từ file mã hóa…** hỏi file và passphrase, rồi liệt kê trước đúng những gì sẽ thêm, cập nhật, xóa, giữ nguyên hay bỏ qua, và chưa đổi gì cho tới khi bạn xác nhận. *Gộp* thêm cái còn thiếu và chỉ cập nhật server khi bản trong file chắc chắn mới hơn, không xóa gì; *Thay thế* làm danh sách khớp với file, xóa các server không có trong file cùng mật khẩu đã lưu của chúng (nút màu đỏ, danh sách ghi tên từng server). Lệnh proxy từ file không bao giờ được tin: Davish hỏi xác nhận ở lần kết nối đầu. File từ bản Davish mới hơn, sai passphrase hay bị sửa đều bị từ chối. Server dùng key cần có key ở cùng đường dẫn trên máy mới; server dùng mật khẩu thì nhập lại mật khẩu.
- **Linh vật báo tải trên menu bar**: các ô tròn CPU, RAM, ổ đĩa, mạng, tải trung bình, GPU và swap giờ là một linh vật (mèo, gà con, ếch, Dracula, cú hoặc cánh cụt) đổi biểu cảm theo mức tải trung bình 5 giây gần nhất: nhàn rỗi dưới 30%, bình thường tới 60%, cao tới 85%, quá tải từ 85%. Mức chỉ hạ khi tải thấp hơn ngưỡng 5 điểm, nên không nhấp nháy quanh ngưỡng. Đổi mức hay đổi linh vật có hiệu ứng nhẹ, và thỉnh thoảng linh vật cử động một lần (không lặp liên tục nên không tốn CPU; tắt khi bật Giảm chuyển động hoặc khi cấu hình hiệu năng tắt hoạt ảnh). Chọn ở **Cài đặt → Menu bar → Linh vật báo tải**, mặc định là mèo; **Tắt** trả lại ô tròn. Mạng không có phần trăm nên tính theo tốc độ trên thang logarit (dưới 10 KB/s là rảnh, khoảng 1 MB/s ở giữa, từ 100 MB/s là kín), tải trung bình tính theo tải trên mỗi nhân, I/O ổ đĩa cũng theo thang logarit (dưới 1 MB/s là rảnh, từ 200 MB/s là kín); thời gian chạy giữ ô tròn. **Cài đặt → Menu bar** là một danh sách: mỗi dòng có tay cầm để kéo đổi thứ tự trên menu bar (hoặc dùng phím mũi tên khi đang focus tay cầm), dải chọn linh vật riêng cho chỉ số đó và công tắc bật/tắt. Rê chuột vẫn hiện giá trị và biểu đồ 15 phút.
- **Terminal: ⌘T mở tab, ⌘⇧W đóng tab**: ⌘T mở tab mới trên server của cửa sổ, ⌘⇧W đóng tab đang chọn (tab cuối thì đóng cửa sổ). Cả hai có trong menu Terminal, và chú thích của nút "+" và nút × hiện phím tắt. Trên Windows và Linux, Ctrl+T và Ctrl+Shift+W vẫn đi tới shell khi đang gõ trong terminal.
- **App Nginx: quản lý nginx chạy trong container Docker hoặc Podman** (#370, #358): trên server không có `/etc/nginx` mà nginx chạy trong container, app Nginx giờ liệt kê site, server block và chứng chỉ của nginx đó, rồi test và reload ngay trong container (`docker exec <container> nginx -t`, rồi `nginx -s reload` khi test qua, sau khi bạn xác nhận đúng lệnh). Cấu hình được đọc bằng `docker cp`, nên image không cần có shell. File được bind mount hoặc volume đặt trên server thì mở trong Editor ở đó; file chỉ nằm trong container thì hiện chỉ đọc, vì sửa sẽ mất khi container được tạo lại. File được mount riêng lẻ có ghi chú rằng container chỉ thấy bản lưu sau khi khởi động lại. Host của nginx-proxy-manager (`/data/nginx`) được liệt kê chỉ đọc, vì nó ghi lại các file đó từ cài đặt của mình. Có nhiều container nginx thì thanh bên liệt kê để chọn. Site mới, Sửa nhanh, Bật HTTPS, bật/tắt và xóa site vẫn chỉ dành cho nginx cài trên server.
- **Phím tắt đổi được** (#421): **Cài đặt → Bàn phím** liệt kê mọi phím tắt, nhóm theo Toàn app và từng app. Tìm theo tên hoặc id lệnh, hoặc bấm chính phím cần tìm; bấm vào phím của một dòng rồi nhấn phím mới: Enter hoặc bấm ra ngoài để giữ, Esc để hủy. Phím trùng được báo ngay ("<lệnh> cũng đang dùng phím này", giữ phím ở đây thì lệnh kia mất phím); rê chuột lên một dòng sẽ hiện nút ↺ đặt lại và nút thùng rác để bỏ phím, và có Đặt lại tất cả. Chỉ phần bạn đổi được lưu vào `keybindings.json` cạnh `settings.json`, dạng như VS Code (`[{ "key", "command" }]`, `"key": ""` để bỏ phím); nút file cạnh ô tìm kiếm mở file, file được đọc lại khi cửa sổ có lại tiêu điểm, và file hỏng không bao giờ bị ghi đè, trừ khi bạn chọn Đặt lại tất cả; ngăn này báo dòng và cột lỗi. Menu, chú thích, danh sách ⌘/ và phần trợ giúp của từng app đều theo phím đã đổi, kể cả ⌘T và ⌘⇧W của Terminal. Mặc định đổi: Terminal → Tab mới là Ctrl+Shift+T trên Windows và Linux (macOS vẫn ⌘T); trong Editor, phím của CodeMirror (⌘/ chú thích, ⌘⇧L…) thắng phím toàn cục trùng phím.
- **Kết nối tất cả trong Tất cả server** (#282): một nút nối mọi server đang hiện mà chưa kết nối (theo bộ lọc), bốn cái một lúc, có nút Dừng và tiến độ. Không tự kết nối khi mở app. Server có host key mới, lệnh proxy cần xác nhận hay mật khẩu chưa lưu không bật hộp thoại dồn dập mà được liệt kê khi chạy xong, mỗi cái một nút.
- **Podman trong app Docker** (#289): server có Podman giờ chạy được trong app Docker, có công tắc Docker | Podman khi có cả hai: container, log và chi tiết, start, stop, restart, xóa, image, volume, dung lượng ổ, tạo container và network, copy thành `podman run`, và stack compose. Hộp xác nhận hiện đúng dòng `podman …`. Server có gói `podman-docker` (lệnh `docker` là Podman) trước đây không hiện container nào, giờ cũng đọc đúng.
- **ProxyCommand từ khối `Match host`** (#373): nhập từ `~/.ssh/config` giờ cũng lấy `ProxyCommand` từ khối `Match host`, như Coder, Devpod và Devsy viết, so với `HostName` của host như ssh. Chỉ tiêu chí `host` được xét: `exec` và các tiêu chí khác không bao giờ chạy, các thiết lập khác trong khối bị bỏ qua.
- **Nhập server từ PuTTY** (#271): khi máy có session PuTTY (registry trên Windows, `~/.putty/sessions` trên Linux và macOS), hộp nhập có thêm tab PuTTY: host, user, cổng và file key (kể cả `.ppk`). Davish chỉ đọc, không sửa cài đặt PuTTY, không chép key, không đọc mật khẩu proxy. Session không phải SSH được bỏ qua kèm lý do; proxy, chuyển tiếp cổng và file key không còn được ghi chú dưới server.
- **Nhập server từ Tabby và Voltius** (#355): hộp nhập có thêm tab Tabby, đọc config.yaml của Tabby (tự tìm thấy, hoặc bạn chọn file cho bản Tabby portable), và tab Voltius, đọc file xuất từ Voltius, dạng thường hoặc đã mã hóa (Davish hỏi passphrase của file). Thư mục thành nhóm, host nhảy (jump host) đi kèm. Davish chỉ đọc: không sửa cài đặt của hai app, không chép key, không lưu mật khẩu. Host đăng nhập bằng mật khẩu sẽ được hỏi mật khẩu khi kết nối; host có key nằm trong app thì thử SSH agent và các key trong ~/.ssh. Mục Davish không dùng được được liệt kê kèm lý do trước khi lưu bất cứ thứ gì.
- **Xem ảnh từ Files** (#356): bấm đúp vào file PNG, JPEG, GIF, WebP, AVIF, BMP, ICO hoặc SVG giờ mở ảnh trong cửa sổ Xem ảnh thay vì báo "file nhị phân" trong Editor, và ← → chuyển qua các ảnh khác trong cùng thư mục. Máy chủ asset của chính app đọc ảnh qua SFTP tại một liên kết chỉ tới đúng file đó; liên kết hết hiệu lực khi Davish khóa, server ngắt kết nối hoặc ảnh được đóng, và không có gì được ghi xuống đĩa.
- **Phát video MP4 từ Files** (#356): bấm đúp vào video MP4 là phát ngay trong cửa sổ Xem ảnh, và ← → chuyển qua ảnh và video như nhau; phím Space để phát / tạm dừng. Davish đọc file qua SFTP trong lúc phát, mỗi lần tối đa 8 MB, nên tua trong video lớn không phải đọc phần phía trước, và liên kết vẫn chỉ tới đúng file đó. Khi Davish khóa, video đang phát dừng ngay và sau khi mở khóa hoặc kết nối lại thì quay lại đúng giây đó, ở trạng thái tạm dừng. Video hệ thống không giải mã được thì báo rõ. Chưa hỗ trợ trên Linux: WebKitGTK không phát trực tiếp video từ app. Các định dạng video khác và âm thanh sẽ có sau khi thử trên mọi hệ thống.
- **Bản Windows ARM64** (#294, #274): mỗi bản phát hành có thêm bộ cài và bản zip chạy thẳng trên máy Windows ARM (Snapdragon), không qua giả lập. Bản ARM64 tự cập nhật lên bản ARM64; bản x64 vẫn giữ x64. Scoop chọn đúng kiến trúc.
- **Tắt hẳn việc nhập mật khẩu sudo trong Davish** (#284): **Cài đặt → Bảo mật → Nhập mật khẩu sudo trong Davish**, mặc định bật như trước. Tắt thì Davish không bao giờ hỏi mật khẩu sudo: chỉ dùng root hoặc sudo không cần mật khẩu; thao tác nào cần mật khẩu thì hộp thoại không có ô nhập, chỉ còn nút Chạy trong Terminal. Tắt cũng quên ngay mọi mật khẩu sudo đang giữ.
- **Hộp thoại server: chọn màu bất kỳ, và thấy rõ màu nào đang chọn** (#393): màu đang chọn có dấu tích và một vòng viền cùng màu, "Không màu" có gạch chéo, và mã hex của màu hiện ở cuối hàng. Một vòng màu sau các ô màu mở bảng chọn màu của hệ thống, để chọn màu ngoài sáu màu có sẵn, như Cài đặt → Giao diện → Màu hình nền vẫn làm.
- **Số liệu của máy này khi chưa có server** (#287): khi chưa có server nào kết nối, menu bar hiện CPU, RAM, ổ đĩa và mạng của chính máy đang chạy Davish, có nhãn **Máy này**; trước khi có server đầu tiên, desktop hiện widget Monitor của máy này cạnh trang chào. Davish chỉ đọc bộ đếm hệ điều hành vốn có (`/proc` trên Linux, Mach và sysctl trên macOS, Windows API trên Windows): không chạy lệnh, không gửi số liệu đi đâu. macOS chưa có tốc độ đọc/ghi ổ.
- **App Ollama** (#387): tìm Ollama trong container (theo cổng nó publish, như `11435→11434`) và trên server, hoặc thêm theo cổng; xem model kèm dung lượng, số tham số, lượng tử hoá và model nào đang trong bộ nhớ; tải model với thanh tiến độ, vẫn chạy khi đóng cửa sổ; cập nhật hoặc xoá model sau khi xem request chính xác; và chat với model trong playground. Davish gọi API của Ollama qua kết nối SSH, nên không cài gì lên server và không có gì lắng nghe trên máy này; SSH của server phải cho chuyển tiếp cổng.
- **Files: xác nhận sudo một lần cho cả thư mục và những gì bên trong** (#434): sau khi **Mở bằng sudo… → Liệt kê bằng root** một thư mục, các thư mục bên trong mà bạn không đọc được sẽ mở bằng root mà không hỏi lại, cho tới khi đóng cửa sổ Files; nút Quay lại, Đi tới và thanh đường dẫn cũng vậy. Thư mục bạn đọc được vẫn mở bằng tài khoản của bạn. Khi mật khẩu sudo không còn được giữ, chỉ hộp nhập mật khẩu hiện ra; lần tải lại mà bạn không yêu cầu (server kết nối lại, upload xong) thì hiện thanh báo thay vì hộp mật khẩu. Liên kết tới một thư mục, nằm trong thư mục đã liệt kê bằng root, mở ở nơi nó trỏ tới, và hỏi lại khi nơi đó nằm ngoài thư mục đã xác nhận.

### Sửa
- Lỗi của `nginx -t` khi chạy bằng root (`nginx: [emerg] …`) chỉ nằm trong phần output, không được liệt kê kèm nút mở đúng file và dòng; giờ thì có, mỗi lỗi một lần khi nginx còn ghi chúng vào log trên stderr.
- **Tự cập nhật trên Windows với bản cài bằng `setup.exe`** (#409): bộ cài cũ đặt Davish vào `Program Files`, nơi app không ghi được, nên nút Cập nhật luôn báo lỗi. Bộ cài mới cài cho riêng người dùng vào `%LOCALAPPDATA%\Programs\Davish`, không cần quyền admin. Bản đang nằm trong `Program Files` bấm Cập nhật thì Davish tải bộ cài mới (kiểm tra bằng danh sách checksum đã ký), hộp cập nhật nói rõ sẽ chuyển sang đâu và gỡ bản ở đâu; bộ cài chuyển Davish rồi gỡ bản cũ, Windows hỏi quyền đúng một lần. Danh sách server, khóa và cài đặt giữ nguyên. Máy có nhiều tài khoản Windows: các tài khoản khác cần tự cài lại.
- Tên đăng nhập có `+` và `\` (proxy SSH của các hệ thống quản lý truy cập đặc quyền, dạng `DOMAIN\user+account+target`) và tên dài tới 128 ký tự giờ được chấp nhận, khi thêm server bằng tay cũng như khi nhập từ `~/.ssh/config` (#401). Token `%r` trong ProxyCommand vẫn từ chối các ký tự này.
- Các ô có gợi ý không phải lúc nào cũng hiện gợi ý khi bấm vào, thường chỉ hiện một mục hoặc không mục nào: ô nguồn log trong Logs, ô nhóm trong hộp thoại server, ô upstream trong Nginx → Site mới và Sửa site, và ô lệnh trong Tất cả server → Chạy lệnh…. Danh sách đó là gợi ý có sẵn của trình duyệt, vốn chỉ đưa ra những mục khớp với chữ đang có trong ô, mà các ô này thường đã có chữ (nguồn log vừa theo dõi, nhóm của server, upstream hiện tại). Giờ bấm vào ô là hiện mọi gợi ý, kèm theo đó là gì (container hay chương trình sau một upstream, tên của lệnh đã lưu); gõ để lọc theo cả hai, ↑↓ và Enter để chọn, Escape đóng danh sách trước khi đóng hộp thoại.
- **Tab Terminal hiện đúng thư mục đang đứng**: tab lấy đường dẫn từ thư mục shell báo, không còn kẹt ở `~`. Mỗi tab hiện càng nhiều thư mục cuối càng tốt trong phần chỗ của nó (`/prod/server/api/app`, rồi `…/api/app`, ít nhất là `app`); đóng bớt tab hoặc kéo rộng cửa sổ thì nhãn dài ra lại, nhiều tab quá thì dải tab cuộn ngang. Rê chuột vào tab vẫn thấy đầy đủ.
- Menu bar không còn hiện tốc độ đọc/ghi ổ "0 B/s" trên server không đếm được ổ nào (không có `/sys/block`); ô đó giờ được ẩn.
- **Bôi đen chữ trong Terminal khi một chương trình đang dùng chuột** (#414): khi trên server có tmux hay screen bật chuột, vim, htop hay mc, cú kéo chuột được gửi cho chương trình đó. Trên Windows và Linux, Shift + kéo vẫn bôi đen được, còn trên macOS thì không có cách nào, nên không copy được gì. Giờ ⌥ Option + kéo bôi đen được ở đó, còn trong shell thường ⌥ Option + kéo vẫn chọn theo khối như trước. Phần trợ giúp của Terminal và trang Terminal trong tài liệu ghi cả hai.
- **Terminal khi tắt tăng tốc GPU**: mũi tên và đầu tròn của prompt giờ cao kín hàng như các khối màu bên cạnh, không còn thấp hơn khiến các khối lòi ra phía trên và phía dưới.
- **Terminal khi tắt tăng tốc GPU: biểu tượng đứng đúng cột** (#412): biểu tượng từ font Symbols Nerd Font đi kèm (biểu tượng thư mục của prompt, các đầu tròn) đẩy phần còn lại của dòng sang phải ở terminal đầu tiên sau khi mở app, nên mũi tên cuối prompt lệch khỏi cột của nó. Sau khi bật rồi tắt tăng tốc GPU, dòng về đúng chỗ nhưng biểu tượng bị cắt mất ở chỗ ô kế bên có màu nền riêng. Giờ biểu tượng giữ dòng đúng lưới và được vẽ trọn vẹn đè lên ô kế bên, như khi bật tăng tốc GPU.
- **Files: Mở bằng sudo… trên thư mục rỗng hoặc trên liên kết tới thư mục** không có tác dụng gì sau khi xác nhận; thanh báo vẫn còn đó (#434). Giờ thư mục rỗng hiện là rỗng, và liên kết mở thư mục mà nó trỏ tới.

## [1.15.4] - 2026-12-02

### Thêm

- **Giao diện tiếng Ả Rập, bản xem trước** (#345, cảm ơn @uddx7): Cài đặt → Chung → Ngôn ngữ có العربية, và máy dùng tiếng Ả Rập sẽ tự chọn nó ở lần mở đầu tiên. Phần khung, phần giới thiệu ban đầu, các hộp thoại kết nối và một phần Cài đặt cùng các app đã được dịch; phần còn lại vẫn là tiếng Anh. Bố cục chạy từ phải sang trái, còn nội dung Terminal, Editor, biểu đồ và con số vẫn từ trái sang phải. README có bản tiếng Ả Rập.
- **Files: chuột phải thư mục ở thanh bên hoặc thanh đường dẫn** để mở nó, mở Terminal tại đó, ghim lên màn hình nền hoặc chép đường dẫn. Thư mục của server khác ở thanh bên cũng có menu này, trừ mục ghim, và Terminal mở trên chính server đó.
- **Terminal trên máy này** (#365): nút **+** trong Terminal giờ mở được thêm tab chạy shell của chính bạn trên máy đang chạy Davish (shell đăng nhập trên macOS và Linux, PowerShell hoặc cmd trên Windows), cạnh các tab của server. Tab này chạy cả khi server chưa kết nối, giữ bảng màu và font, gõ `;` hiện các lệnh hay dùng cho mọi server. Khi bật Prompt Davish trong Cài đặt → Terminal, zsh và bash (từ bản 4) ở đây có prompt giống trên server, sau khi đọc file khởi động của bạn. Không gì trong tab này được gửi tới server hay ghi vào Nhật ký lệnh.
- **Lệnh hay dùng ngay trong Terminal** (#361): gõ `;` trên dòng lệnh là các lệnh đã lưu hiện cạnh con trỏ; gõ tiếp để lọc, chọn bằng ↑↓, Tab hoặc Enter gõ lệnh vào dòng lệnh mà không chạy. Lệnh đã lưu có thể có tên tắt (`;dv-log` rồi Tab), nhãn để nhóm và lọc, và `{{biến}}` được hỏi giá trị trước khi gõ. ⌘⇧P / `Ctrl+Shift+P` tìm lệnh đã lưu ngay từ Terminal, ⌘⇧K / `Ctrl+Shift+K` lưu đoạn đang chọn thành lệnh; cả hai cũng có trong menu Terminal. Danh sách khi gõ `;` tắt được trong Cài đặt → Terminal.
- **zypper trong Packages** (#324): trên openSUSE và SLES, Packages giờ liệt kê các gói `rpm` đã cài và các bản `zypper list-updates` có thể nâng cấp, và gõ sẵn `sudo zypper install`, `remove`, `update` và `refresh` vào Terminal; Tất cả server → Cập nhật package chạy `sudo -n zypper refresh && sudo -n zypper update` trên các server đó. Việc đọc chỉ dùng cache của zypper (`--no-refresh`), nên lần kiểm tra không bao giờ tải metadata bằng tài khoản của bạn. Bản cập nhật chưa được đánh dấu là bản vá bảo mật: zypper liệt kê chúng dưới dạng patch, không phải gói.
- **Widget RAM** (#286): RAM đang dùng bao nhiêu, kèm vòng đo (cỡ nhỏ), hoặc phần đã dùng, cache và còn trống trên một thanh, swap ở dưới (cỡ vừa). Nó đổi sang vàng ở ngưỡng cảnh báo RAM trong Cài đặt → Cảnh báo và đỏ từ 95%, giống Monitor và thanh menu với cài đặt mặc định. Nó dùng chung collector với Monitor: không có lệnh riêng.

### Sửa

- **Linux không có keyring: danh sách server không còn hỏng** (chưa có issue, tìm ra khi đo hiệu năng): trên máy không có Secret Service, như i3 hay sway không cài gnome-keyring hoặc KWallet, việc đọc xem server có lưu mật khẩu không bị lỗi, và lỗi đó làm hỏng cả danh sách, nên không server nào hiện ra và không kết nối được, kể cả bằng khóa. Giờ Davish vẫn hiện các server như chưa lưu mật khẩu hay passphrase và ghi log một lần lý do. Đăng nhập bằng khóa và agent kết nối bình thường; chỉ đăng nhập cần mật khẩu hay passphrase đã lưu mới báo không đọc được keychain.
- **Packages và Tất cả server → Cập nhật package dùng `zypper dist-upgrade` trên openSUSE Tumbleweed và Slowroll** (#324): openSUSE dạng rolling được nâng cấp bằng `dup`, còn `zypper update` ở đó bỏ qua các gói đổi tên, tách gói và đổi vendor mà mỗi snapshot mang tới, nên có thể để hệ thống nửa cũ nửa mới. Giờ Davish đọc ID của hệ thống trong `/etc/os-release` và gõ `sudo zypper refresh && sudo zypper dist-upgrade` ở đó; zypper liệt kê những gì sẽ cài, nâng cấp và gỡ, rồi hỏi trước khi làm. Leap và SLES vẫn dùng `zypper update`.
- **Nginx không còn bảo cài nginx khi nginx chạy trong Docker** (#370, #358): trên server không có `/etc/nginx` mà nginx chạy trong container, app Nginx hiện lệnh cài, và làm theo sẽ chạy một nginx thứ hai tranh cổng 80 và 443 với container. Giờ app báo container nào đang chạy nginx (image `nginx`, `nginx-proxy-manager`, `nginx-unprivileged`) và mở nó trong Docker; Vẫn cài nginx lên server vẫn hiện lệnh cài, cho container không chiếm các cổng đó. Quản lý nginx đó ngay trong app Nginx sẽ có sau.
- Security → Tường lửa báo lỗi thay vì mở ra khi ufw chưa cài, cần root hoặc chưa có rule: server gửi danh sách rule của ufw là `null` thay vì một danh sách rỗng, còn tab lại đọc độ dài của nó. Giờ danh sách luôn có, nên tab mở được và hiện "Chưa cài" hay "Cần root" như đúng ra phải thế. Tab Accepted cũng có thể lỗi y như vậy trên server có lịch sử đăng nhập trống, giờ cũng đã sửa.
- **Terminal thỉnh thoảng làm rớt cả kết nối khi đang gõ**: hai phím gửi cùng một lúc (gõ nhanh, dán ngay sau một phím) có thể tới thư viện SSH cùng lúc, mà kênh của nó dựng mọi gói tin trong một bộ đệm dùng chung, nên server nhận gói hỏng và cắt kết nối, kéo theo mọi tab và Monitor. Giờ dữ liệu gửi vào terminal đi lần lượt, đúng thứ tự.
- Cài đặt → Terminal → Bảng màu giờ nói rõ khi bảng màu Davish đang vẽ trên nền đặc vì Tăng tốc GPU hoặc Nền đặc đang bật, và cách lấy lại kính mờ. Trước đây, chọn lại Davish sau một bảng màu khác trông như sai khi đang bật tăng tốc GPU.
- Tất cả server → Chạy lệnh… không hiện kết quả (#352): tab của mỗi server kết thúc với mã thoát, nhưng phần bên dưới lệnh vẫn trống. Từ khi Tất cả server chuyển sang bố cục giống Docker, phần chạy lệnh nằm trong một trang không kéo giãn nội dung bên trong, nên terminal của nó cao 0 pixel. Giờ terminal lại chiếm hết cửa sổ.
- Dán vào Terminal trên Linux không có tác dụng (#346): **Dán** trong menu chuột phải và `Ctrl+Shift+V` đều báo lỗi `NotAllowedError`, vì WebKitGTK không cho trang đọc clipboard. Giờ Terminal đọc và ghi clipboard qua chính app, như các app khác vẫn làm. Chưa thử trên Linux thật.
- **Lại hỏi mật khẩu sudo**: mỗi khi sudo cần mật khẩu, Davish báo "Đã có lỗi xảy ra." thay vì hỏi, ở Mở bằng sudo, xóa, lưu bằng root, Docker, nginx, cron, Database và Security. Runtime của Wails biến mọi lỗi thành "[object Object]" và làm mất mã lỗi, nên cũng không lỗi nào hiện đúng thông báo của nó; giờ lỗi lại mang theo mã.
- **Mở bằng sudo mở file sẵn sàng để sửa**: file mở bằng sudo mà tài khoản SSH không ghi được giờ lưu bằng root ngay (mỗi lần lưu vẫn hiện lệnh trước), thay vì mở ở chế độ chỉ đọc rồi phải bấm Sửa bằng sudo… lần nữa. Mở bằng sudo một file đã mở trong một tab giờ cũng chuyển tab đó, hoặc đọc qua sudo nếu lần đọc thường bị lỗi.
- Files trên server không có SFTP (#344, QNAP QTS tắt SFTP sẵn) báo "Server chưa được kết nối" dù server đã kết nối. Giờ Files báo SFTP đang tắt và chỗ bật nó (trên QNAP: Control Panel → Network & File Services → Telnet / SSH → Enable SFTP). Mỗi lần mở hỏng còn để lại một phiên SSH, mà sshd chỉ cho 10 phiên mỗi kết nối, nên thử lại nhiều lần có thể chặn mọi ứng dụng của server đó; giờ phiên đó được đóng.
- Docker và các chương trình khác bị coi là chưa cài khi chúng nằm ngoài PATH mà sshd đưa cho lệnh, thường chỉ là `/usr/bin:/bin` (#344, #263). Giờ lệnh và luồng log còn tìm trong `/usr/local/bin` (Docker trên Synology), `/usr/local/sbin`, `/usr/sbin`, `/sbin`, `/opt/bin`, `/opt/sbin` (Entware) và thư mục của Container Station trên volume QNAP, sau các thư mục của chính server. Chưa thử trên QNAP thật; Services và Logs ở đó vẫn cần systemd, thứ QTS không có.
- Packages → Programs báo lỗi và không hiện chương trình nào trên server không có apt, dnf, yum hay apk, như một NAS (#344). Giờ Programs liệt kê những gì tìm thấy, còn Updates và Installed báo server không có trình quản lý gói nào Davish biết.
- Logs: luồng kết thúc vì lỗi, như thiếu `journalctl` trên QNAP (#344), báo "Đã có lỗi xảy ra." thay vì lý do.
- Log hỗ trợ (`davish.log`) giờ ghi lại khi SFTP không mở được, và luồng log nào kết thúc, vì sao; báo cáo như #344 không thấy được cả hai.
- **Tự động giờ đề xuất mức Nhẹ khi Linux vẽ cửa sổ bằng CPU** (#360): với driver NVIDIA độc quyền (hoặc khi đặt `DAVISH_WEBVIEW_GPU=never`), WebKitGTK vẽ không dùng GPU, nhưng lần kiểm tra của Tự động đo khung hình lúc không có gì chuyển động, và khi đó máy nào cũng đạt đủ tần số làm tươi của màn hình. Vì vậy nó không bao giờ đề xuất Nhẹ, giao diện đầy đủ vẫn bật và giật cả trên máy mạnh. Giờ Tự động đề xuất Nhẹ mỗi khi GPU tắt, và Kiểm tra lại cũng chọn Nhẹ.

## [1.15.3] - 2026-11-29

### Thêm

- **Cài bằng Homebrew và Scoop**: `brew install --cask daeviz/davish/davish` trên macOS; `scoop bucket add davish https://github.com/daeviz/scoop-davish` rồi `scoop install davish` trên Windows. Workflow phát hành tự cập nhật hai repo đó sau mỗi bản (cần secret `TAP_TOKEN`).
- **Gói `.deb` cho Linux** (Debian, Ubuntu và họ hàng, amd64): `sudo apt install ./Davish-…-linux-amd64.deb` kéo theo GTK và WebKitGTK và thêm Davish vào menu ứng dụng. Workflow phát hành dựng nó cạnh file `.tar.gz`; CI dựng một bản ở mỗi lượt chạy.
- **Khóa PuTTY `.ppk`**: chọn thẳng file `.ppk` (puttygen, định dạng phiên bản 2 và 3; RSA, ECDSA, Ed25519, có hoặc không có passphrase) làm khóa của server, không cần xuất sang OpenSSH nữa. Davish tự đọc, kiểm tra MAC của file để phân biệt passphrase sai với file hỏng, và không ghi gì ra đĩa. Định dạng phiên bản 1 và Argon2d vẫn báo cách chuyển bằng PuTTYgen. Tham khảo cách làm của [motty](https://github.com/t8y2/motty) (Apache-2.0), mã tự viết.
- **Tiến trình GPU, giống nvtop**: Monitor → GPU giờ liệt kê các tiến trình trên mỗi GPU NVIDIA bên dưới các thẻ: PID, người dùng, GPU, loại, mức sử dụng, bộ nhớ GPU và tỉ lệ trên card, CPU, bộ nhớ máy và lệnh, sắp xếp được theo mọi cột. Davish chạy `nvidia-smi` và đọc `/proc` của các tiến trình đó mỗi 3 giây, chỉ khi đang mở tab GPU. Driver không có `pmon` thì chỉ hiện tiến trình tính toán, không có mức sử dụng; Windows ở chế độ WDDM không có bộ nhớ GPU theo từng tiến trình.
- Giao diện tiếng Đức: chọn Deutsch trong Cài đặt → Chung → Ngôn ngữ; lần đầu Davish theo máy đặt tiếng Đức.
- **Giao diện tiếng Hàn** (#327, của @wbg1991): chọn 한국어 trong Cài đặt → Chung → Ngôn ngữ; lần đầu Davish theo máy đặt tiếng Hàn. Mô tả cron giờ cũng đọc đúng với những ngôn ngữ đặt giờ sau chữ "lúc".
- **Giao diện tiếng Pháp**: chọn Français trong Cài đặt → Chung → Ngôn ngữ; lần đầu Davish theo máy đặt tiếng Pháp (Pháp, Canada, Bỉ, Thụy Sĩ). Bản dịch đầu làm bằng AI, từ nào sai hay gượng xin báo ở [Discussion #323](https://github.com/2hjaito/davish/discussions/323).
- **Sắp xếp lại Dock**: kéo một icon đã ghim dọc theo Dock để đổi chỗ, như macOS. Các icon khác dịch ra để cho thấy chỗ nó sẽ nằm, và thứ tự mới được giữ khi thả chuột. Icon chỉ đi trong khoảng giữa Launchpad và các app đang mở mà không ghim, nhấn Esc khi đang kéo để trả về chỗ cũ, còn bấm một cái vẫn mở app như trước. Các app được ghim nhưng chỉ có trên hệ điều hành của server khác vẫn giữ nguyên chỗ.
- **Giữ một widget để chỉnh sửa widget**: giữ yên một widget trên desktop nửa giây là vào chế độ chỉnh sửa widget, như màn hình chính của điện thoại, không cần qua Xem → Chỉnh sửa widget. Thả chuột lúc đó không mở gì, còn di chuột mà chưa thả thì kéo widget như trước. Bấm một cái vẫn mở app của widget như trước.
- **Server đi qua ProxyCommand** (#320, của @nullmax): server sau relay WebSocket, Cloudflare Access, AWS SSM hay bastion chỉ vào được bằng `ProxyCommand` giờ thêm được, hoặc nhập từ `~/.ssh/config` kèm lệnh của nó. Davish chạy lệnh đó trên máy này qua shell của bạn, như ssh, với `%h`, `%n`, `%p`, `%r` và `%%` được thay. Lệnh bạn gõ trong hộp thoại server chạy ngay; lệnh đến từ nhập thì được hiện trước, đúng dòng sẽ chạy, Davish hỏi một lần và hỏi lại nếu lệnh đổi. Host hoặc user có ký tự shell đọc được bị từ chối trước khi vào lệnh. Không dùng cùng server jump hay control socket.
- **Mở bằng sudo** (#177): thư mục hoặc file mà tài khoản SSH không đọc được giờ mở được. Nhấp chuột phải trong Files và chọn Mở bằng sudo…, hoặc bấm nút cùng tên cạnh lỗi quyền (Files với thư mục, Editor với file). Davish hiện đúng lệnh chỉ đọc trước (`find` để liệt kê, `stat` và `head` để đọc) rồi chạy qua sudo, hỏi mật khẩu sudo một lần mỗi phiên nếu cần. File mở kiểu này ở chế độ chỉ đọc; Sửa bằng sudo… vẫn lưu bằng root như trước, còn xóa vẫn hỏi trước.

### Sửa

- Monitor → GPU giờ đọc cả GPU AMD và Intel, không chỉ NVIDIA (#313): server có Radeon hay iGPU Intel trước đây báo "Không thấy GPU NVIDIA". Trên Linux, thẻ đọc từ kernel (`/sys/class/drm`: mức sử dụng, bộ nhớ GPU, nhiệt độ và công suất với AMD; chỉ có tên với Intel vì driver của nó không báo tải ở đó), còn bảng tiến trình đọc từ các descriptor DRM mà mỗi tiến trình đang mở (`/proc/PID/fdinfo`, nguồn nvtop dùng): thời gian GPU kể từ lần đọc trước và bộ nhớ GPU. Không có root thì chỉ thấy tiến trình của chính bạn. Trên server Windows, mọi hãng đọc từ bộ đếm GPU của Windows (tải theo engine, bộ nhớ theo card và theo tiến trình), không có nhiệt độ hay công suất. Không cài gì lên server. Chưa thử trên GPU AMD hay Intel thật; cảm ơn @tian2992 đã thử NVIDIA và gửi ảnh Intel.
- SSH agent không ký (#332, 1Password trên Windows): khi agent từ chối đăng nhập hoặc đóng kết nối trong lúc chờ bạn xác nhận khóa, Davish báo "ssh handshake failed" (không tới được), dễ làm người ta đi tìm lỗi mạng. Giờ nó báo thẳng là agent không ký, và chỉ tới hộp xác nhận của agent cùng log của chính agent.
- 1Password trên Windows không hiện hộp xác nhận cho Davish, nên mọi lần đăng nhập qua SSH agent của nó chờ một phút rồi hỏng (#332). 1Password đặt tên app xin khóa theo tiến trình cha của tiến trình giữ pipe, mà Davish mở từ Start menu hay Explorer chỉ có Explorer phía trên ("process tree is empty" trong log của 1Password). Giờ Davish mở pipe của agent qua một bản sao của chính nó chạy không cửa sổ, và 1Password hỏi "Allow Davish". Đã thử trên Windows 10 với 1Password cài từ Microsoft Store. Sửa kèm: agent trả về danh sách trống thì được hỏi lại sau một giây (1Password đang khóa thì lần đầu không trả key nào), và lỗi "không tìm thấy key" giờ nhắc mở khóa 1Password hay Bitwarden trước khi nói tới agent của Windows; bấm Ngắt kết nối khi agent đang chờ bạn thì lần đăng nhập đó dừng hẳn, không còn chờ chồng sau lần kết nối tiếp theo; tin host key của server mới không còn hiện "Something went wrong" khi lần kết nối ngay sau đó hỏng, vì lỗi đó đã có hộp báo lỗi riêng.
- Ngày tháng luôn theo một thứ tự cố định dù chọn ngôn ngữ nào (#326, của @wbg1991): app Git luôn ghi ngày commit theo kiểu Việt Nam, còn đồng hồ menu bar, ngày của file và giờ chạy cron luôn ghi ngày trước tháng. Giờ mỗi ngôn ngữ ghi theo cách của nó.
- SSH agent hỏi bạn trước (Bitwarden): Davish đóng kết nối sau 10 giây, ngay lúc hộp "Confirm SSH key usage" chưa ai kịp bấm, và không ghi gì vào log (#168). Khi agent đang ký đăng nhập, Davish giờ chờ bạn tới một phút (hoặc `DAVISH_AGENT_WAIT` nếu dài hơn), rồi cho server thêm một khoảng để trả lời sau khi đã ký. Log ghi khi agent bắt đầu ký, mất bao lâu và kết thúc ra sao; lỗi bắt tay vì lý do khác cũng được ghi. Nếu quá một phút, lỗi giờ nói rõ agent chưa ký kịp và nhắc tìm cửa sổ xác nhận của nó.
- Linux: gói tải về giờ có icon và `install-desktop.sh`, thêm Davish vào menu ứng dụng. Trên Wayland (KDE, GNOME) icon của cửa sổ lấy từ một mục desktop, nên trước đây cửa sổ không có icon (#305). Chưa thử trên desktop Wayland thật.
- Control socket: server đi qua control socket của OpenSSH không còn báo "Mất kết nối" khoảng 15 giây sau khi kết nối (#301). Yêu cầu keepalive của Davish không được proxy mux của OpenSSH chuyển đi, và nó đóng kết nối đã gửi. Davish giờ không gửi keepalive qua control socket: master tự lo cho server (`ServerAliveInterval`), và master thoát thì socket đóng, Davish vẫn phát hiện. Do @PlayerFann14 tìm ra.
- Cài đặt: một mục có lời giải thích dài và hàng nút bên cạnh làm chữ bị ép thành cột hẹp (mục "Kéo cửa sổ" dài tới 13 dòng ở tiếng Việt). Kéo cửa sổ, Khi mở Davish, Số dòng cuộn, Giữ cảnh báo và Quên mật khẩu sudo giờ đặt nút bên dưới chữ, giống mục Mức hiệu năng phía trên (#304).
- Docker: nút **‹ Container** trên trang của một container lại quay về bảng; trước đây bấm không có tác dụng (#310). Menu của app đọc container của trang sau khi việc quay lại đã bỏ nó đi, và lỗi đó chặn trang đóng lại. Các mục một app thêm vào menu bar giờ cũng biến mất khi phần cửa sổ của chúng đóng; trước đây chúng bị bỏ lại.
- Tất cả server → Bản đồ: bản đồ không có lề nên các thẻ dính sát mép sidebar và mép cửa sổ. Giờ có lề giống danh sách server. Tiêu đề từng hiện hai lần và có hai nút làm mới; giờ tiêu đề là "tên map" ở thanh trên của cửa sổ, và nút làm mới ở đó đọc lại bản đồ (trước đây nó chỉ tải lại danh sách server).
- Xóa một server giờ nêu tên các server khác đang đi qua nó (jump host) và sẽ chuyển sang kết nối thẳng, để thấy điều đó trước khi xác nhận. Phần rà soát còn lại sau #296 không thấy gì cần đổi ở lối tắt script, bộ cập nhật (checksum có chữ ký, không hạ phiên bản) hay đặt lại khóa app.

## [1.15.2] - 2026-11-26

### Thêm

- **Ảnh làm hình nền desktop** (M53): Cài đặt → Giao diện có mục **Ảnh** dưới màu nền: chọn một ảnh PNG, JPEG hoặc WebP (dưới 50 MB) từ máy bạn. Ảnh được thu nhỏ về 2560 px và giữ trên máy này, không tải lên đâu, còn **Làm tối ảnh** làm ảnh tối đi (tối đa 70%) để icon và chữ vẫn dễ đọc. **Cài đặt → Hiệu năng → Ảnh nền** tắt riêng được: Beautiful và Balanced hiện ảnh, Light thì không, và khi chưa chọn ảnh thì không đổi gì và không tốn gì. Trên máy Mac dùng để phát triển, một ảnh tốn thêm khoảng 30 MB bộ nhớ và không đo được thêm CPU hay rớt khung (bench render, 3 lần: `scripts/bench.sh --wallpaper`, ai cũng chạy được trên máy mình).
- **Kéo cửa sổ** (#262): Cài đặt → Hiệu năng có thêm một cài đặt cho cách cửa sổ đi theo chuột khi kéo. **Trực tiếp** như trước. **Đơn giản** vẫn di chuyển cửa sổ nhưng tắt kính cho tới khi thả. **Viền** chỉ di chuyển một đường viền và đặt cửa sổ vào đó khi thả, cho máy vẽ cửa sổ bằng CPU, nơi kéo một cửa sổ mờ lớn thì chậm. Viền có nền mờ bên trong, **Tô nền viền** tắt nền đó để kéo nhẹ nhất. Mặc định là Trực tiếp nếu bạn không đổi, và các mức hiệu năng không đổi.
- **Logo hệ điều hành cạnh tên server**: thẻ và danh sách trong Tất cả server, cùng menu chọn server, hiện logo hệ điều hành mà mỗi server chạy (Ubuntu, Debian, Fedora, Arch, Windows, macOS và nhiều hơn). Davish đọc từ `/etc/os-release` khi server kết nối rồi nhớ lại; server chưa biết hệ hoặc không có logo riêng thì hiện hình server đơn giản
- **Chọn cái gì mở khi Davish khởi động** (#273, #281): Cài đặt → Chung có mục **Khi mở Davish**: **Tất cả server** hiện danh sách server, **Server cuối** mở và kết nối server bạn dùng lần trước (như Davish vẫn làm), còn **Không gì** mở workspace của server cuối mà không kết nối, cho server sau VPN hoặc đang chạy thật. Bản cài mới mở Tất cả server; nếu bạn đã có server thì giữ Server cuối.
- **Tắt đăng nhập bằng mật khẩu từ An ninh**: Đăng nhập bằng mật khẩu ở An ninh giờ là một công tắc thay vì một lệnh gõ trong terminal. Tắt thì thử key đăng nhập được qua một kết nối mới, sao lưu cấu hình sshd, thêm một file, kiểm tra bằng `sshd -t` và `sshd -T`, reload sshd rồi thử lại key, và hoàn tác nếu key không còn đăng nhập được. Không cho tắt khi một khối `Match` hoặc `AuthenticationMethods` sẽ khiến người ta bị khóa hoặc thay đổi không có tác dụng, hoặc khi Davish đang đăng nhập bằng mật khẩu. Hộp thoại hiện cả script trước, và cùng công tắc đó bật lại
- **Nhân bản server** (#257): icon sao chép trên thẻ hoặc hàng trong Tất cả server mở hộp thoại thêm server đã điền sẵn từ server đó, tên thành `tên (copy)`, nên chỉ gõ chỗ khác biệt. Chưa lưu thì chưa tạo gì. Mật khẩu, passphrase của key và control socket không được sao chép.
- **Kết nối qua control socket của OpenSSH** (#240): với kiểu đăng nhập chỉ chạy được qua OpenSSH, như agent cấp chứng chỉ theo yêu cầu (authentik), hộp thoại server có ô **Nâng cao: dùng control socket của ssh**. Bạn tự chạy một master (`ssh -M -S <đường dẫn> -fN user@host`) rồi đưa đường dẫn của nó cho Davish: Davish gắn vào kết nối đó, nên OpenSSH lo việc đăng nhập và Davish không bao giờ thấy thông tin đăng nhập của bạn. Nó thay thế phần xác thực của server đó, và chỉ có trên Linux và macOS. Đã thử với authentik bởi @PlayerFann14.

### Đổi

- Disk → Dọn dẹp: trước khi chạy, hộp xác nhận liệt kê các file sẽ bị xóa (200 file lớn nhất, kèm dung lượng) cho log cũ, log container, core dump, file tạm và `~/.cache`. Danh sách lấy từ đúng cách chọn file của lệnh xóa, chỉ đọc. Khi đọc mà chưa có quyền root, hộp báo rõ. Câu cũ nói log đang ghi không bị đụng tới là sai nên đã bỏ (#296).
- Khi dùng ảnh làm hình nền, menu bar giờ theo độ sáng của ảnh chứ không theo giao diện sáng/tối: chữ sáng trên kính khói khi ảnh tối, chữ tối trên kính sáng khi ảnh sáng, để nhãn, icon và đồng hồ luôn dễ đọc (như macOS). Độ sáng được tính một lần lúc chọn ảnh, từ dải trên cùng và mức làm tối, và chỉ khi kính còn trong suốt.
- Các chỉ số trên thanh menu (CPU, RAM, Ổ đĩa, mạng) to hơn: vòng, số trong vòng và tên tăng khoảng một phần mười, dễ đọc hơn (#288).
- Nhật ký giờ ghi lại khi không kết nối được SSH agent và vì sao (ví dụ pipe của Windows đang bận hoặc không có), để nhìn log biết được "không có agent" khác "có agent nhưng không mở được", và agent trả lời sau bao lâu. Agent chờ bạn mở khóa hoặc xác nhận, như của Bitwarden, có thể cần hơn 5 giây Davish chờ: chạy Davish với `DAVISH_AGENT_WAIT=60` (giây, từ 1 đến 300) để chờ lâu hơn (#168).

### Sửa

- An ninh: Chặn và Ban từ chối địa chỉ có thể khóa bạn ra ngoài: `0.0.0.0/0` và các dải quá rộng khác, loopback, và địa chỉ Davish đang dùng để kết nối (server báo qua `SSH_CLIENT`). Chạy trên nhiều server: bước gõ xác nhận giờ cũng áp cho `apt remove/purge`, `find -delete`, `xargs`, `mv`, `cp`, `sed -i`, `tee`, `docker compose down`, `git reset --hard`, `ufw disable` và các lệnh tương tự. Database: từ chối xóa database hệ thống (`mysql`, `postgres`, `admin`…), và khôi phục MongoDB nói rõ là thay thế từng collection cùng tên.
- Disk: rà lại các mục dọn sau #296. File tạm giờ phải không được đọc lẫn sửa suốt 7 ngày và bỏ qua `/tmp` riêng của dịch vụ. Dọn container đã dừng và volume không dùng của Docker có danh sách xem trước. Các chuỗi hứa quá giờ nói rõ cái gì sẽ mất: image tự build không tải lại được, log container mất lịch sử, `~/.cache` có thể chứa thứ tải về rất nặng. Nginx: xóa chứng chỉ Let's Encrypt của site giờ nói rõ Davish không thấy được mail server hay chương trình khác có thể đang dùng nó.
- Tất cả server: danh sách cuộn lại được khi các server cao hơn cửa sổ, ở cả dạng thẻ và dạng bảng. Ở bản 1.15.1 nó bị cắt ở mép cửa sổ và không tới được các server bên dưới (#256).
- Key `.ppk` của PuTTY dùng làm private key của server giờ được báo rõ cách chuyển đổi (PuTTYgen → Conversions → Export OpenSSH key), thay vì "không đọc được private key" chung chung (#264). Davish vẫn chưa tự đọc được `.ppk`.
- Disk: dọn "log đã xoay vòng" không còn xóa nhầm file như volume lưu trữ đang ghi của PCP (`20261125.00.10.0`). Trước đây mọi tên kết thúc bằng `.0`-`.9` đều khớp; giờ chữ số phải đứng sau một chữ cái, như `syslog.1` hay `auth.log.2` (#296).

## [1.15.1] - 2026-11-24

### Thêm

- **Nhãn server** (#243): gắn một nhãn ngắn như `local`, `staging`, `prod` hoặc tên bạn tự đặt (tối đa 24 ký tự) vào server, trong hộp thoại thêm/sửa server; màu của nhãn là màu server có sẵn. Nhãn hiện cạnh tên server trên menu bar, trong menu chọn server, ở Tất cả server và trên thanh tiêu đề của cửa sổ, kèm một vạch màu mảnh dưới menu bar, để biết mình đang ở môi trường nào. Menu chọn server và Tất cả server có thêm bộ lọc theo nhãn khi có từ hai nhãn trở lên. Server không có nhãn giữ nguyên như cũ.
- **Nhóm server** (#243): trong hộp thoại thêm/sửa server có ô **Nhóm** (một cấp, tối đa 40 ký tự, gợi ý các nhóm đang dùng). Cửa sổ **Tất cả server** giờ dùng bố cục như Docker: thanh bên lọc theo trạng thái kết nối (Tất cả, Đã kết nối, Bị lỗi, Chưa kết nối), theo nhóm và theo nhãn, mỗi mục có số đếm. Server cùng nhóm nằm dưới một tiêu đề thư mục gập được (nhớ lần gập gần nhất, kèm số server đang chạy và số cảnh báo), cả ở dạng thẻ lẫn dạng bảng. Tìm kiếm khớp cả nhóm. Không có server nào có nhóm thì danh sách trông như cũ. Menu chọn server trên thanh menu cũng xếp theo nhóm, gập được, và phím `⌘1…⌘9` đánh số theo đúng thứ tự đang hiện (nhóm A là 1, 2, 3, nhóm B là 4, 5, 6); không dùng nhóm thì không đổi gì.

### Đổi

- Trong Tất cả server, bộ lọc nhãn chuyển từ thanh nút sang thanh bên, các nút Thêm, Nhập và Chạy lệnh thành icon trên thanh công cụ, và nút Thẻ/Bảng thành hai icon như Docker.
- Chấm trạng thái trong menu chọn server giờ chỉ có một màu, là trạng thái kết nối, và chữ dưới tên server bỏ đi (rê chuột vào chấm để xem). Màu riêng của server, vốn đã có chip nhãn mang, hiện thành một vạch mảnh ở mép dòng khi server chưa có nhãn. Các phím `⌘1…⌘9` thẳng một cột, và số server của một nhóm nằm sát tên nhóm.

### Sửa

- Server có tên đăng nhập chứa `@` giờ lưu và nhập từ `~/.ssh/config` được: Mac gia nhập thư mục công ty (`whoami` ra `jane.doe@example.com`), đăng nhập `user@realm` của SSSD hoặc FreeIPA. Tên dài tối đa 64 ký tự (#249, cảm ơn @andre0xFF).

## [1.15.0] - 2026-11-23

### Thêm

- App **Widget** (Launchpad, Spotlight, Dock nếu bạn ghim): thư viện các widget có xem trước trực tiếp, số lượng mỗi loại đang có trên desktop của server đang dùng, và nút thêm cỡ nhỏ hoặc vừa. Icon là ba thẻ trắng trên nền xanh lá.
- Widget **Docker**: bao nhiêu container đang chạy, và cái nào lỗi health hoặc khởi động lặp (cỡ nhỏ, hoặc cỡ vừa kèm tên). Nó đọc `docker ps` mỗi phút một lần khi Davish đang ở phía trước và đọc lại khi bạn quay lại, cho từng server có widget này, và không bao giờ hỏi mật khẩu sudo; server không có Docker hoặc cần sudo thì bị bỏ qua cho đến khi bạn quay lại. Đây là widget duy nhất chạy lệnh. Không có trên server Windows.
- Widget **Services**: bao nhiêu service đang chạy dưới dạng thanh màu, và cái nào lỗi hoặc khởi động lặp, cỡ nhỏ hoặc vừa. Nó đọc `systemctl list-units` mỗi phút một lần khi Davish đang ở phía trước và đọc lại khi bạn quay lại, cẩn thận như widget Docker (không bao giờ hỏi mật khẩu sudo, server không có systemd thì bị bỏ qua). Docker và Services dùng chung một đoạn mã đọc.
- Widget **Ổ đĩa**: ổ đĩa đầy nhất đầy bao nhiêu kèm vòng đo (cỡ nhỏ), hoặc mọi ổ đĩa với thanh và dung lượng (cỡ vừa). Nó đổi sang vàng và đỏ khi gần tới và vượt ngưỡng cảnh báo ổ đĩa trong Cài đặt → Cảnh báo, nên đỏ đúng lúc cảnh báo sẽ báo. Nó dùng chung collector với Monitor: không có lệnh riêng.
- Widget trên desktop: **Xem → Thêm widget: Monitor** đặt CPU, hoặc CPU, RAM và mạng kèm biểu đồ 15 phút, lên desktop của server đang dùng; Kéo một widget để di chuyển, như kéo icon; **Xem → Chỉnh sửa widget** còn để đổi cỡ nhỏ hoặc vừa, và xóa. Mỗi loại có màu và biểu tượng riêng nên dễ phân biệt. Mỗi server có widget riêng. Tắt ở mức hiệu năng Nhẹ, hoặc tắt riêng trong Cài đặt → Hiệu năng → Nâng cao.
- Cài đặt theo từng app. Terminal: bảng màu (Davish, Phosphor, Solarized, Dracula), font riêng, kiểu con trỏ và nhấp nháy, nền đặc và số dòng cuộn lại (1.000, 5.000 hoặc 20.000). Editor: cỡ chữ, xuống dòng, số dòng, dấu cho khoảng trắng và tab, và phím Tab chèn gì. Files: hiện hoặc ẩn các tên bắt đầu bằng dấu chấm.

### Đổi

- Monitor không hỏi server danh sách tiến trình khi cửa sổ không hiện trên màn hình (đã thu nhỏ, ở server khác, hoặc Davish bị ẩn).

### Sửa

- Widget nằm ngay dưới menu bar và cách mép phải, cách thanh menu một khoảng bằng nhau, dù cửa sổ rộng bao nhiêu. Trước đây một hàng phía trên bị để trống và khoảng cách bên phải đổi theo cửa sổ.
- Terminal: màu xám của stack trace, mốc thời gian và gợi ý (ANSI bright black) đọc được trên nền kính tối; bảng màu Davish giờ đặt đủ mọi màu ANSI.
- Terminal: tiến trình của deploy hoặc script nằm trên thanh tiêu đề, cạnh các tab, thay vì nổi lên trên output và che đầu bên phải của những dòng đầu.
- Nhãn phím tắt ghi `Ctrl+Shift+U` và `Ctrl+Alt+L` ngoài Mac, Touch ID chỉ được nhắc trên macOS, nút ⋮ trên thanh công cụ Git và Docker giống các nút bên cạnh, và vài chỗ lệch bố cục (nút Bản đồ ở Tất cả server, chú thích của Disk) đã hết.
- Trình duyệt: trang chuyển hướng bằng đường dẫn tương đối (ví dụ `/` sang `/ui/`, hay thêm dấu `/` cuối) không còn báo "this address only opens inside Davish" (403).

## [1.14.11] - 2026-11-21

### Thêm

- Giao diện: 8 màu hình nền (thêm hồng, vàng, xanh trời, xám) và vòng màu đầu hàng để chọn màu bất kỳ bằng bộ chọn màu của hệ điều hành. Màu mới chuyển dần trong nửa giây.
- Hiệu năng: **Kiểm tra lại** đo khung hình với mức Đẹp rồi nói mức nào hợp với máy này (Đẹp, Cân bằng hoặc Nhẹ), kèm số khung hình/giây và nút dùng ngay.

### Đổi

- Tài khoản: tên nằm dưới ảnh, bấm để sửa ngay tại chỗ. Rê chuột vào ảnh hiện máy ảnh, bấm để chọn ảnh mới hoặc xóa ảnh.
- Ảnh đại diện lưu ở 256 px nên nét trên màn hình Retina (chọn lại ảnh một lần để có bản nét).

### Sửa

- Icon và chữ trong cửa sổ không còn mờ sau khi thu nhỏ rồi mở lại, hoặc khi cửa sổ nằm ở vị trí lẻ điểm ảnh.
- Thanh menu, Dock và icon trên desktop đổi theo màu hình nền ngay, không phải chờ hay chuyển cửa sổ.
- Tên dài không còn tràn khỏi sidebar Cài đặt, màn hình khóa và màn hình ngủ.

## [1.14.10] - 2026-11-21

### Sửa

- Danh sách không có khung chi tiết dùng hết chiều ngang cửa sổ: Bảo mật hiện đủ 5 thẻ trên một hàng, bảng Docker không còn bị cắt mất cột Thao tác.

## [1.14.9] - 2026-11-20

### Thêm

- Git: tài khoản ở đầu sidebar, kèm ô tìm repo. Trang tài khoản cho biết người dùng SSH, tên và email git, có lưu token HTTPS không, các key trong `~/.ssh` và tài khoản GitHub/GitLab mà key của server đăng nhập được (chỉ đọc, mỗi host hỏi riêng, host không kết nối tới thì ẩn).
- Git: repo được nhóm theo user hoặc org của remote, nhóm của tài khoản server đang đăng nhập đứng đầu, repo chưa có remote ở cuối.
- Cài đặt: mục **Tài khoản** ở đầu sidebar với họ tên, ảnh đại diện và mật khẩu khóa app (chuyển từ Bảo mật sang). Tên và ảnh chỉ lưu trên máy này, hiện ở màn hình khóa và màn hình ngủ.

### Đổi

- Git: Clone chạy bằng một nút khi server đã có key được chấp nhận hoặc repo public, xong thì mở luôn repo mới. Repo cần token mới gõ sẵn lệnh vào Terminal như trước.
- Cài đặt: thẻ Davish trước đây mở trang Chung nên bị trùng; giờ là **Về Davish** ở cuối sidebar, chứa phiên bản, giấy phép và phần cập nhật.
- Màn hình ngủ hiện ảnh và tên của bạn như macOS; đã bật khóa app thì thức dậy sẽ hỏi mật khẩu.

## [1.14.8] - 2026-11-19

### Đổi

- Cài đặt dựng lại theo kiểu System Settings của macOS: sidebar có ô tìm kiếm và icon màu cho từng mục (Chung, Giao diện, Hiệu năng, Thanh menu, Dock, Terminal, Editor, Cảnh báo, Bảo mật), bên phải là trang của mục đó với các nhóm thẻ, nút lùi/tiến giữa các trang đã xem. Chế độ sáng/tối chọn bằng ảnh xem trước, số liệu thanh menu bật tắt từng dòng. Ngôn ngữ và Cập nhật chuyển sang Chung, khóa app và sudo sang Bảo mật. Davish nhớ mục mở gần nhất.

### Sửa

- Tất cả server giờ mở bằng `⌘O` (Ctrl+O). Trên Windows, khung web giữ Ctrl+0 cho việc phóng to thu nhỏ và không chuyển cho Davish, nên `⌘0` của bản 1.14.7 không làm gì. Cảm ơn @HungNth (#209).
- Docker: bảng container giờ hiện đúng icon của từng project compose như dạng thẻ, kể cả project chạy image tự build (trước đó chỉ hiện chữ cái đầu).

## [1.14.7] - 2026-11-18

### Sửa

- Tất cả server giờ mở bằng `⌘0` (Ctrl+0), cạnh `⌘1`…`⌘9` cho từng server. Bản 1.14.3 đặt nó vào `⌘⇧S`, trùng với Dịch vụ nên chỉ một trong hai chạy; `⌘⇧S` trả lại cho Dịch vụ. Cảm ơn @HungNth (#202).
- Editor: ô tìm, ô thay, các nút và tùy chọn của thanh tìm kiếm dùng cỡ chữ của giao diện thay vì khoảng 9px, đọc được mà không phải phóng to. Cảm ơn @HungNth (#202).

## [1.14.6] - 2026-11-18

### Thêm

- Database: lưới dữ liệu SQLite sắp xếp được (bấm tiêu đề cột: tăng, giảm, bỏ) và lọc theo chữ một cột có chứa. Davish tự dựng câu SQL từ tên cột có thật trong bảng, vẫn không có ô gõ SQL, vẫn chỉ đọc 100 dòng mỗi lần.

### Sửa

- Chạy lệnh trên nhiều server: bấm Dừng ngay lúc lệnh vừa khởi động có lúc không dừng được và giữ cả lượt chạy tới khi lệnh tự xong. Giờ Davish gửi tín hiệu dừng thẳng tới lệnh trên server, và nếu server vẫn giữ phiên thì job được coi là đã dừng sau 5 giây.

### Thay đổi

- Linux: cửa sổ giờ được vẽ bằng GPU (mặc định của WebKitGTK), nên cuộn, kéo cửa sổ và lớp kính mờ mượt hẳn thay vì do CPU vẽ. Trước đây Davish giữ cách né lỗi của Wails là tắt hẳn GPU cho mọi máy. Đã thử trên card Intel và AMD; với driver NVIDIA độc quyền, nơi lỗi cũ xảy ra, GPU vẫn tắt mặc định, đặt `DAVISH_WEBVIEW_GPU=always` để bật (kèm `WEBKIT_DISABLE_DMABUF_RENDERER=1`, trừ khi bạn tự đặt). `DAVISH_WEBVIEW_GPU=never` tắt GPU trên bất kỳ máy nào, và log của app ghi chế độ đã dùng kèm lý do. Cảm ơn @tian2992 đã phát hiện và thử trên Intel, AMD và NVIDIA (#181, #159, #185).

## [1.14.5] - 2026-11-18

### Thêm

- Docker: bảng container gọn và dễ đọc hơn. Mỗi dòng có logo công nghệ, tên kèm image ở dòng dưới, trạng thái có chấm màu, cổng dạng `8080→80` bấm để mở, cột Tạo, và nút khởi động lại, dừng/chạy, xóa, thêm luôn hiện. Container của một compose project nối với project bằng đường dạng cây. Cột ID chuyển vào trang chi tiết.

### Sửa

- Cửa sổ: ba nút đóng, thu nhỏ, phóng to vẽ lại theo đúng kiểu macOS (viền đậm hơn quanh nút, glyph đặc sắc nét ở 12px, màu riêng khi nhấn và khi cửa sổ không focus). Chỉ đổi màu fill nên hover và nhấn nhẹ hơn trước, không còn dùng `filter`.

## [1.14.4] - 2026-11-18

### Thêm

- Database: bấm tên một bảng SQLite để xem dữ liệu dạng lưới, chỉ đọc, 100 dòng mỗi trang. Chữ dài bị cắt ở 200 ký tự và BLOB chỉ hiện kích thước, lệnh chỉ chạy khi bấm, nên app không nặng thêm.

## [1.14.3] - 2026-11-17

### Thêm

- Tất cả server: xem dạng **Danh sách** gọn bên cạnh dạng thẻ (nhớ lựa chọn), thêm, nhập, sửa và **ngắt kết nối** server ngay trong cửa sổ, và phím tắt **⌘⇧S** (Ctrl+Shift+S) để mở nó. Menu chọn server cũng có nút ngắt kết nối cạnh mỗi server đang kết nối. Theo góp ý của @HungNth và @tian2992 (#178).
- Database: khi server chưa có `sqlite3`, phần SQLite hiện luôn lệnh cài như MariaDB và Postgres thay vì bảo vào Gói phần mềm. Mỗi engine và phần SQLite nằm trong một thẻ riêng.

### Sửa

- Monitor: đường và vùng màu của biểu đồ (Bộ nhớ, CPU, GPU, Mạng, Ổ đĩa và các biểu đồ nhỏ ở Tổng quan) không còn tràn qua mép trái của thẻ. Cảm ơn @thanhtrung5763 (#186).
- macOS và Linux: bôi đen và copy được lệnh hiển thị trong hộp xác nhận, inspector và hộp báo lỗi.

## [1.14.2] - 2026-11-17

### Sửa

- Linux: cửa sổ Davish có icon của app trên thanh tác vụ và Alt+Tab, thay vì icon mặc định của X11 (#181).

## [1.14.1] - 2026-11-17

### Thêm

- Cài đặt → Hiệu năng: bốn chế độ **Tự động**, **Đẹp**, **Cân bằng** và **Nhẹ** thay cho hai công tắc Giảm hiệu ứng kính và Giảm chuyển động. Mỗi chế độ đặt sẵn độ mờ kính, bóng cửa sổ, nền đặc, các mảng màu hình nền và chuyển động; **Nâng cao** chỉnh từng thứ riêng, và trên Linux có thêm hai tùy chọn của WebKitGTK, áp dụng sau khi khởi động lại. **Tự động** giữ giao diện đầy đủ, đo khoảng 1,5 giây khung hình lúc mở app mà không chặn gì, và gợi ý chuyển sang Nhẹ (Dùng Nhẹ / Để sau) khi máy vẽ bằng phần mềm hoặc rớt khung hình; **Đo lại** đo thêm lần nữa. Cảm ơn @tian2992 (#176).

### Sửa

- Terminal: khi bật tăng tốc GPU, ký tự vừa gõ hoặc màn hình một chương trình để lại lúc thoát (ví dụ `btop`) không còn chờ tới lần bấm phím hoặc click kế tiếp mới hiện (#175).
- Giảm hiệu ứng kính giờ dùng nền đặc và bóng ngắn nên vẽ nhẹ hơn thật: nền 96% vẫn phải trộn với hình nền ở mỗi khung hình, và bóng sâu bị vẽ lại khi cuộn. Cảm ơn @tian2992 (#174).

## [1.14.0] - 2026-11-17

### Thêm

- Tất cả server: **Chạy lệnh…** chạy một lệnh trên nhiều server, mỗi server một tab terminal, tối đa 4 server cùng lúc. Tab nào hỏi lại (mật khẩu sudo, `[Y/n]`) thì được đưa lên để bạn trả lời ngay trong tab; Davish không bao giờ tự nhập mật khẩu sudo khi chạy nhiều server. Hộp xác nhận liệt kê đủ server và đúng lệnh, phải gõ số server khi chạy từ 3 server hoặc lệnh trông nguy hiểm. Có exit code từng server, Dừng tất cả, Chạy lại trên server lỗi, và **Cập nhật package** theo trình quản lý package của từng server với `sudo -n`. Mỗi server một dòng trong Nhật ký lệnh.
- Nhật ký lệnh: **Chỉ lệnh thay đổi server** (bật sẵn) ẩn lệnh đọc và polling, và **Xuất script…** biến các lệnh được tick thành bash script chạy lại chúng, mỗi lệnh qua một `ssh -t` riêng để sudo hỏi được. Mỗi server một khối, sudo của Davish viết lại thành `sudo` thường, nội dung gửi qua stdin chỉ để lại comment (không bao giờ được lưu), lệnh lỗi chỉ xuất khi bạn chọn kèm. Sao chép hoặc lưu thành file chạy được.
- Files: ô tìm có ba phạm vi. **Thư mục này** lọc như trước; **Cả cây** tìm tên file trong mọi thư mục con bằng `find`; **Nội dung** tìm dòng chứa chữ đó bằng `grep` (bỏ qua file nhị phân, `.git`, `node_modules`). Nhấn Enter để tìm trên server: tối đa 500 kết quả trong 30 giây, hiện đúng lệnh đã chạy, có nút Dừng và số chỗ không có quyền đọc. Kết quả nội dung mở Editor đúng dòng; nút thư mục đưa về thư mục chứa file. Chỉ đọc, không thử lại bằng sudo.
- Logs: **Tìm trong toàn bộ** (hoặc Enter trong ô lọc) tìm trong cả lịch sử của file, journal hay container ngay trên server, không chỉ 200 dòng đang hiện, và trả 500 dòng khớp gần nhất. Với file, bấm một kết quả để đọc các dòng xung quanh, lật trang trước/sau mà không tải cả file về (file log vài GB vẫn nhanh).
- Nhập server từ Ansible inventory (INI): tab mới trong hộp nhập, cạnh `~/.ssh/config`. Đọc `ansible_host`, `ansible_user`, `ansible_port`, file key và `ProxyJump` trong `ansible_ssh_common_args`, có tính biến của group, group con và dải như `web[01:03]`; chọn cả group một lần. File chỉ được đọc; mật khẩu trong file không bao giờ được đọc, host dùng template, giá trị Vault hoặc kết nối không phải SSH được liệt kê là bỏ qua kèm lý do. Inventory YAML báo rõ là chưa hỗ trợ.

### Sửa

- Database: server chưa có sqlite3 thì hộp Dò đưa luôn lệnh cài sqlite3 theo trình quản lý package của server, kèm nút Chạy trong Terminal (hộp Dò tự đóng để Terminal không bị che), thay vì chỉ bảo đi cài trong Gói phần mềm. Các mục trong app Database hiện thành từng thẻ.
- macOS và Linux: bôi đen và sao chép được chữ ở những chỗ đáng lẽ chọn được (đường dẫn file trong hộp Dò, lệnh trong các hộp xác nhận, diff của Git…). WebKit chỉ đọc `-webkit-user-select`, nên trước đây những chỗ này không chọn được.
- Menu chọn server: nhiều server thì danh sách tự cuộn, các mục Tất cả server, Thêm server, Nhập luôn nằm trong tầm bấm (#178).

## [1.13.10] - 2026-11-16

### Sửa

- Cài Docker từ Setup giờ cài kèm plugin compose (thiếu gói compose thì vẫn cài Docker). Hộp thoại HTTPS của Nginx kiểm tra certbot trước và đưa lệnh cài nếu chưa có, thay vì một lệnh certbot chắc chắn lỗi. Setup cho biết công cụ đã được cài hay chưa, và không còn báo lỗi đúng lúc công cụ chưa cài. Docker cũ hơn 23 khi xem volume báo "Docker quá cũ" thay vì lỗi khó hiểu.
- Windows: chế độ đăng nhập **Automatic** giờ đọc được các file key mặc định trong `~\.ssh` (`id_ed25519`, `id_ecdsa`, `id_rsa`). Trước đây đường dẫn có dấu `\` không được mở rộng thành thư mục home nên các file này không bao giờ được thử (#168).
- SSH agent không trả lời (pipe không ai phục vụ, agent đang chờ mở khóa vault) không còn làm kết nối treo ở "Đang kết nối…": sau 5 giây Davish bỏ qua agent, thử các file key và ghi lý do vào log (#168).
- Đường dẫn key trỏ vào một thư mục (ví dụ `~/.ssh`) giờ báo rõ là cần chọn file private key bên trong, thay vì "Incorrect function" trên Windows (#168).

## [1.13.9] - 2026-11-14

### Sửa

- Windows: chế độ đăng nhập **Automatic** dùng được key trong SSH agent của Windows (dịch vụ “OpenSSH Authentication Agent”, và agent của 1Password, Bitwarden cùng chạy trên pipe đó). Trước đây Davish chỉ tìm agent qua `SSH_AUTH_SOCK`, mà Windows không đặt biến này, nên chỉ thử các file key trong `~/.ssh` (#164). Không tìm thấy key thì thông báo chỉ cách bật dịch vụ.

## [1.13.8] - 2026-11-14

### Sửa

- Dùng được private key mã hóa bằng aes256-gcm, aes128-gcm, chacha20-poly1305, aes128/192-ctr hay aes128/192-cbc (kiểu `ssh-keygen -Z`, Termix và vài công cụ khác tạo ra): trước đây Davish chỉ đọc được key aes256-ctr và aes256-cbc, còn lại báo "unknown cipher" (#162). Passphrase đã lưu không mở được key thì giờ báo đúng như vậy, thay vì "Không đọc được file private key".

## [1.13.7] - 2026-11-14

### Thêm

- Git: mỗi commit trong lịch sử có ảnh tác giả, là avatar GitHub nếu email dạng noreply, không thì Gravatar của email, nằm trên chữ cái đầu tô màu theo tên (không tải được ảnh hay máy offline thì giữ chữ cái). Để tìm ảnh, email tác giả (hoặc mã băm SHA-256 với Gravatar) được gửi tới máy chủ ảnh của GitHub hay Gravatar. Cuộn gần cuối thì tự tải thêm commit, tới 1000 commit; nút Tải thêm chỉ hiện khi vượt mức đó.
- App có danh sách và chi tiết (Git, Dịch vụ, Docker…): kéo đường chia giữa hai bên để nới hay thu hẹp danh sách, nhớ riêng từng app; nhấp đúp để đặt lại, phím mũi tên cũng di chuyển được.

### Thay đổi

- Thanh cuộn là một viên thuôn mảnh, mờ khi để yên, rõ hơn khi rê chuột vào vùng đó và rõ nhất khi rê lên chính thanh cuộn.

### Sửa

- Kết nối: server không kết nối được thì hiện hộp thoại nói rõ lý do, kèm một báo cáo (phiên bản Davish, hệ điều hành, cách xác thực, mã lỗi, nguyên nhân kỹ thuật, các dòng log kết nối) bôi đen hoặc sao chép được để gửi khi báo lỗi. Trong đó không có mật khẩu, key, địa chỉ server hay tên user, thư mục home hiện thành `~`. Bấm vào dòng lỗi màu đỏ trên thẻ server để mở lại. Trước đây có lỗi chỉ báo "Đã có lỗi xảy ra." và mất luôn nguyên nhân, kể cả trong log (#162).
- File private key lưu bằng Notepad (có BOM ở đầu) không đọc được; giờ đã đọc được.

## [1.13.6] - 2026-11-13

### Thêm

- Docker: xem container dạng thẻ, mỗi project compose (hoặc container chạy riêng) một thẻ có logo công nghệ khi nhận ra image (n8n, WordPress, Postgres…), số container đang chạy, image, cổng publish bấm để mở trong Trình duyệt, CPU và RAM; viền đỏ khi có container khởi động lặp, bấm thẻ để xem và điều khiển từng container. Thẻ của project compose lấy favicon của chính dự án, hoặc framework trong `package.json`, `requirements.txt`, `composer.json`, `Gemfile`, `go.mod`… (Next, Nest, Express, Django, FastAPI, Laravel…), bằng cách đọc thư mục project qua SFTP; không chạy lệnh nào. Nút Thẻ/Bảng trên thanh công cụ, mặc định là bảng, Davish nhớ lựa chọn.
- Tất cả server: nút **Bản đồ** trên thẻ server đã kết nối cho thấy request đi đường nào: mỗi site nginx là một chuỗi `tên miền → nginx :443 → :3000 → container (stack)`, site tĩnh kèm thư mục, và các cổng mở ra ngoài mà không đi qua proxy. Cảnh báo lên đầu: cổng database mở ra Internet, upstream không ai nghe, chứng chỉ hết hạn trong 14 ngày, mỗi cảnh báo có nút mở đúng app để sửa. Bên dưới là những gì đang chạy và các ổ đĩa. Chỉ đọc. Từ 4 server trở lên có ô lọc theo tên và xếp server có cảnh báo lên trước.
- Monitor → Tổng quan: thông tin máy gộp vào cuối trang (bỏ mục Thông tin riêng và dải Tải · Thời gian hoạt động · Swap · GPU: load nằm dưới số CPU, swap đang dùng và GPU vào thẻ Phần cứng, GPU chỉ hiện khi có), bốn thẻ Hệ thống (khởi động lúc, múi giờ, systemd, ai đang đăng nhập), Phần cứng (số nhân, luồng, socket), Ổ đĩa (ổ vật lý NVMe/SSD/HDD/ảo, model, dung lượng, phân vùng và mount; mount nào chứa dữ liệu Docker và volume/bind mount của project nào, qua `docker info` và `docker inspect` ghi vào Nhật ký lệnh) và Mạng (interface LAN, VPN, Docker kèm IP, gateway, DNS). Chỉ đọc qua `lsblk`, `ip` và `/proc`.
- Launchpad: hàng **Gần đây** ở đầu tab Tất cả, gồm 5 app mở gần nhất (từ Dock, Spotlight hay Launchpad), nhớ qua các lần mở app.
- Cài đặt → Dock: đặt Dock ở cạnh dưới, trái, phải hoặc trên (cửa sổ, thông báo chừa chỗ; tự ẩn hiện lại khi chạm đúng cạnh đó), và công tắc nền Dock trong suốt chỉ còn các icon.

### Sửa

- Logs: bôi đen để copy được rồi. Trên macOS và Linux, WebKit chỉ đọc thuộc tính `-webkit-user-select` nên mọi dòng log bị khóa chọn. Khi đang có vùng chọn, log tạm đứng yên (không cuộn, không thêm dòng) để vùng chọn không trượt, bỏ chọn thì chạy tiếp; `⌘C` copy đúng từng dòng kể cả xuống dòng. Thêm nút Sao chép các dòng đang hiện (theo bộ lọc).

## [1.13.5] - 2026-11-12

### Thay đổi

- Mật khẩu sudo tự được quên sau 15 phút không dùng, tính riêng từng server, giống chính sudo; trước đây Davish giữ tới khi ngắt kết nối hoặc khóa app. Chọn 5 phút, 1 giờ hoặc cả phiên trong Cài đặt → Khóa app → Quên mật khẩu sudo. Hỏi trạng thái sudo không tính là dùng.

## [1.13.4] - 2026-11-11

### Sửa

- Docker: đăng nhập bằng user không thuộc nhóm `docker` thì danh sách container, image, volume và các thao tác start, stop, restart, xóa, tạo network/volume không còn chỉ báo "cần root": Davish chạy lại đúng lệnh đó qua `sudo`. Không cần mật khẩu thì chạy luôn; cần mật khẩu thì app hiện nút "Xem bằng sudo…" và hỏi một lần mỗi phiên, như Dịch vụ và Nginx (#117). Lệnh gõ sẵn vào Terminal (run, pull, exec, compose) giữ nguyên.
- Cron: đăng nhập bằng user có quyền sudo thì Cron hiện thêm crontab của root, thêm, sửa, xóa, bật, tắt job trong đó qua `sudo crontab -u root -`. Crontab cũ được backup vào `/root` trước, hộp xác nhận hiện đúng lệnh và cảnh báo job sẽ chạy với quyền root. File trong `/etc/crontab`, `/etc/cron.d` không đọc được và nhật ký chạy job cũng đọc qua sudo. Cần mật khẩu thì có nút "Xem bằng sudo…", hỏi một lần mỗi phiên (#117). User không có sudo không thấy crontab của root. File trong `/etc/cron.d` vẫn sửa bằng Editor.
- Logs: log không đọc được vì thiếu quyền (journal hệ thống khi không thuộc nhóm `adm`/`systemd-journal`, file của root, docker khi không thuộc nhóm `docker`) được theo dõi lại qua `sudo`: không cần mật khẩu thì chạy luôn, cần thì có nút "Xem bằng sudo…" và hỏi một lần mỗi phiên (#117). Mật khẩu chỉ đi qua stdin của phiên, không nằm trên dòng lệnh hay trong audit log; sudo từ chối thì mật khẩu bị quên và hỏi lại.
- Files và Editor: đăng nhập bằng user thường thì xóa file của root và sửa file chỉ đọc không còn chỉ lùi về Terminal (#117). Xóa: server từ chối thì Davish chạy lại đúng lệnh `rm` đã xác nhận qua `sudo`. Davish không bao giờ xóa bằng root `/`, các thư mục hệ thống (`/usr`, `/boot`, `/proc`…), thư mục home, hay các file cần để đăng nhập (`/etc/passwd`, `/etc/shadow`, `/etc/sudoers`, `/etc/ssh`…). Editor: nút "Sửa bằng sudo…"; khi lưu, Davish hiện đúng lệnh rồi ghi qua `sudo` (file tạm do `mktemp` tạo, giữ owner và quyền, có bản sao lưu), từ chối nếu file đã đổi kể từ lúc mở. Hỏi mật khẩu sudo một lần mỗi phiên; nút Terminal trong hộp hỏi mật khẩu gõ `sudoedit`. Xóa trong Disk cũng chạy qua `sudo`, vẫn theo danh sách cấm của Disk.
- Disk: đăng nhập bằng user thường thì các cleanup cần root (journal, log cũ trong `/var/log`, apt, dnf, crash dump, `/tmp`, snap, log container) chạy qua `sudo` sau khi xác nhận, thay vì chỉ gõ sẵn vào Terminal (#117); vẫn có nút Terminal. Có mật khẩu sudo trong phiên thì Davish đo cả ổ đĩa và dung lượng dọn được bằng root; chưa có thì nút "Đo bằng sudo…" hiện đúng lệnh sẽ chạy. Làm rỗng file của root cũng chạy lại qua `sudo`, vẫn theo danh sách cấm của Disk. Cache trong home của user (`~/.cache`, npm) luôn chạy bằng chính user.
- An ninh: chặn, bỏ chặn bằng ufw và ban, unban bằng fail2ban không còn đòi sudo không mật khẩu: Davish chạy qua `sudo` và hỏi mật khẩu sudo một lần mỗi phiên, như các app khác (#117). Những gì cần root để đọc (`lastb`, trạng thái ufw và fail2ban, đăng nhập trong journal) cũng được đọc bằng root khi có thể; cần mật khẩu thì có nút "Xem bằng sudo…" hiện đúng lệnh. Bật ufw và tắt đăng nhập bằng mật khẩu, vốn có thể khóa bạn khỏi server, vẫn chỉ qua Terminal. User không có quyền sudo không được mời nhập mật khẩu.
- Database: khi chỉ root được kết nối MariaDB hoặc PostgreSQL, Davish không còn đòi sudo không mật khẩu: liệt kê, tạo, xóa, dump và restore chạy qua `sudo`, hỏi mật khẩu sudo một lần mỗi phiên (#117); có nút "Xem bằng sudo…". Mật khẩu không bao giờ nằm trên dòng lệnh: lệnh SQL đi sau mật khẩu trên stdin, file dump vẫn do chính user ghi vào `~/db-backups`, restore chuyển đúng dòng mật khẩu cho sudo rồi mới tới nội dung dump. User không có quyền sudo không được mời nhập mật khẩu.

## [1.13.3] - 2026-11-11

### Thêm

- Monitor trên server Windows: CPU từng nhân, bộ nhớ và swap, ổ đĩa, mạng, I/O đĩa, GPU, tiến trình, thông tin hệ thống và cảnh báo service/container, đọc qua Windows PowerShell 5.1 và CIM trên SSH. Không cài gì lên server. Load average, I/O wait và steal không có trên Windows nên được ẩn. Chạy được dù shell SSH của server là cmd.exe hay PowerShell.

### Sửa

- Monitor trên server Windows hoặc macOS không còn chờ "số liệu đầu tiên" mãi mãi. Davish nhận biết hệ điều hành của server ngay sau khi kết nối, chạy nền nên không làm chậm việc kết nối; Monitor báo chưa hỗ trợ hệ điều hành đó (hoặc server không trả số liệu nào) thay vì thử lại trong im lặng. Server Linux không đổi.
- Terminal trên server Windows mở shell đăng nhập thường thay vì gửi dòng lệnh khởi động chỉ dành cho Linux.

### Thay đổi

- Các app cần shell POSIX (Services, Docker, Git, Logs, Cron, Nginx…) được ẩn khỏi Dock, Spotlight và menu Go trên server Windows, và hiện mờ trong Launchpad kèm lý do. Server macOS không đổi gì ngoài Monitor, nay báo chưa hỗ trợ thay vì chờ mãi.

## [1.13.2] - 2026-11-11

### Thêm

- Giao diện tiếng Tây Ban Nha (Tây Ban Nha): chọn Español trong Cài đặt → Giao diện → Ngôn ngữ; lần đầu Davish theo máy đặt tiếng Tây Ban Nha. Bản dịch là bản nháp đầu, chờ người bản xứ đọc lại (#124).

### Bảo mật

- Build bằng Go 1.27.4, bản sửa lỗi server HTTP/1 bị sập trong net/http (GO-2026-6859).

## [1.13.1] - 2026-11-11

### Sửa

- Hộp xác nhận lệnh: nút chạy trong Terminal nằm ở hàng nút dưới cùng, có chữ, thay vì một icon nhỏ cạnh lệnh; lệnh dài xuống dòng ở khoảng trắng nên địa chỉ IP hay đường dẫn không bị cắt đôi.
- Cài đặt: ngôn ngữ chọn từ danh sách thả xuống thay vì một hàng nút, để thêm ngôn ngữ vẫn vừa.

## [1.13.0] - 2026-11-10

### Thêm

- Database: MongoDB (cài trên server). Liệt kê database kèm số collection và dung lượng, tạo database kèm user có mật khẩu ngẫu nhiên, xóa, dump và khôi phục (`mongodump`/`mongorestore`), mở tunnel cho Compass. MongoDB bật xác thực thì đăng nhập một lần bằng từng trường hoặc connection string; Davish thử trước, được mới lưu vào keychain của máy (như mật khẩu SSH), có nút "Quên thông tin đăng nhập". Connection string chỉ đi qua stdin, không nằm trên dòng lệnh hay nhật ký lệnh.
- Database: SQLite. Thêm file bằng đường dẫn, bằng nút Dò, hoặc chuột phải file `.db`/`.sqlite`/`.sqlite3` trong Files → "Mở bằng Database". Xem bảng và số dòng (mở chỉ đọc), backup an toàn khi app đang ghi, khôi phục bằng lệnh gõ sẵn vào Terminal.
- Database: nút Dò (chỉ đọc) tìm database server đang chạy và file SQLite trên server.
- Database: khối "Davish kết nối thế nào?" giải thích lệnh chạy ở đâu và mật khẩu được giữ thế nào.

### Sửa

- Nginx: đăng nhập bằng user thường thì bật, tắt, xóa, tạo, sửa site, test và reload không còn chỉ lùi về Terminal: Davish chạy lại đúng lệnh đã xác nhận qua `sudo`, hỏi mật khẩu sudo một lần mỗi phiên như Dịch vụ (#117). `certbot` vẫn chạy trong Terminal vì có thể hỏi thêm.

## [1.12.3] - 2026-11-10

### Sửa

- Sudo: nhận đúng "cần mật khẩu" trên server không dùng tiếng Anh (sudo chạy với `LC_ALL=C`); hai thao tác cùng cần mật khẩu giờ chờ chung một hộp hỏi thay vì thao tác trước biến mất; server bật `requiretty` (CentOS/RHEL cũ) thì lùi về Terminal thay vì báo lỗi; user không thuộc nhóm sudo, wheel hay admin được cảnh báo trước khi nhập mật khẩu, nút Terminal được đưa lên trước.

## [1.12.2] - 2026-11-10

### Sửa

- Dịch vụ: đăng nhập bằng user thường (không phải root) thì start, stop, restart, xóa service và xem journal không còn bị từ chối (#76, #113). Davish chạy lại qua `sudo`: không cần mật khẩu thì chạy luôn, cần thì hỏi mật khẩu sudo một lần mỗi phiên. Mật khẩu chỉ giữ trong bộ nhớ, không lưu ổ đĩa, keychain hay nhật ký, đưa cho sudo qua stdin, bị xóa khi ngắt kết nối, khóa app hoặc chọn Tệp → Quên mật khẩu sudo. Hộp hỏi hiện đúng lệnh `sudo …` và có nút chạy trong Terminal thay vì nhập.

## [1.12.1] - 2026-11-10

### Thêm

- An ninh: tick nhiều địa chỉ để chặn (hoặc bỏ chặn) một lần. Một hộp thoại liệt kê đúng lệnh cho từng địa chỉ; chạy lần lượt, địa chỉ nào lỗi hoặc cần mật khẩu sudo thì gõ sẵn vào Terminal.

### Đổi

- An ninh: Đăng nhập sai và Đã chặn thành bảng full chiều ngang (IP, số lần, user đã thử, lần thử cuối, trạng thái, Chặn/Bỏ chặn ngay trên dòng), chữ bôi đen copy được. Bấm một dòng thì chi tiết mở bên dưới thay vì khung bên phải.

## [1.12.0] - 2026-11-10

### Thêm

- An ninh: chặn, bỏ chặn một IP bằng ufw, ban, bỏ ban bằng fail2ban ngay trong app. Hộp thoại hiện đúng lệnh sẽ chạy, bấm xác nhận là chạy luôn (`sudo -n`, khi sudo không cần mật khẩu); nút Terminal nhỏ cạnh lệnh để gõ sẵn vào Terminal thay vì chạy. Sudo cần mật khẩu thì mở Terminal như cũ. Cảnh báo khi IP đang có phiên đăng nhập mở (có thể là chính bạn) hoặc khi ufw đang tắt.
- An ninh: copy IP từ khung chi tiết hoặc từ các bảng; IP trong bảng bôi đen được.

### Đổi

- An ninh: bố cục mục bên trái, dữ liệu bên phải (Tổng quan, Đăng nhập sai, Đã chặn, User bị thử, Đăng nhập thành công, Phiên đang mở, Tường lửa, Đăng nhập mật khẩu), có ô lọc theo IP hoặc user. Bấm vào ô thống kê thì mở danh sách tương ứng, như "Đã chặn" mở mọi địa chỉ bị chặn kèm chặn bằng ufw hay fail2ban.
- An ninh: đọc trạng thái ufw và fail2ban bằng `sudo -n` khi được, nên danh sách đã chặn hiện cả khi không đăng nhập bằng root.

### Sửa

- Cửa sổ Database và Triển khai app thiếu thanh tiêu đề (không có nút đóng, thu nhỏ, phóng to, không kéo được), nền trong suốt; các nút Dump, Restore, Delete của Database hiện như nút trình duyệt mặc định.

## [1.11.0] - 2026-11-10

### Thêm

- An ninh: tổng quan 7 ngày ở đầu app: số lần đăng nhập sai, user không tồn tại, số địa chỉ, đã ban, đăng nhập thành công; biểu đồ lần sai theo giờ (rê chuột hoặc dùng phím ←/→ để xem từng giờ); địa chỉ và user bị thử nhiều nhất; các phiên đang mở (`who`).
- Lệnh hay dùng: lưu lệnh kèm tên cho một server hoặc mọi server, một cú bấm gõ sẵn vào Terminal (không tự chạy), tìm được trong Spotlight; cảnh báo khi lệnh có vẻ chứa mật khẩu, token hay key. Nhật ký lệnh: mỗi dòng có "Gõ lại vào Terminal" và "Lưu thành lệnh hay dùng".
- Cửa sổ Tất cả server (menu server → Tất cả server…, Launchpad, Spotlight): mỗi server một thẻ với trạng thái kết nối, CPU, RAM, ổ `/`, load, thời gian chạy, mạng, số cảnh báo và cảnh báo mới nhất; kết nối hoặc chuyển sang server ngay trên thẻ. Chỉ thu số liệu khi cửa sổ mở.
- Launchpad chia app theo nhóm (Tệp & terminal, Giám sát, Web & container, Bảo mật & truy cập, Phát triển, Hệ thống) với tab cho từng nhóm; phím mũi tên đi qua các nhóm; app đã ghim luôn có dấu trên icon; nút "Khôi phục Dock mặc định" (bấm hai lần).

### Sửa

- Spotlight: tên kết quả (như "Trợ giúp: Services") không còn bị cắt còn vài chữ khi phần mô tả dài.

## [1.10.1] - 2026-11-09

### Đổi

- Thanh menu: mỗi số liệu là một cung tròn hở ở đáy, số nằm trong cung và tên nằm dưới; mỗi ô rộng cố định nên số thay đổi không làm các ô khác xê dịch. Thanh menu cao hơn một chút (34px).

## [1.10.0] - 2026-11-09

### Thêm

- Thanh menu: mỗi số liệu có vòng tròn nhỏ và nhãn; rê chuột vào hiện số lớn, chi tiết và biểu đồ 15 phút. Thêm Load, Đọc/ghi đĩa và GPU (chỉ hiện khi server có GPU NVIDIA); Swap và Thời gian chạy bật được trong Cài đặt → Thanh menu, nơi bật/tắt từng số liệu.

## [1.9.0] - 2026-11-09

### Thêm

- Giao diện tiếng Trung giản thể (简体中文): chọn trong Cài đặt → Giao diện → Ngôn ngữ; máy dùng tiếng Trung thì lần đầu Davish tự chọn. Ghi chú phát hành hiện bằng tiếng Anh.

### Đổi

- Ghi chú phát hành có cả tiếng Anh và tiếng Việt; hộp thoại cập nhật hiện bản theo ngôn ngữ giao diện.

## [1.8.2] - 2026-11-09

### Sửa

- Cập nhật: khi GitHub trả lỗi lúc tải (như sự cố 504 ngày 2026-11-09), Davish tự thử lại rồi tải qua đường GitHub API thay vì dừng ngay.
- Cập nhật không thành công giờ báo rõ ở đầu hộp thoại, đúng bước bị lỗi (kiểm tra hay tải về), kèm nút Thử lại, Tải thủ công và Chi tiết. Chi tiết hiện mã lỗi và các dòng log về cập nhật, có nút Sao chép để gửi khi báo lỗi và nút mở thư mục log.

## [1.8.1] - 2026-11-09

### Sửa

- Windows và Linux: cửa sổ Davish luôn phóng to, không kéo sang màn hình khác và không thu nhỏ được. Giờ cuối thanh menu có nút Thu nhỏ, Phóng to/Thu về và Đóng; kéo vùng trống của thanh menu (chỗ số liệu và đồng hồ) để di chuyển cửa sổ, nhấp đúp để phóng to hoặc thu về; kéo mép cửa sổ để đổi kích thước (#93).

## [1.8.0] - 2026-11-09

### Thêm

- Cài đặt → Dock: chọn kích thước Dock (Nhỏ, Vừa, Lớn) và bật Tự động ẩn. Dock ẩn xuống dưới màn hình, đưa chuột xuống cạnh dưới để hiện lại; cửa sổ phóng to hoặc snap dùng cả phần đó.

### Sửa

- Ổ đĩa: danh sách thư mục, File lớn và Dọn dẹp không cuộn được, các dòng dưới bị cắt mất; giờ cuộn được.

## [1.7.0] - 2026-11-08

### Thêm

- Docker, Nginx, Git và Database: server chưa cài chương trình thì app báo rõ và hiện lệnh cài đúng cho bản Linux của server (apt, dnf, yum, apk), kèm bật dịch vụ. Nút "Chạy trong Terminal" gõ sẵn lệnh để bạn xem rồi tự nhấn Enter. Docker được cài bằng gói của distro và thêm bạn vào nhóm `docker` (app nói rõ nhóm này ngang quyền root, có nút kết nối lại). Cài xong, quay lại cửa sổ là app tự mở (#79). Tài khoản SSH không có quyền sudo thì app chỉ báo nhờ người quản trị cài, không hiện lệnh.
- Ổ đĩa: mở một ổ là quét cả ổ một lần và hiện tổng quan: thanh chia thành thư mục đo được, file đã xóa còn bị giữ, phần chưa đo được và chỗ trống. Phần chưa đo được có lý do: thư mục user SSH không đọc được (kèm lệnh `sudo du` gõ sẵn vào Terminal), file đã xóa mà tiến trình nào còn giữ. Khi sudo không cần mật khẩu thì đo bằng root nên thấy đủ.
- Ổ đĩa: thư mục dạng cây mở tại chỗ, tab File lớn (từ 50 MB). Xóa thư mục hoặc file, làm rỗng file log, sau khi xem đúng lệnh; từ 1 GB hoặc thư mục có nội dung thì gõ tên. Thư mục hệ thống, dữ liệu Docker và database, thư mục home không xóa được từ đây.
- Dọn dẹp: Docker tách thành image không dùng, container dừng, cache build, volume (cảnh báo là dữ liệu) và log container quá 10 MB; thêm dump lỗi, file tạm cũ hơn 7 ngày, bản snap cũ, `~/.cache`, cache npm.

### Đổi

- Dock lần đầu mở chỉ ghim các app dùng hằng ngày: Terminal, Tệp, Monitor, Services, Docker, Logs, Editor, Cài đặt. App khác mở từ Launchpad hoặc Spotlight và ghim thêm được như cũ. Ai đã tự ghim hoặc bỏ ghim thì Dock giữ nguyên.

### Sửa

- Git: server chưa cài git từng hiện "Chưa có repo"; giờ báo chưa cài và đề nghị cài.
- Lệnh dài trong khung "cần quyền root" không còn bị ngắt dòng giữa chữ.
- Dọn dẹp Docker từng chạy `docker system prune -f`, chỉ xóa image treo, nên ổ vẫn đầy dù app báo lấy lại được nhiều GB. Giờ mỗi loại có lệnh riêng đúng với dung lượng hiện ra.

## [1.6.2] - 2026-11-08

### Sửa

- Terminal trên Windows: `Ctrl+Shift+V` dán hai lần; giờ dán một lần. Chuột phải trong Terminal (Windows, Linux) mở menu Sao chép, Dán, Chọn tất cả (#82).
- Terminal: bôi đen không còn đè lên các ô có nền màu riêng, như các đoạn của prompt powerline; màu chữ và màu nền của chúng giữ nguyên.
- Terminal: con trỏ là thanh dọc đứng yên như Terminal của macOS, không còn nhấp nháy và không đổi thành khối rỗng khi mất focus.

## [1.6.1] - 2026-11-08

### Sửa

- Docker: trên server chưa có container nào, app cứ hiện "Server trả lời chậm" dù mọi lệnh đã chạy xong; giờ hiện danh sách rỗng ngay. Tab Images trên server chưa có image nào cũng bị tương tự và đã được sửa (#79).

## [1.6.0] - 2026-11-07

### Thêm

- Giao diện tối. Mặc định theo chế độ sáng/tối của máy và tự đổi theo; chọn Sáng hoặc Tối trong Cài đặt → Giao diện → Chế độ để giữ cố định. Editor, biểu đồ Monitor và đồ thị Git có bảng màu riêng cho nền tối.

## [1.5.2] - 2026-11-05

### Thêm

- Lối tắt trên màn hình chính: chuột phải chọn "Tùy chỉnh…" (hoặc nhấn `F2`) để đổi tên hiển thị, chọn icon có sẵn kèm màu, hoặc dùng ảnh từ máy (PNG, JPG, WebP, tự cắt vuông). File trên server giữ nguyên và hộp thoại chạy script vẫn hiện tên thật của file.

### Sửa

- Bản 1.5.1 được đóng gói nhầm từ code của 1.5.0 nên tự nhận là 1.5.0, không có tính năng mới và cứ báo có bản cập nhật. Bản này sửa lỗi đó. Đang dùng 1.5.0 hay 1.5.1 thì cập nhật lên 1.5.2 như bình thường.

## [1.5.0] - 2026-11-05

### Thêm

- Files: tạo tệp và thư mục mới. Chuột phải vào khoảng trống, kể cả trong thư mục rỗng, để mở menu của thư mục đang xem; bấm vào khoảng trống thì bỏ chọn, như trên hệ điều hành. `⌘⇧N` tạo thư mục.

## [1.4.1] - 2026-11-05

### Sửa

- Bản 1.4.0 được đóng gói nhầm với số phiên bản cũ nên tự nhận là 1.3.4 và cứ báo có bản cập nhật. Bản này sửa lỗi đó, tính năng giữ nguyên như 1.4.0. Đang dùng 1.4.0 thì cập nhật lên 1.4.1 như bình thường.

## [1.4.0] - 2026-11-05

### Thêm

- Deploy có tiến trình: Terminal hiện từng bước đang chạy, xong hay lỗi kèm thời gian; thông báo khi deploy xong hoặc dừng ở bước lỗi; app Git liệt kê các lần deploy gần đây (commit, kết quả, thời gian).
- Hộp thoại Deploy làm lại, không còn phải tự viết lệnh: Davish xem repo (lockfile, script trong `package.json`, compose, `go.mod`, `Makefile`) và tìm app đang chạy từ thư mục đó (pm2, systemd, Docker compose), rồi đưa ra các bước bật/tắt được: lấy code mới, cài thư viện, build, khởi động lại app, thêm bước tùy chỉnh. Lệnh thật vẫn hiện dưới mỗi bước. Lựa chọn được nhớ cho lần sau.
- Bấm Deploy là chạy luôn trong Terminal; chỉ khi có bước cần sudo thì Davish gõ sẵn để bạn nhấn Enter và nhập mật khẩu.
- Lối tắt trên màn hình chính: kéo file, thư mục hoặc script từ Files ra nền (hoặc dùng menu tròn, `⌘⌥P`). Double-click để mở: thư mục vào Files, file vào Editor, script chạy trong Terminal. Mỗi server có màn hình riêng.
- Script lần đầu chạy sẽ hiện đúng lệnh; chọn "Lần sau chạy luôn" thì lần sau chạy ngay, trừ khi nội dung script đã đổi.
- Nút dừng khi đang chạy, trên dải tiến trình của Terminal và trên icon, gửi Ctrl-C vào đúng phiên đó. Deploy cũng có nút này.
- Files: chuột phải trên file hoặc thư mục để mở menu thao tác, gồm cả "Thêm vào màn hình chính".
- Terminal: nút mở thư mục đang đứng trong Files.
- Cron: tác vụ liệt kê các file và thư mục trong lệnh của nó, mở được trong Editor hoặc Files; tác vụ hệ thống mở được thư mục chứa file cron.

## [1.3.4] - 2026-11-04

### Sửa

- Giao diện khi cửa sổ hẹp: Dock không còn tràn khỏi màn hình và tự thu nhỏ icon; menu bar không xuống dòng, chỉ số tự ẩn dần khi thiếu chỗ.
- App trong cửa sổ hẹp (snap nửa màn hình chẳng hạn): nút và ô tìm kiếm không còn bị đẩy ra ngoài, sidebar thu thành dải icon, danh sách xếp trên chi tiết, bảng Docker và Monitor ẩn bớt cột phụ thay vì bắt cuộn ngang.
- Thu nhỏ cửa sổ Davish không còn làm cửa sổ con nằm ngoài tầm với.
- Tự cập nhật không còn làm hỏng app khi file của Davish đã bị thay hoặc xóa trong lúc chạy (ví dụ bản chạy từ thư mục build bị `wails dev` dọn): Davish kiểm tra app đang chạy và bản tải về đều đủ file trước khi tráo, nếu không thì dừng và nói rõ lý do. Bản dev không tự cập nhật. Thư mục tạm của lần cập nhật dở được dọn ở lần mở sau, và mọi lần cập nhật lỗi đều ghi nguyên nhân vào `davish.log`.

## [1.3.3] - 2026-11-03

### Sửa

- Mở thư mục trong Files từ app khác (ví dụ "Mở trong Files" của Git) khi Files chưa mở: cửa sổ đôi khi mở ở thư mục lần trước thay vì thư mục được chọn, phải bấm lần nữa.
- Lỗi JS khi chuyển qua lại giữa các repo trong app Git.

## [1.3.2] - 2026-10-29

### Sửa

- Desktop trắng trơn sau khi mở app hoặc mở khóa, nếu đã từng đổi dock: danh sách app ghim đọc lại sai kiểu.
- Khóa app: bấm Cancel ở hộp thoại Touch ID giờ đóng hẳn; trước đó hộp thoại hiện lại liên tục và chặn cả các app khác.
- Lỗi chỉ hiện "Đã có lỗi xảy ra" giờ ghi nguyên nhân vào `davish.log`.

## [1.3.1] - 2026-10-29

Gắn tag nhầm: giống hệt 1.3.0. Dùng 1.3.2.

## [1.3.0] - 2026-10-29

Đợt "Dựng mới": ngoài vận hành server có sẵn, Davish giờ dựng được site, container, app và database mới. Mọi file và lệnh đều hiện trước khi chạy; việc cần root được gõ sẵn vào Terminal.

### Thêm

- **Triển khai app** (Launchpad/Spotlight): trình hướng dẫn từ repo git / image / thư mục → systemd, compose, container hoặc tĩnh → site nginx → HTTPS; xem trước mọi lệnh, chạy từng bước trong Terminal, tổng kết và lệnh gỡ toàn bộ.
- Nginx → **Site mới…**: reverse proxy, tĩnh hoặc PHP-FPM; xem trước và sửa cấu hình; chỉ bật khi `nginx -t` qua, lỗi thì tắt lại. Ô reverse proxy gợi ý cổng và container đang nghe.
- Nginx → **Bật HTTPS…**: kiểm tra DNS rồi gõ sẵn `certbot --nginx` vào Terminal.
- Nginx → **Sửa nhanh…**: thêm tên miền, đổi upstream, gzip, `client_max_body_size`; sao lưu trước, `nginx -t` lỗi thì trả lại file cũ.
- Docker → **Pull image…** và **Chạy container mới…** từ form; cổng mặc định bind `127.0.0.1`, cảnh báo `0.0.0.0`.
- Docker → Compose: up, pull, restart, down theo project; **Stack compose mới…** từ mẫu.
- Docker: tạo network, volume; **Sao chép thành docker run** từ container.
- Git: **Clone repo…** (ghim host key GitHub/GitLab), **git init**, **Đặt remote…**.
- Git → **Deploy…**: công thức triển khai cho mỗi repo, lưu trên máy, chạy từng bước trong Terminal và dừng ở bước lỗi.
- Gói → **Cài thêm**: công thức cài nginx, Docker, Node (nvm), PHP-FPM, MariaDB, PostgreSQL, Redis, certbot, fail2ban, ufw; hiện toàn bộ script trước khi chạy.
- App **Database** (MariaDB/MySQL, PostgreSQL): danh sách kèm dung lượng, tạo database + user với mật khẩu ngẫu nhiên chỉ hiện một lần, xóa phải gõ tên, mở qua tunnel; **Dump** ra `~/db-backups` và **Khôi phục…** từ bản dump.
- Cổng: cột **Lộ ra Internet** (ufw + Docker), mở/đóng cổng bằng ufw (không đóng cổng SSH đang dùng), gợi ý đóng các cổng quản trị đang lộ ra.
- `SECURITY.md`: mô hình bảo mật và cách báo lỗ hổng riêng tư; README nêu "Mở là vào" và có banner.

### Sửa

- Thứ tự dock, "Bỏ qua bản này" và lựa chọn trong Logs giờ được nhớ sau khi khởi động lại (tên cài đặt có dấu `:` bị từ chối âm thầm).
- An ninh: "Chặn bằng ufw…" chèn luật lên đầu (`ufw insert 1`); trước đó luật nằm sau `ALLOW 22` nên không chặn được SSH. IP đã chặn hiện nhãn "đã chặn bằng ufw".
- Terminal: lệnh gõ sẵn hiện sau prompt thay vì trước.

## [1.2.0] - 2026-10-29

### Thêm

- Giao diện tiếng Anh (ADR 0010): chọn Tiếng Việt hoặc English trong Cài đặt → Giao diện → Ngôn ngữ; lần đầu theo ngôn ngữ của máy. Ngày giờ và số định dạng theo ngôn ngữ đã chọn. Đổi ngôn ngữ thì Davish khởi động lại, server tự kết nối lại.
- Menu bar hiện tên app in đậm cạnh menu hệ thống như macOS; bấm vào để mở menu hệ thống.

## [1.1.1] - 2026-10-29

### Sửa

- App Cổng kẹt ở "Server trả lời chậm" dù Chẩn đoán báo server bình thường: server có hai socket cùng nghe một địa chỉ và cổng (DNS của mạng Docker bridge, hoặc nhiều worker dùng chung cổng) làm danh sách có hai dòng trùng và giao diện ngừng vẽ. Các socket trùng giờ gộp thành một cổng.
- App Cổng kẹt ở "đang chờ" dù server trả lời: danh sách cổng rỗng bị gửi thành `null` làm giao diện vỡ; một số bản `ss` in thêm cột `tcp` làm không đọc được dòng nào. Lỗi giao diện từ nay cũng được ghi vào log để Sao chép chi tiết có đủ thông tin.
- Server có shell đăng nhập là zsh hay fish: lệnh của Davish viết cho `sh` nên trước đây có thể ra kết quả trống (ví dụ app Cổng không thấy cổng nào). Giờ mọi lệnh chạy dưới `sh`, shell đăng nhập là gì cũng được.
- App không còn chờ mãi khi server không trả lời (shell đăng nhập bị treo, Docker treo…). Mọi lệnh có hạn chót (mặc định 3 phút, đọc cổng 25 giây, Docker 30 giây) và trả lỗi ngay khi hết hạn, không đợi server đóng phiên; mở SFTP cũng vậy. Trước đây hạn chót chỉ yêu cầu đóng phiên nên vẫn đứng ở "Đang đọc…".
- Nút làm mới bấm được cả khi đang tải: lần tải mới thay lần đang kẹt, kết quả muộn của lần cũ bị bỏ qua.

### Thêm

- Chẩn đoán: khi một app tải lâu hơn 8 giây hoặc báo lỗi, có Thử lại, **Chẩn đoán** và **Sao chép chi tiết**. Chẩn đoán thử `echo`, `ss`, `docker ps` trên server và nói rõ nguyên nhân: mất kết nối, shell đăng nhập bị treo (kèm cách sửa ~/.bashrc), shell chậm (kèm các dòng nghi vấn), ss hoặc Docker không trả lời.
- Log của app ghi ra file JSON xoay vòng trong thư mục cache (`davish/logs`, 5 file × 5 MB): mọi lệnh chạy trên server, mã thoát, thời gian, lỗi; không bao giờ có mật khẩu, khóa hay nội dung file. Trợ giúp → "Sao chép thông tin hỗ trợ" gom phiên bản, hệ điều hành và log gần đây để gửi cho người hỗ trợ.

## [1.1.0] - 2026-10-28

### Thêm

- Docker làm lại theo kiểu Docker Desktop: bảng container (ID, image, cổng, CPU, RAM, trạng thái) gom theo project compose, thẻ CPU/RAM tổng, nút khởi động/dừng, menu ⋮ (log, shell trong container, khởi động lại, chi tiết) và xóa container ngay trên dòng; cổng publish bấm để mở trong Trình duyệt của Davish. Bảng image có thanh dung lượng; mục Volume mới (dung lượng, container đang dùng, xóa volume không dùng).
- Tự cập nhật (ADR 0009): Davish tự kiểm tra GitHub Releases lúc mở và mỗi 6 giờ (tắt được trong Cài đặt), báo bản mới kèm nhật ký thay đổi với Cập nhật / Để sau / Bỏ qua bản này. Cập nhật tải đúng file của máy, kiểm chữ ký ed25519 và SHA-256, thay bản đang chạy rồi khởi động lại; không phải gỡ và cài lại. "Kiểm tra bản cập nhật…" trong menu hệ thống và Trợ giúp.
- Chuột phải icon trên Dock như macOS: Mở/Hiện, Giữ trên Dock (bỏ chọn thì app rời Dock, app đang mở thì ở lại tới khi đóng), Đóng.
- Docker: mục Image (tất cả, không dùng) với số container đang dùng; chi tiết image gồm các layer kèm dung lượng, nền tảng, entrypoint/cmd, cổng mở, biến môi trường; chạy image trong Terminal, xóa image qua xác nhận hiện đúng lệnh `docker rmi` (không `-f`).
- App Trình duyệt (ADR 0008): mở `localhost:<cổng>` của VPS ngay trong Davish, qua proxy nghe `127.0.0.1` ở cổng ngẫu nhiên nên không đụng cổng nào trên máy; redirect về cổng khác vẫn ở lại VPS, websocket chạy, cookie đăng nhập do Davish giữ. Trang ở origin riêng, không gọi được Davish. App Cổng có nút "Mở trong Davish".
- App An ninh: lần thử đăng nhập SSH sai trong 7 ngày gom theo IP (nhiều nhất lên đầu, user đã thử), đăng nhập thành công gần đây, `last`/`lastb`, trạng thái ufw và fail2ban; chặn một IP hoặc tắt đăng nhập mật khẩu bằng lệnh sudo gõ sẵn vào Terminal (có `sshd -t` trước khi reload, tự gỡ nếu lỗi).
- App Ổ đĩa: dung lượng từng mount; đo một thư mục mỗi lần bấm (`du -x -d 1`, tối đa 30 giây, hủy được), đi sâu từng tầng, mở trong Files. Gợi ý dọn dẹp kèm dung lượng lấy lại: Docker, journal, log xoay vòng cũ, cache apt/dnf; lệnh luôn hiện trước khi chạy, cần root thì gõ sẵn vào Terminal. Thông báo ổ sắp đầy mở thẳng app ở đúng mount.
- App Cổng: cổng TCP server đang nghe (`ss -tlnp`) với process và container; tunnel một cổng về `127.0.0.1` của máy này qua kết nối SSH đang có (giữ số cổng nếu trống), mở trong trình duyệt hoặc copy địa chỉ; mở như một tên miền (ghi đè Host) cho site nginx; "Thử từ server" bằng curl. Tunnel sống qua reconnect và tắt khi đóng app.
- Menu bar thật: Tệp, Xem, Đi tới, Cửa sổ, Trợ giúp và menu của app đang mở (Git: Fetch, Pull, Thêm thư mục; Services, Docker: khởi động lại…), điều khiển bằng bàn phím, phím tắt hiện bên phải. `⌘R` làm mới cửa sổ đang mở, `⌘⇧T/F/M/S/D/L/E/G` mở từng app.
- Trợ giúp: nút `?` trên mỗi app (app làm gì, thao tác chính, phím tắt, lệnh chạy trên server), bảng phím tắt (`⌘/`), Về Davish; Spotlight tìm được trợ giúp. Hướng dẫn nhanh lần đầu, xem lại từ Trợ giúp.
- Chế độ thử trên màn hình chào: xem Davish với dữ liệu mẫu, không kết nối server nào.
- Mọi nút chỉ có icon đều có tooltip.
- Nhập server từ `~/.ssh/config` (menu chọn server hoặc màn hình chào): chọn nhiều host, host đã có được bỏ qua; Davish chỉ đọc file, không ghi. Hỗ trợ `Include`, `IdentityFile`, `ProxyJump`.
- ProxyJump: server có thể đi qua một server khác (nhiều bậc), mỗi bậc kiểm tra host key riêng; mất kết nối tới máy trung gian thì tự dựng lại cả chuỗi.
- App Git: tìm repo trên server (home, `/var/www`, `/srv`, `/opt` và thư mục thêm tay); nhánh, nhánh remote, số commit chưa đẩy/chưa kéo, file thay đổi và diff; biểu đồ commit của mọi nhánh với merge và tag. Fetch, `pull --ff-only` (chặn khi repo bẩn), đổi nhánh qua hộp xác nhận hiện đúng lệnh; cài dependency theo lockfile trong Terminal; lỗi xác thực remote dẫn tới tạo deploy key. Repo của user khác bị git từ chối thì báo rõ, không ghi đè `safe.directory`.
- App Gói: gói apt/dnf/yum/apk đã cài và có bản cập nhật, bản vá bảo mật lên đầu (thông báo khi kết nối); runtime và chương trình trên server (nginx, MariaDB, Redis, Docker, Node.js qua nvm, PHP với php-fpm, Python…) với phiên bản, file cấu hình, dịch vụ; gói npm global. Cài, nâng cấp, gỡ thì gõ sẵn lệnh `sudo` vào Terminal. Spotlight tìm được chương trình trên server.
- App Khóa SSH: quản lý `authorized_keys` của server (thêm, gỡ có sao lưu, đánh dấu key Davish đang đăng nhập), tạo deploy key trên server và thử với GitHub/GitLab (kiểm tra host key theo fingerprint họ công bố), tạo key trên máy này rồi đưa lên server và dùng để đăng nhập.
- Khóa app (ADR 0007): mật khẩu khóa riêng, mở bằng Touch ID trên macOS; tự khóa khi máy ngủ dậy, sau N phút không dùng, hoặc `⌘L` / `Ctrl+L`. Phiên SSH, log, transfer vẫn chạy khi khóa; thao tác lên server bị chặn. Quên mật khẩu thì đặt lại, đổi lại Davish xóa mật khẩu server đã lưu.
- Launchpad (ô đầu Dock hoặc `⌘⇧A`): mọi app, tìm theo tên, ghim/bỏ ghim khỏi Dock. Dock hiện thêm app đang mở chưa ghim.
- Xóa dịch vụ (Services → `Xóa…`): unit do admin tạo thì xóa file; unit của gói (như `certbot`) thì mask cùng timer kích hoạt nó; unit đã mất file thì chỉ bỏ trạng thái lỗi. Luôn hiện đúng lệnh trước khi chạy.
- Xóa site nginx (`Xóa site…`), có thể xóa luôn chứng chỉ Let's Encrypt chỉ site đó dùng (`certbot delete`).
- Kính lúp trên menu bar và mục `Tìm kiếm…` trong menu hệ thống mở Spotlight.

### Thay đổi

- Nhẹ hơn: mỗi app chỉ tải code khi mở lần đầu (JS ban đầu khoảng 96 kB gzip); CI chặn bundle vượt ngân sách. Khi Davish bị ẩn, khóa hoặc ngủ màn hình, chỉ số đọc 30 giây một lần thay vì 2 giây, cảnh báo vẫn chạy.
- Mở, đóng, thu nhỏ và khôi phục cửa sổ bằng hiệu ứng Genie như macOS: cửa sổ chảy ra từ icon của app trên Dock và chảy về đó.

### Sửa

- Cổng và Docker không còn chờ mãi khi server không trả lời (ví dụ Docker daemon bị treo): mỗi lần đọc có giới hạn thời gian và báo rõ khi quá hạn.
- Logs: nhãn trên toolbar không còn xuống dòng; cửa sổ hẹp thì ô nguồn và ô lọc co lại, hẹp hơn nữa thì toolbar xuống hàng thay vì che mất nút.
- Logs: journal của một dịch vụ im lặng 5 giây thì giải thích lý do thường gặp (dịch vụ không ghi journal, hoặc tài khoản SSH không được đọc journal hệ thống) và đưa lệnh `sudo journalctl …` để chạy trong Terminal, thay vì chờ mãi.
- Thông báo: đường dẫn dài (ví dụ đường dẫn chứng chỉ TLS) xuống dòng trong banner và bảng Thông báo thay vì tràn ra ngoài và đẩy nút đóng đi.

## [1.0.0] - 2026-10-28

M10 · Hoàn thiện v1.0.

### Thêm

- Spotlight (`⌘K` / `Ctrl+K`): mở app, nhảy tới dịch vụ, container, thư mục; gõ `/đường/dẫn` để mở trong Files hoặc Editor, `> lệnh` để gõ sẵn vào Terminal (không tự chạy).
- Cài đặt: font mono (JetBrains Mono hoặc font hệ thống) cho Terminal, Editor, Logs; ngưỡng cảnh báo RAM và ổ đĩa cùng thời gian kéo dài; chế độ sao lưu của Editor (file trong `/etc`, mọi file, không).
- Trang chào khi chưa có server nào.

### Thay đổi

- Đóng gói thành `Davish.app` / Davish 1.0.0 với icon chính thức, bundle ID `io.github.2hjaito.davish`; macOS tối thiểu 12.
- Server chưa từng mở (kể cả server đầu tiên vừa thêm) mở sẵn Terminal.

### Sửa

- Cron: lệnh thay crontab chạy đúng lệnh người dùng đã xác nhận; trước đây nếu đồng hồ sang giây mới giữa lúc xác nhận và lúc chạy, file sao lưu mang tên khác với tên đã hiển thị.

## [0.9.0] - 2026-10-28

M9 · Đa server.

### Thêm

- Mỗi server nhớ bố cục cửa sổ riêng và mở lại như lúc rời đi.
- Copy file và thư mục từ server này sang server khác, đi qua máy người dùng: kéo thả lên mục của server khác trong sidebar Files, hoặc `⌘⌥S`. Không bao giờ ghi đè; trùng tên thì giữ cả hai.
- Sidebar Files hiện thư mục nhà và thư mục gần nhất của các server khác.

## [0.8.0] - 2026-10-28

M8 · Cron + Nginx.

### Thêm

- App Cron: tác vụ của user và của hệ thống (chỉ đọc), lịch nói bằng tiếng Việt, lần chạy kế tiếp theo giờ server, thêm/sửa/xóa/bật/tắt có xác nhận (dòng thay đổi và đúng lệnh), sao lưu crontab trước khi ghi, xem các lần chạy gần nhất.
- App Nginx: danh sách site và server block, bật/tắt site bằng link, `nginx -t` trước mỗi lần reload, lỗi cấu hình mở đúng file và dòng trong Editor.
- Thông báo khi chứng chỉ TLS của site đang bật còn 14 ngày hoặc ít hơn.
- Icon Dock cho Cron và Nginx.

## [0.7.0] - 2026-10-28

M7 · Services, Docker, Logs.

### Thêm

- App Services: dịch vụ systemd theo trạng thái, chi tiết, journal; start/stop/restart có xác nhận.
- App Docker: container, CPU và RAM, log, inspect; start/stop/restart có xác nhận.
- App Logs: theo dõi journal, file hoặc container; lọc, tạm dừng, tô dòng lỗi; bấm đường dẫn file trong log để mở Editor đúng dòng.
- Lệnh bị từ chối vì thiếu quyền đưa ra nút "Chạy trong Terminal" với lệnh `sudo` gõ sẵn.
- Cửa sổ Nhật ký lệnh: mọi lệnh Davish chạy trên server.
- Thông báo khi dịch vụ bị lỗi hoặc container khởi động lại liên tục.

## [0.6.0] - 2026-10-27

M6 · Editor.

### Thêm

- Editor CodeMirror 6, tô màu theo loại file.
- Lưu atomic, giữ mode và chủ file; sao lưu `.bak-<UTC>` cho file trong `/etc`.
- Hỏi trước khi ghi nếu file trên server đã đổi từ lúc mở.
- File không có quyền ghi mở chỉ đọc, kèm nút mở `sudoedit` trong Terminal.

## [0.5.0] - 2026-10-27

M5 · Files.

### Thêm

- App Files kiểu Finder: duyệt, sắp xếp, tìm, đổi tên, xóa có xác nhận đúng lệnh, nén.
- Tải lên, tải xuống, kéo thả từ hệ điều hành; cửa sổ Chuyển file với tiến độ và hủy.

## [0.4.0] - 2026-10-27

M4 · Chỉ số + Monitor.

### Thêm

- Chỉ số CPU, RAM, ổ đĩa, mạng trên menu bar.
- App Monitor: biểu đồ, từng nhân CPU, bộ nhớ, GPU NVIDIA, ổ đĩa, mạng, tiến trình, thông tin hệ thống.
- Cảnh báo RAM và ổ đĩa vượt ngưỡng.

## [0.3.0] - 2026-10-27

M0–M3 · Khung dự án, desktop, kết nối, Terminal.

### Thêm

- Desktop kiểu macOS: menu bar, Dock, cửa sổ kéo/resize/snap, workspace theo server, kính mờ.
- Kết nối SSH qua agent, key hoặc mật khẩu; bí mật trong keychain; xác nhận host key lần đầu, từ chối khi host key đổi; tự kết nối lại.
- Terminal xterm.js nhiều tab, prompt Davish không cài gì lên server.

[Unreleased]: https://github.com/2hjaito/davish/compare/v1.3.4...HEAD
[1.3.4]: https://github.com/2hjaito/davish/compare/v1.3.3...v1.3.4
[1.3.3]: https://github.com/2hjaito/davish/compare/v1.3.2...v1.3.3
[1.3.2]: https://github.com/2hjaito/davish/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/2hjaito/davish/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/2hjaito/davish/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/2hjaito/davish/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/2hjaito/davish/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/2hjaito/davish/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/2hjaito/davish/compare/v0.9.0...v1.0.0
[0.9.0]: https://github.com/2hjaito/davish/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/2hjaito/davish/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/2hjaito/davish/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/2hjaito/davish/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/2hjaito/davish/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/2hjaito/davish/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/2hjaito/davish/releases/tag/v0.3.0
