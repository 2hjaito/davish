# Tính năng của Davish

[English](FEATURES.md) · **Tiếng Việt** · [Về README](README.vi.md)

Mọi app trong Davish, làm được gì và chạy gì trên server. Ảnh chụp dùng dữ liệu mẫu của bản xem trước trên trình duyệt.

## Remote Desktop

Server có thể lưu ở dạng **RDP**. Mở thẻ của nó là chạy chương trình Remote Desktop của máy: Remote Desktop Connection (`mstsc`) trên Windows, FreeRDP (`xfreerdp`) trên Linux. Davish không kèm sẵn client RDP, và không mở shell hay app SSH nào cho server đó. macOS chưa được hỗ trợ.

Mật khẩu, nếu có, nằm trong keychain hệ thống, không nằm trong cấu hình của Davish. Windows nhận mật khẩu qua Credential Manager (`TERMSRV/<host>`), không qua dòng lệnh, và chỉ với mục do chính Davish ghi. Mật khẩu đã lưu trong Remote Desktop được giữ nguyên. Bản sao đó nằm ngoài khóa của Davish, và hộp thoại nói rõ điều này. Linux nhận mật khẩu trên stdin của chương trình (`/from-stdin`). Không có file `.rdp` hay file tạm nào được ghi. Để trống mật khẩu thì chương trình sẽ hỏi.

## Chỉ SFTP

Server có thể lưu ở dạng **Chỉ SFTP** thay vì đăng nhập SSH đầy đủ. Davish vẫn kết nối qua SSH, kiểm tra host key và đăng nhập như thường, rồi chỉ mở subsystem SFTP. Nó không mở shell và không chạy lệnh nào trên server đó, đúng với tài khoản hosting dùng `ForceCommand internal-sftp`.

Mở server này là vào Files. Tải lên, tải xuống, đổi tên, xóa file hoặc thư mục trống, Editor và trình xem ảnh đều đi qua SFTP. Thư mục còn nội dung không bị xóa, vì làm vậy phải đi qua các tên có thể bị đổi thành link. Terminal, dịch vụ, Docker và các app khác không được mở (Launchpad hiện chúng mờ), và các thao tác trong Files cần lệnh cũng vậy: tìm cả cây thư mục, nén, và mọi việc dùng sudo. Server lưu từ trước, và server nhập từ PuTTY, Tabby hoặc `~/.ssh/config`, vẫn là SSH đầy đủ.

## Terminal

xterm.js nhiều tab, copy/paste, vẽ bằng GPU, và prompt powerline tùy chọn được nạp vào bash lúc đăng nhập, không ghi gì lên server.

**Tab trên máy này**: nút **+** (hoặc menu Terminal) mở thêm shell của chính bạn trên máy đang chạy Davish, cạnh các tab của server: shell đăng nhập trên macOS và Linux, PowerShell hoặc cmd trên Windows, bắt đầu ở thư mục home. Tab này chạy cả khi server chưa kết nối, dùng chung bảng màu và font, gõ `;` cũng hiện các lệnh hay dùng cho mọi server. Khi bật Prompt Davish, zsh và bash (từ bản 4) có cùng prompt powerline như trên server, sau khi đọc file khởi động của bạn. Không gì trong tab này đi tới server hay vào Nhật ký lệnh.

**Chọn shell**: menu **+** liệt kê các shell máy này có, thay vì chỉ một shell được đoán: shell đăng nhập của bạn và các shell khác trong `/etc/shells` trên macOS và Linux; PowerShell, Windows PowerShell, Command Prompt, Git Bash và từng bản WSL trên Windows (chỉ hỏi WSL khi mở menu). Shell chọn lần trước là shell **Tab trên máy này** mở lần sau.

**Kéo tab** sang trái hay phải để đổi thứ tự, các tab khác trượt nhường chỗ. Thanh tiến trình deploy (có nút Dừng) nằm nổi bên phải nên hàng tab không còn nhảy chỗ.

Cài đặt → Terminal đổi giao diện và những gì terminal giữ lại: **bảng màu** (Davish, Phosphor xanh lá trên nền đen như màn hình CRT cũ, Solarized hoặc Dracula; mọi bảng màu trừ Davish đều vẽ trên nền đặc), **font** đã cài trên máy (để trống thì dùng font mono chung của app), **con trỏ** (thanh, khối hoặc gạch chân, nhấp nháy hoặc không), **nền đặc** thay cho kính mờ (luôn bật khi dùng GPU, Hiệu năng → Nền đặc hoặc một bảng màu) và số dòng **cuộn lại** mỗi tab giữ (1.000, 5.000 hoặc 20.000). Trên macOS, Option gõ các ký tự của bố cục bàn phím (`|`, `~`, `{`); bật **Dùng Option làm phím Meta** để phím này gửi phím tắt của shell như ⌥B và ⌥F. Mọi thay đổi áp dụng ngay cho các tab đang mở.

<img src="assets/screenshots/desktop.png" alt="Terminal, Git, Monitor và Files" width="100%">

<img src="assets/screenshots/settings-terminal.jpg" alt="Cài đặt → Terminal với bảng màu Phosphor" width="100%">

## Lệnh hay dùng

Lưu các lệnh hay gõ kèm tên, cho một server hoặc mọi server. Một cú bấm gõ sẵn lệnh vào Terminal của server để bạn kiểm tra rồi bấm Enter; không có gì tự chạy. Spotlight (`⌘K`) tìm được theo tên hoặc nội dung lệnh, và mỗi dòng trong Nhật ký lệnh có thể gõ lại vào Terminal hoặc lưu thành lệnh hay dùng. Lệnh được lưu trên máy bạn, dạng chữ thường: lệnh nào có vẻ chứa mật khẩu, token hay key thì Davish cảnh báo trước khi lưu.

<img src="assets/screenshots/snippets.jpg" alt="Lệnh hay dùng" width="100%">

Lệnh hay dùng còn dùng được ngay trong Terminal:

- **Gõ `;` trên dòng lệnh** là các lệnh đã lưu hiện ngay cạnh con trỏ. Gõ tiếp để lọc theo tên tắt hoặc tên, chọn bằng ↑↓, rồi Tab hoặc Enter để gõ lệnh vào dòng lệnh, chưa chạy. Đặt cho lệnh một **tên tắt** như `dv-log` thì `;dv-log` rồi Tab là xong. Esc đóng danh sách; khi danh sách đóng, mọi phím vào shell như thường. Tắt được trong Cài đặt → Terminal.
- **⌘⇧P** (`Ctrl+Shift+P` trên Windows và Linux) mở ô tìm trong các lệnh đã lưu của server; **⌘⇧K** lưu đoạn đang chọn trong Terminal thành lệnh mới. Cả hai cũng có trong menu Terminal và, ngoài macOS, trong menu chuột phải.
- **Nhãn** (Docker, Deploy…) để nhóm và lọc lệnh. **`{{biến}}`** như `docker logs -f {{container}}` được hỏi giá trị trước khi gõ; giá trị gõ nguyên văn, không thêm dấu nháy, và giá trị của biến có tên như mật khẩu không bao giờ được nhớ.

<img src="assets/screenshots/terminal-snippets.jpg" alt="Gõ ; trong Terminal hiện các lệnh đã lưu cạnh con trỏ" width="100%">

## Nhật ký lệnh

Mọi lệnh Davish đã chạy trên server, kèm exit code và thời gian chạy; dòng nào cũng gõ lại được vào Terminal hoặc lưu thành lệnh hay dùng. **Chỉ lệnh thay đổi server** (bật sẵn) ẩn lệnh đọc và polling, chỉ còn những gì các thao tác đã thay đổi. **Xuất script…** biến các lệnh được tick thành một bash script chạy lại chúng, mỗi lệnh qua một `ssh -t` riêng để sudo và các câu hỏi khác vẫn hỏi được: mỗi server một khối, trên mỗi dòng ghi giờ và app, sudo của Davish được viết lại thành `sudo` thường (không bao giờ có mật khẩu), còn nội dung gửi qua stdin (ví dụ file ghi bằng root) chỉ để lại comment vì không được lưu. Lệnh lỗi không được xuất trừ khi bạn chọn kèm. Sao chép hoặc lưu thành file chạy được; hộp xuất không chạy gì cả. Thao tác qua SFTP (lưu, đổi tên, upload) không có trong nhật ký.

<img src="assets/screenshots/audit-export.jpg" alt="Nhật ký lệnh xuất thành script" width="100%">

## Files

Trình duyệt kiểu Finder qua SFTP: tải lên, tải xuống, kéo thả từ hệ điều hành, đổi tên, xóa, nén, và copy giữa các server qua máy bạn. Chuột phải trên file để thấy mọi thao tác. Giữ chuột trên file rồi kéo nhẹ: một vòng thao tác mở quanh con trỏ (mở trong Editor hoặc Terminal, đổi tên, xóa, nén, copy đường dẫn, thêm vào màn hình chính); thả vào ô nào là chọn ô đó, thả ở giữa hoặc nhấn Esc để hủy. Chuột phải vào khoảng trống để tạo tệp hoặc thư mục ngay trong thư mục đang xem; Davish không bao giờ ghi đè file đã có.

Trong thanh bên, `/etc`, `/var/log`, `/opt` và `/tmp` có icon riêng (cấu hình, nhật ký, gói phần mềm, tạm) thay vì cùng một hình thư mục, dễ nhìn như sidebar của macOS.

**Kéo sang cửa sổ Files khác**: thả file vào cửa sổ Files thứ hai, hoặc lên một thư mục trong đó, là chuyển file tới đó, hỏi trước như khi kéo vào thư mục; cửa sổ của server khác thì chép sang. Cửa sổ đích sáng viền trong lúc kéo.

Chuột phải một thư mục ở thanh bên hoặc thanh đường dẫn để mở nó, mở Terminal tại đó, thêm vào màn hình nền hoặc chép đường dẫn. Thư mục của server khác ở thanh bên cũng có menu này, trừ mục thêm vào màn hình nền, và Terminal mở trên chính server đó.

**Chạy trong Terminal** có trong menu chuột phải của file chạy được, hoặc có tên đuôi `.sh`: một tab terminal mở ở thư mục của file với `./tên` gõ sẵn (`sh ./tên` khi file không có quyền chạy), và không có gì chạy cho tới khi bạn bấm Enter, nên bạn đọc hoặc sửa dòng lệnh trước được.

**Khung chi tiết**: nút **i** trên thanh công cụ (`⌘I`) mở một khung cạnh danh sách. Với mục đang chọn: loại, dung lượng, ngày sửa, quyền (`rwxr-xr-x` và bát phân), chủ và nhóm theo tên, đích của link và đường dẫn đầy đủ, kèm nút mở, chép đường dẫn hoặc hiện menu. Phía trên, cao tối đa bằng khung và cuộn riêng, là bản xem trước: ảnh hoặc 400 dòng đầu của file văn bản, đọc sau khi chọn một chút nên lướt danh sách không đọc gì; cuộn khung xuống để xem chi tiết. Markdown hiện đã định dạng (tiêu đề, danh sách, code, trích dẫn, bảng), có **Mã nguồn** để xem chữ gốc: link hiện địa chỉ nhưng không mở, ảnh chỉ hiện tên chứ không tải, HTML trong file vẫn là chữ. Chữ trong bản xem trước bôi đen chép được. File trên 256 KB (ảnh trên 20 MB) hoặc không phải văn bản thì ghi rõ. File có tên thường chứa bí mật (`.env`, `*.pem`, `*.key`, `id_rsa`, `*credentials*`, `.pgpass` và vài tên khác) không được đọc cho tới khi bạn bấm **Hiện**; việc này chỉ dựa vào tên file, nên bí mật nằm trong file khác vẫn hiện. Kéo mép khung để đổi độ rộng. Chọn nhiều mục thì hiện số mục và tổng dung lượng; không chọn gì thì khung mô tả thư mục đang mở. Khung tự ẩn khi cửa sổ không đủ rộng cho cả hai.

![Khung chi tiết cạnh danh sách file, xem trước một ảnh](assets/screenshots/files-details.jpg)

Cài đặt → Files có thể ẩn các tên bắt đầu bằng dấu chấm (mặc định hiện); chỉ làm danh sách gọn hơn, file vẫn còn trên server.

Cài đặt → Files → **Hiện dung lượng thư mục** cho thư mục có dung lượng ở cột Dung lượng như file; sắp xếp theo dung lượng và tổng của các mục đang chọn cũng tính cả thư mục. `≥` nghĩa là có phần không đọc được hoặc nằm trên ổ đĩa khác, `--` là không rõ dung lượng; di chuột vào để xem lý do. Mặc định tắt, vì đo là server phải đọc mọi thứ trong thư mục: `du` chạy cho mỗi thư mục bạn mở, tối đa 30 giây, và dừng khi bạn rời đi. Không có trên server chỉ có SFTP và Alpine.

Ô tìm lọc thư mục đang xem. Chọn **Cả cây** hoặc **Nội dung** rồi nhấn Enter để tìm trên server: `find` theo tên trong cả cây thư mục, hoặc `grep` trong nội dung file (bỏ qua file nhị phân, `.git` và `node_modules`). Tối đa 500 kết quả, kèm đúng lệnh đã chạy; kết quả nội dung mở trong Editor đúng dòng, nút thư mục hiện file trong thư mục chứa nó. Chỗ không có quyền đọc chỉ được đếm, không thử lại bằng root; nút **Dừng** ngắt lần tìm lâu.

![Tìm nội dung file trên server](assets/screenshots/files-search.jpg)

## Lối tắt trên màn hình chính

Kéo file, thư mục hoặc script từ Files ra nền desktop, hoặc chuột phải và chọn "Thêm vào màn hình chính" (`⌘⌥P`). Double-click để mở: thư mục vào Files, file vào Editor, script chạy trong một tab Terminal. Mỗi server có màn hình riêng, nên `deploy.sh` của staging không xuất hiện trên production. Chuột phải vào icon và chọn Tùy chỉnh (`F2`) để đặt tên riêng, chọn icon có sẵn kèm màu, hoặc dùng ảnh từ máy, giống một alias: file trên server giữ nguyên tên, và hộp thoại chạy luôn hiện tên thật. Davish lưu đường dẫn và các lựa chọn này trên máy bạn, không bao giờ lưu nội dung file.

Lần đầu chạy một script, Davish hiện tên server và đúng lệnh. Chọn "Lần sau chạy luôn" thì lần sau chạy ngay, với điều kiện nội dung script còn nguyên; script bị sửa thì Davish hỏi lại kèm cảnh báo. Trong lúc chạy, Terminal hiện thời gian và nút **Dừng**, icon có nút X; cả hai gửi Ctrl-C vào đúng phiên đó. Xong thì có thông báo kèm mã thoát, và mỗi lần chạy được ghi vào nhật ký lệnh.

![Script chạy từ lối tắt trên màn hình chính](assets/screenshots/shortcuts.jpg)

## Widget

Các ô nhỏ hiện số liệu trực tiếp trên màn hình nền của từng server, nằm sau cửa sổ: **Monitor** (CPU, RAM và mạng), **Ổ đĩa**, **RAM** (đang dùng, cache và còn trống, kèm swap), tình trạng **Docker**, **Services** và **Máy chủ** (mọi server dạng chữ viết tắt kèm chấm kết nối; bấm để chuyển sang server đó). Mỗi widget có cỡ nhỏ hoặc vừa, bấm vào là mở app tương ứng. Thêm widget từ app Widgets hoặc **Xem → Thêm widget**; ở chế độ sửa, kéo widget tới chỗ muốn đặt (nó nằm đúng nửa hàng nơi bạn thả, widget bên dưới nhường xuống vừa đủ), đổi cỡ hoặc gỡ đi. Monitor, Ổ đĩa và RAM dùng chính số liệu thanh menu đã đọc, không chạy thêm lệnh nào; Docker và Services chạy một lệnh liệt kê chỉ đọc mỗi phút khi Davish đang ở phía trước. **Cài đặt → Hiệu năng**, hoặc chế độ Nhẹ, tắt hết widget.

## Editor

CodeMirror 6, tô màu cho nginx, YAML, JSON, shell, env và file cấu hình. Lưu atomic giữ nguyên mode và chủ file, sao lưu file trong `/etc`, cảnh báo khi file đã đổi trên server. File bạn không ghi được mở ở chế độ chỉ đọc, có **Sửa bằng sudo…**: khi lưu, Davish hiện đúng lệnh rồi ghi file bằng root, hoặc dùng `sudoedit` trong Terminal.

Cài đặt → Editor chọn cỡ chữ, xuống dòng khi dòng dài, số dòng, dấu cho khoảng trắng và tab (để thấy tab lẫn trong file YAML) và phím Tab chèn gì (2 dấu cách, 4 dấu cách hoặc Tab), cùng lựa chọn sao lưu.

## Xem ảnh

Bấm đúp vào một ảnh (PNG, JPEG, GIF, WebP, AVIF, BMP, ICO hoặc SVG) hoặc một video MP4 trong Files là file mở trong cửa sổ Xem ảnh thay vì Editor; ← và → chuyển qua các ảnh và video khác trong cùng thư mục, phím Space để phát / tạm dừng. Không có gì được tải xuống đĩa: Davish đọc file qua SFTP trong lúc đang xem, mỗi lần tối đa 8 MB, bằng một liên kết chỉ tới đúng file đó và hết hiệu lực khi app khóa, server ngắt kết nối hoặc file được đóng. Khi Davish khóa, file đang phát dừng ngay và sau khi mở khóa quay lại đúng giây đó, ở trạng thái tạm dừng. Video có phát được hay không tùy bộ giải mã của hệ thống, và video hệ thống không giải mã được thì báo rõ thay vì để cửa sổ trống. Trên Linux video chưa phát được: WebKitGTK không phát trực tiếp video từ app, nên cửa sổ Xem ảnh báo rõ điều đó. Các định dạng video khác và âm thanh chưa được hỗ trợ.

## Logs

Theo dõi journal của dịch vụ, một file hoặc một container. Lọc, tạm dừng, tô dòng lỗi, bấm đường dẫn file để mở trong Editor đúng dòng. Log không đọc được thì được theo dõi lại bằng root qua `sudo`.

Ô lọc chỉ lọc các dòng đang hiện. **Tìm trong toàn bộ** (hoặc Enter trong ô lọc) tìm trong cả lịch sử của nguồn log ngay trên server và trả 500 dòng khớp gần nhất: `grep` với file, `journalctl -g` với journal, `docker logs | grep` với container. Với file, bấm một kết quả để đọc các dòng xung quanh rồi lật trang trước, trang sau; `sed` chỉ đọc đúng trang đó, nên file log vài GB cũng không phải tải về.

![Đọc quanh một dòng khớp trong file log](assets/screenshots/logs-search.jpg)

<img src="assets/screenshots/logs.jpg" alt="Logs với đường dẫn file bấm được" width="100%">

## Monitor

CPU từng nhân, bộ nhớ và swap, ổ đĩa, mạng theo interface, GPU (NVIDIA, AMD, Intel), tiến trình. Cảnh báo RAM và ổ đĩa chỉnh được ngưỡng.

Bên dưới các biểu đồ, trang **Tổng quan** mô tả máy trong bốn thẻ: hệ thống (OS, kernel, ảo hóa, khởi động lúc nào, múi giờ, systemd, ai đang đăng nhập), phần cứng (model CPU, số nhân và luồng, RAM, swap), ổ đĩa (mỗi ổ ghi NVMe, SSD, HDD hay ổ ảo, kèm model, dung lượng và những gì được mount trên đó; bấm mount để mở Ổ đĩa; có Docker thì mount chứa dữ liệu Docker được gắn nhãn, và mỗi mount ghi các project hoặc container có volume hay bind mount trên đó) và mạng (interface xếp theo LAN, VPN như Tailscale hay WireGuard, rồi bridge Docker, kèm địa chỉ, gateway mặc định và DNS). Đọc một lần bằng `lsblk`, `ip` và `/proc`; server thiếu các công cụ này thì chỉ hiện ít hơn.

Bên dưới các thẻ GPU, bảng **Tiến trình** liệt kê các tiến trình đang dùng GPU, giống nvtop: PID, người dùng, GPU, loại (tính toán hay đồ họa), mức sử dụng, bộ nhớ GPU và tỉ lệ trên card, CPU, bộ nhớ máy và dòng lệnh, sắp xếp được theo mọi cột. Davish đọc `nvidia-smi` (`--query-compute-apps` và một mẫu `pmon` dài một giây) cùng `/proc` của riêng các tiến trình đó, mỗi 3 giây và chỉ khi đang mở tab GPU. Driver không có `pmon` (chế độ MIG, một số driver cũ) thì chỉ hiện tiến trình tính toán, không có mức sử dụng; Windows ở chế độ WDDM không báo bộ nhớ GPU theo từng tiến trình; tiến trình `nvidia-smi` thấy nhưng phiên đăng nhập không thấy (`nvidia-smi` chạy trong container) vẫn giữ tên, nhưng không có người dùng, CPU hay bộ nhớ máy. GPU AMD và Intel không có `nvidia-smi`: trên Linux, Davish đọc thẻ từ `/sys/class/drm` (AMD: tải, bộ nhớ GPU, nhiệt độ, công suất; Intel: chỉ có tên vì driver không báo tải) và đọc thời gian GPU cùng bộ nhớ GPU của từng tiến trình từ các descriptor DRM trong `/proc/PID/fdinfo`, nguồn nvtop dùng, nên cột mức sử dụng chỉ có từ lần đọc thứ hai, và tài khoản không phải root chỉ thấy tiến trình của chính nó. Trên Windows, mọi hãng đọc từ bộ đếm hiệu năng GPU (tải theo engine, bộ nhớ theo card và theo tiến trình), không có nhiệt độ hay công suất.

Trên server Windows (OpenSSH, Windows PowerShell 5.1, không cài thêm gì) Monitor đọc cùng các số liệu qua PowerShell và CIM: CPU, bộ nhớ, ổ đĩa, mạng, I/O đĩa và tiến trình. Windows không có load average, I/O wait hay steal nên các mục đó được ẩn. Các app cần Linux (Services, Docker, Logs, Cron, Nginx…) chưa dùng được trên server Windows; Launchpad hiện chúng mờ.

Trên server FreeBSD (9.x tới 14.x, chỉ dùng công cụ có sẵn, không cài thêm gì) Monitor đọc CPU, bộ nhớ, swap, dung lượng ổ đĩa, mạng, thời gian chạy và tiến trình qua `sysctl`, `swapinfo`, `netstat`, `df` và `ps`. FreeBSD không đếm I/O wait hay steal nên hai mục đó luôn là 0; tốc độ đọc ghi đĩa và GPU chưa được đọc, và trang Tổng quan không có phần ổ đĩa vật lý và interface mạng. Terminal, Files, Editor, Cron, Khóa SSH, Git, Database và Logs cũng mở được. Các app dựa vào systemd, apt, Docker hay công cụ GNU (Services, Gói, Docker, Cổng, Ổ đĩa, An ninh, Nginx, Ollama) tạm thời vẫn bị mờ.

## Tất cả server

Mọi server trong một cửa sổ, mở từ menu server, Launchpad hoặc Spotlight: đã kết nối chưa, CPU, RAM, ổ `/`, load, thời gian chạy và mạng, kèm số cảnh báo (service lỗi, container khởi động lại liên tục, ổ đầy…) và cảnh báo mới nhất. Kết nối hoặc chuyển sang server ngay trên thẻ của nó. Số liệu chỉ được thu khi cửa sổ đang mở, qua cùng phiên mà Monitor dùng. **Kết nối tất cả** nối các server đang hiện mà chưa kết nối, bốn cái một lúc, có nút Dừng, và không tự chạy khi mở app. Host key mới, lệnh proxy cần xác nhận hay mật khẩu chưa lưu không bật hộp thoại dồn dập; các server đó được liệt kê khi chạy xong, mỗi cái có nút riêng.

**Thông tin đăng nhập đã lưu.** Trong form server, tích **Lưu thông tin đăng nhập này cho server khác** thì user, cách đăng nhập, đường dẫn khóa và mật khẩu hoặc passphrase được giữ cho server sau: chọn nó ở **Thông tin đăng nhập đã lưu** là các ô được điền sẵn, bí mật được chép sang server đó khi bạn lưu. Bí mật nằm trong keychain hệ thống, được khóa app bọc. Mỗi server giữ bản riêng: sửa hay xóa thông tin đăng nhập đã lưu (Cài đặt → Bảo mật) không đổi server nào.

Nút **Bản đồ** trên thẻ server đã kết nối cho thấy request nào tới chương trình nào: mỗi site nginx là một chuỗi `tên miền → nginx :443 → :3000 → container (stack)`, site tĩnh kèm thư mục, và các cổng mở ra ngoài mà không site nào proxy tới. Cổng database mở ra Internet, upstream không ai nghe và chứng chỉ hết hạn trong 14 ngày được đưa lên đầu, mỗi cái có nút mở đúng app để sửa; mỗi mắt xích bấm được để mở app của nó (Nginx, Trình duyệt, Docker tại container đó). Bên dưới là những gì đang chạy (stack compose và chương trình đang nghe) và các ổ đĩa. Bản đồ chỉ đọc những gì Nginx, Cổng, Docker và Ổ đĩa vốn đã đọc. Cửa sổ có ô lọc theo tên, host, nhãn hoặc nhóm, và từ 4 server trở lên còn xếp server có cảnh báo lên trước được. Dạng **Danh sách** hiện mỗi server một dòng gọn (số liệu, cảnh báo, bản đồ, kết nối hoặc ngắt kết nối, sửa), và cửa sổ tự thêm, nhập, sửa, ngắt kết nối server. `⌘O` (Ctrl+O) mở nó từ bất cứ đâu.

**Nhóm và bộ lọc.** Đặt **Nhóm** cho server trong hộp thoại của nó (một cấp, tối đa 40 ký tự) thì cửa sổ xếp các server dưới tiêu đề thư mục gập được, ở cả dạng thẻ lẫn dạng bảng; thư mục cho biết bao nhiêu server trong đó đang chạy và số cảnh báo, và nhớ bạn đã gập hay chưa. Thanh bên lọc theo trạng thái kết nối (Tất cả, Đã kết nối, Bị lỗi, Chưa kết nối), theo nhóm và theo nhãn, mỗi mục có số đếm; ô tìm kiếm khớp tên, host, nhãn và nhóm. Không server nào có nhóm thì danh sách trông như trước. Menu server trên thanh menu cũng chia nhóm như vậy, và `⌘1…⌘9` theo đúng thứ tự nó hiện: nhóm A là 1, 2, 3, nhóm B là 4, 5, 6.

**Nhãn** giúp phân biệt môi trường. Trong hộp thoại thêm hoặc sửa server, chọn `local`, `staging`, `prod` hoặc tự gõ nhãn (tối đa 24 ký tự); nhãn lấy màu của server. Nhãn hiện cạnh tên server trên menu bar, trong menu server, trong cửa sổ này và trên thanh tiêu đề của mọi cửa sổ, và một vạch mảnh cùng màu chạy dưới menu bar, nên chữ `prod` màu đỏ luôn thấy dù đang mở app nào. Từ hai nhãn trở lên, menu server và cửa sổ này lọc được theo nhãn, ô tìm kiếm ở đây cũng khớp nhãn. Server không có nhãn trông y như trước.

**Server có hỏi mã (2FA).** Khi server hỏi thêm ngoài mật khẩu lúc đăng nhập, như mã dùng một lần hay lựa chọn của Duo, một hộp thoại hiện đúng câu hỏi của server, tách riêng với chữ của Davish, và câu trả lời chỉ gửi tới server đó. Nếu server gửi một link đăng nhập (OIDC hoặc SAML), hộp thoại hiện link và chờ tới năm phút để bạn làm xong trong trình duyệt. Mật khẩu đã lưu được điền vào đúng chỗ server hỏi mật khẩu; mã thì không bao giờ lưu. Đăng nhập một lần dùng cho mọi app. Nếu rớt kết nối, server loại này chờ bạn bấm kết nối lại.

**Nhân bản** (icon sao chép trên thẻ hoặc hàng) mở hộp thoại thêm server đã điền sẵn từ server đó: host, cổng, user, cách đăng nhập, đường dẫn key, server nhảy, nhóm, nhãn và màu, tên thành `tên (copy)`. Sửa chỗ khác biệt rồi lưu; chưa lưu thì chưa có gì được tạo. Mật khẩu và passphrase của key không được sao chép, control socket của ssh cũng không (nó thuộc về một server). Mỗi server hiện logo của hệ điều hành nó chạy (Ubuntu, Debian, Fedora, Arch, Windows, macOS và nhiều hơn) cạnh tên, ở thẻ, danh sách và menu chọn server. Davish đọc từ `/etc/os-release` khi server kết nối và nhớ lại, nên lần sau có ngay trước khi kết nối; trước đó, và với hệ không có logo riêng, cạnh tên là hình server đơn giản.

<img src="assets/screenshots/servers.jpg" alt="Mọi server theo thư mục nhóm, kèm nhãn" width="100%">

<img src="assets/screenshots/server-menu.jpg" alt="Menu server chia nhóm, kèm nhãn và số ⌘1…⌘9" width="100%">

**Chạy lệnh…** chạy một lệnh trên các server bạn chọn, như `ssh server lệnh`: mỗi server một tab terminal, tối đa 4 server cùng lúc, các server còn lại chờ lượt. Server nào hỏi lại (mật khẩu sudo, `[Y/n]`) thì tab đó được đưa lên để bạn trả lời ngay trong tab; Davish không bao giờ tự nhập mật khẩu sudo khi chạy nhiều server. Hộp xác nhận hiện đủ tên server và đúng lệnh; từ 3 server trở lên, hoặc lệnh trông như xóa, dừng, ghi đè thứ gì đó, phải gõ số server mới chạy. Mỗi tab kết thúc với exit code; **Chạy lại** cho các server lỗi. **Cập nhật package** dựng lệnh cập nhật riêng cho từng server với `sudo -n`: server nào sudo đòi mật khẩu sẽ báo, kèm nút mở Terminal. Mỗi server có một dòng trong Nhật ký lệnh.

<img src="assets/screenshots/multi-run.jpg" alt="Một lệnh trên 4 server, một tab đang chờ mật khẩu sudo" width="100%">

## Services

Dịch vụ systemd theo trạng thái, chi tiết và journal; khởi động, dừng, khởi động lại. Xóa dịch vụ không còn dùng: unit do admin tạo thì xóa file, unit của gói (như `certbot` cũ) thì chặn hẳn cùng timer chạy nó. Đăng nhập bằng user thường, Davish chạy qua `sudo` những gì systemd từ chối: hỏi mật khẩu sudo một lần mỗi phiên, chỉ giữ trong bộ nhớ (không lưu ổ đĩa, keychain hay nhật ký, mất sau 15 phút không dùng, khi ngắt kết nối hoặc khóa app), đưa cho sudo qua stdin, không bao giờ nằm trên dòng lệnh.

<img src="assets/screenshots/services.jpg" alt="Services" width="100%">

## Không phải root?

Đăng nhập bằng user có quyền `sudo` thì các app chạy bằng root những gì server từ chối: Services, Docker (khi không thuộc nhóm `docker`), Cron, Logs, Files và Editor, Disk, Nginx, An ninh và Database. Davish hiện đúng lệnh và hỏi mật khẩu sudo một lần cho mỗi server trong mỗi phiên: các app của server đó dùng chung cho tới khi 15 phút không dùng tới (giống chính sudo; chọn 5 phút, 1 giờ hoặc cả phiên ở **Cài đặt → Bảo mật**), khi bạn ngắt kết nối, mất kết nối hoặc khóa app. Sau đó sẽ hỏi lại. Mật khẩu chỉ giữ trong bộ nhớ (không ghi ra đĩa, keychain hay log) và đưa cho sudo qua stdin, không bao giờ trên dòng lệnh. **Quên mật khẩu sudo** trong menu server xóa nó ngay. Nếu không bao giờ muốn nhập nó trong Davish, tắt **Cài đặt → Bảo mật → Nhập mật khẩu sudo trong Davish**: Davish khi đó chỉ dùng root hoặc sudo không cần mật khẩu, còn thao tác nào cần mật khẩu thì đề nghị chạy lệnh trong Terminal. Sudo không cần mật khẩu thì không hỏi gì. User không có quyền sudo thì không được hỏi. Những gì có thể khóa bạn khỏi server (bật ufw) và đường dẫn mà user khác có thể tráo vẫn chỉ qua Terminal.

## Docker

Bố cục như Docker Desktop. Container dạng thẻ hoặc bảng, chuyển bằng nút trên thanh công cụ. Mặc định là dạng bảng. Dạng thẻ cho mỗi project compose, hoặc container chạy riêng, một thẻ: favicon của chính dự án, không có thì framework mà code dùng (Next, Nest, Express, Django, Laravel…, đọc `package.json` và các file tương tự trong thư mục project qua SFTP), không có nữa thì logo của image Davish nhận ra (n8n, WordPress, Postgres…); không tìm được gì thì không có avatar, bao nhiêu container đang chạy, image, các cổng publish (bấm để mở trong Trình duyệt của Davish), CPU và RAM, viền đỏ khi có container khởi động lặp; bấm thẻ để xem các container của nó. Dạng bảng hiện logo, tên kèm image ở dòng dưới, trạng thái, cổng dạng `8080→80`, CPU, RAM và thời gian tạo của từng container, gom theo project compose bằng đường dạng cây, dòng của project hiện CPU và RAM chúng dùng chung; khởi động lại, chạy hoặc dừng, xóa và menu ⋮ (log, shell trong container, chi tiết) nằm ngay trên dòng, mọi thao tác phá hủy đều hiện đúng lệnh trước. Cổng publish bấm là mở trong Trình duyệt của Davish. Image kèm dung lượng image đang được dùng, các layer và cấu hình; chạy image trong Terminal hoặc xóa image không dùng. Volume kèm dung lượng và còn container nào dùng không. Vẫn cảnh báo container khởi động lại liên tục. Container vẫn chạy nhưng health check báo unhealthy có chấm vàng thay vì xanh. Trong chi tiết container, thư mục gắn và thư mục dự án compose là link mở thẳng trong Files, kèm nút **Mở file compose**.

**Pull image…** và **Chạy container mới…**: form nhập tên, image, cổng, biến môi trường (gõ tay hoặc file `.env`), volume, chính sách khởi động lại, network rồi sinh đủ lệnh `docker run`. Cổng mặc định bind `127.0.0.1`, cảnh báo khi bind `0.0.0.0`. Lệnh được gõ sẵn vào Terminal để bạn nhấn Enter và xem tiến độ.

**Compose**: menu ⋮ của mỗi project có up, pull, restart, down và mở file compose trong Editor; **Stack compose mới…** ghi `compose.yaml` từ mẫu (một container, web + database, app + Redis) vào một thư mục, không bao giờ ghi đè file đã có. Tạo network, volume, và sao chép container bất kỳ thành lệnh `docker run` dựng lại nó.

**Podman**: server dùng Podman chạy ngay trong app này. Davish xem một lần server có `docker`, `podman` hay cả hai (lệnh `command -v` chỉ đọc, không bao giờ qua sudo), dùng Podman khi chỉ có nó, và hiện công tắc **Docker | Podman** khi có cả hai. Mọi thứ đều chạy với Podman: container, log và chi tiết, start, stop, restart, xóa, image, volume, thẻ Disks, tạo container và network, copy thành `podman run`, và stack compose, mỗi hộp xác nhận hiện đúng dòng `podman …` sẽ chạy. Compose vào thư mục dự án trước (`cd … && podman compose -p …`), cách mà cả podman-compose lẫn docker-compose đều nhận. `docker` thật ra là Podman (`podman-docker`) cũng đọc đúng.

<table><tr>
  <td><img src="assets/screenshots/docker.jpg" alt="Docker với một project compose và một container khởi động lại liên tục"></td>
  <td><img src="assets/screenshots/docker-images.jpg" alt="Một image và các layer của nó"></td>
</tr></table>

## Cron

Crontab của bạn và của hệ thống, lịch nói bằng lời, lần chạy kế tiếp theo giờ server, sửa an toàn có sao lưu. Có quyền sudo thì crontab của root cũng hiện và sửa được, các file cron hệ thống không đọc được thì đọc bằng root.

Mỗi tác vụ liệt kê các file và thư mục trong lệnh của nó (script, log, thư mục `cd`), bấm là mở trong Editor hoặc Files. Tác vụ hệ thống mở được file cron và thư mục chứa nó.

**Báo khi lỗi qua** một kênh [Notify](#notify): chọn kênh khi thêm hay sửa tác vụ, dòng crontab thành `( lệnh ) || "$HOME/.local/bin/davish-notify" -c kênh "cron failed on $(hostname): …"`, nên có tin nhắn khi lệnh thoát với lỗi. Hộp xác nhận hiện đầy đủ dòng crontab, mở sửa lại vẫn thấy lệnh gốc và kênh tách riêng. Không có với crontab của root.

<img src="assets/screenshots/cron.jpg" alt="Tác vụ cron với lịch nói bằng lời" width="100%">

## Nginx

Site, server block và upstream; bật/tắt site, `nginx -t` trước mỗi lần reload, lỗi mở đúng dòng; cảnh báo chứng chỉ TLS sắp hết hạn. Xóa site, kèm chứng chỉ Let's Encrypt nếu không site nào khác dùng.

**Site mới…** dựng reverse proxy (tới một cổng hoặc container, có tùy chọn WebSocket), thư mục tĩnh hoặc PHP-FPM (tự tìm socket php-fpm đã cài). Bạn thấy và sửa được cấu hình sinh ra cùng lệnh chính xác trước khi chạy; site chỉ được bật khi `nginx -t` qua, lỗi thì tắt lại và hiện lỗi của nginx.

Khi server không có nginx riêng nhưng có một container Docker hoặc Podman đang chạy nginx (image `nginx`, `nginx-proxy-manager` hay `nginx-unprivileged`), app quản lý nginx đó thay vì mời cài thêm một nginx thứ hai tranh cổng 80 và 443 với nó: site, server block và chứng chỉ, đọc bằng `docker cp`, còn `nginx -t` và reload chạy ngay trong container. File được bind mount hoặc volume đặt trên server mở trong Editor; file chỉ nằm trong container, và host do nginx-proxy-manager ghi, hiện chỉ đọc. Có nhiều container nginx thì chọn ở thanh bên. Vẫn có **Vẫn cài nginx lên server**, cho container không dùng hai cổng đó.

**Bật HTTPS…** kiểm tra (từ máy bạn) từng tên miền đã trỏ về server chưa, cảnh báo tên nào chưa, rồi mở Terminal với `sudo certbot --nginx -d …` gõ sẵn (tùy chọn chuyển HTTP sang HTTPS).

**Sửa nhanh…** thêm tên miền, đổi địa chỉ proxy (gợi ý từ những gì đang nghe trên server), bật/tắt gzip, đặt giới hạn dung lượng tải lên. File hiện tại được sao lưu trước và trả lại nếu `nginx -t` lỗi.

**Apache và Caddy** (#278): app giờ tên là Web server. Khi server có Apache (`/etc/apache2` trên Debian và Ubuntu, `/etc/httpd` trên RHEL và Fedora) hoặc Caddy (`/etc/caddy/Caddyfile` và các file mà dòng `import` ngoài cùng của nó chỉ tới), chọn ở đầu thanh bên để xem site: tên miền, địa chỉ lắng nghe, thư mục gốc, proxy và chứng chỉ TLS kèm hạn, mở từng file trong Editor đúng dòng. Site được đọc qua SFTP. Thanh công cụ kiểm tra cấu hình (`apache2ctl -t` hoặc `apachectl -t`, `caddy validate`) và reload sau khi kiểm tra đạt (`systemctl reload apache2`, `httpd` hoặc `caddy`), lệnh nào cũng hiện trong hộp xác nhận trước; kiểm tra lỗi thì chỉ ra file và dòng, không reload gì. Trên Debian và Ubuntu, site Apache trong `sites-available` bật/tắt bằng link trong `sites-enabled` như nginx: tắt site chỉ xóa đúng link đó.

**OpenLiteSpeed** (#278): server có `/usr/local/lsws/conf/httpd_config.conf` thì OpenLiteSpeed nằm trong cùng danh sách chọn. Mỗi virtual host của file cấu hình chính là một mục: tên miền và địa chỉ lắng nghe lấy từ dòng `map` của listener, rồi file cấu hình riêng (`configFile`) cho thêm thư mục gốc, các ứng dụng ngoài kiểu proxy và chứng chỉ trong `vhssl` (không có thì dùng của listener). Virtual host không listener nào trỏ tới thì không phục vụ gì và hiện là tắt. Cũng chỉ đọc qua SFTP; thành viên của `vhTemplate` chưa được liệt kê.

<table><tr>
  <td><img src="assets/screenshots/nginx.jpg" alt="Site nginx với chứng chỉ TLS"></td>
  <td><img src="assets/screenshots/remove.jpg" alt="Xóa site nginx cùng chứng chỉ"></td>
</tr></table>

## Gói

Gói apt, dnf, yum, zypper hoặc apk đã cài và có bản cập nhật, bản vá bảo mật lên đầu, có thông báo khi kết nối. Các runtime và chương trình trên server (nginx, MariaDB, Redis, Docker, Node.js qua nvm, PHP với php-fpm, Python…) kèm phiên bản, file cấu hình và dịch vụ; tìm được bằng Spotlight. Cài và nâng cấp thì gõ sẵn lệnh `sudo` vào Terminal cho bạn.

Server chưa có Docker, nginx, git, MariaDB hay PostgreSQL thì app tương ứng báo ngay và hiện lệnh cài cho đúng bản Linux của server (apt, dnf, yum hoặc apk), kèm bật và chạy dịch vụ; một nút gõ sẵn lệnh vào Terminal để bạn xem rồi tự chạy. Lệnh của Docker còn thêm bạn vào nhóm `docker`, app nói rõ nhóm này có quyền ngang root và có nút kết nối lại để nhóm có hiệu lực. Cài xong, quay lại cửa sổ là app mở bình thường. Tài khoản không có quyền sudo thì chỉ được báo nhờ người quản trị server cài.

<p><img src="assets/screenshots/install.jpg" alt="Docker đề nghị cài trên server chưa có"></p>

<table><tr>
  <td><img src="assets/screenshots/packages.jpg" alt="Bản cập nhật, bản vá bảo mật lên đầu"></td>
  <td><img src="assets/screenshots/packages-apps.jpg" alt="Chương trình trên server"></td>
</tr></table>

## Database

Database MariaDB/MySQL, PostgreSQL và MongoDB kèm dung lượng, cùng các file SQLite, mở từ Launchpad hoặc Spotlight. Tạo database và user sở hữu nó với mật khẩu ngẫu nhiên, chỉ hiện một lần và không lưu ở đâu; câu lệnh gửi qua stdin nên mật khẩu không nằm trong nhật ký lệnh hay lịch sử shell. Xóa database sau khi gõ đúng tên. Dump ra `~/db-backups` (`mysqldump` / `pg_dump`, nén gzip) rồi tải về từ Files, hoặc khôi phục từ bản dump sau khi xem lệnh chính xác và gõ đúng tên. Mở database server qua tunnel để dùng công cụ của bạn. Davish kết nối bằng user của bạn hoặc user `postgres`; khi chỉ root vào được thì đi qua `sudo`, hỏi mật khẩu sudo một lần mỗi phiên, file dump vẫn nằm trong `~/db-backups` của bạn.

**MongoDB** hiện từng database kèm số collection. Khi bật xác thực, đăng nhập một lần bằng host, cổng, user, mật khẩu hoặc connection string: Davish thử trước, được mới lưu vào keychain của máy này như mật khẩu SSH, không bao giờ vào file; **Quên thông tin đăng nhập** để xóa. Connection string đi vào `mongosh` qua stdin nên không nằm trên dòng lệnh, trong `ps` hay nhật ký lệnh; `mongodump` và `mongorestore` đọc nó từ một file chỉ bạn đọc được, bị xóa ngay khi chạy xong.

**Dò** tìm (chỉ đọc) database server đang chạy (kèm cổng MongoDB và có bật xác thực không) và file SQLite trong `/var/lib`, `/opt`, `/srv` và thư mục home, bấm một lần để thêm. File **SQLite**, thêm bằng đường dẫn hoặc **Mở bằng Database** trong Files, hiện bảng và số dòng; bấm tên bảng để xem dữ liệu, chỉ đọc, 100 dòng mỗi trang, sắp xếp theo cột hoặc lọc theo chữ một cột có chứa, chữ dài bị cắt và BLOB chỉ hiện kích thước nên xem nhanh mà không nặng app. Database MariaDB/MySQL và PostgreSQL mở theo cùng cách: danh sách bảng và view, rồi dữ liệu một bảng, chỉ đọc, 100 dòng mỗi trang, sắp xếp theo cột hoặc lọc theo chữ một cột có chứa, và xuất ra CSV, JSON, XML hoặc SQL `INSERT` theo đúng thứ tự và bộ lọc đó. File SQLite backup bằng cơ chế backup trực tuyến của SQLite (an toàn khi app đang ghi); khôi phục thì gõ sẵn vào Terminal vì app đang dùng file phải dừng trước. Khối **Davish kết nối thế nào?** trong app giải thích tất cả bằng lời dễ hiểu.

**Mở bảng bằng tab**, như MongoDB Compass: bấm một bảng hay collection là mở tab mới, hoặc chuyển tới tab đã có của nó. Tab đang xem nổi bật, mỗi tab có nút ×, nút **+** quay về danh sách để mở bảng khác. Tab nhớ cả database của nó, kể cả file SQLite.

<img src="assets/screenshots/database.jpg" alt="MariaDB, PostgreSQL, MongoDB và SQLite trong app Database" width="100%">

<img src="assets/screenshots/sqlite-rows.jpg" alt="Xem dữ liệu một bảng SQLite, 100 dòng mỗi trang" width="100%">

## Ollama

Các model Ollama trên server, mở từ Launchpad hoặc Spotlight. **Tìm** dò (chỉ đọc) container của image `ollama`, ở cổng host publish cổng của Ollama (container chạy với `-p 11435:11434` được tìm thấy ở 11435), và tiến trình `ollama` chạy ngay trên server, với cổng lấy từ `OLLAMA_HOST` của nó. Instance khác thì thêm theo cổng, và theo địa chỉ khi nó chạy trên một máy khác trong mạng của server: Davish hỏi phiên bản của nó trước rồi mới nhớ cho server đó. Khi Docker cần sudo, Tìm báo điều đó và dò container sau khi bạn nhập mật khẩu sudo.

Mỗi instance liệt kê model kèm dung lượng, số tham số, lượng tử hoá, lần sửa gần nhất và model nào đang nằm trong bộ nhớ. **Tải model…** nhận tên trên ollama.com/library và hiện tiến độ; việc tải chạy trên server và vẫn tiếp tục khi bạn đóng cửa sổ. **Cập nhật** tải lại một model và **Xoá** gỡ một model, đều sau khi hiện request chính xác. **Playground** chat với một model, câu trả lời hiện dần, phần suy nghĩ của model suy luận được thu gọn, kèm số token mỗi giây; không có gì được lưu.

Davish gọi API của Ollama qua kết nối SSH của bạn, bằng một kênh tới cổng như server thấy: không cài gì lên server và không có gì lắng nghe trên máy của bạn. SSH của server phải cho chuyển tiếp cổng (`AllowTcpForwarding`, mặc định bật). Tải và xoá được ghi vào nhật ký lệnh dưới dạng lệnh `curl` làm điều tương tự từ server.

## Triển khai app

Mở từ Launchpad hoặc Spotlight: trình hướng dẫn từ repo git, image Docker hoặc thư mục có sẵn trên server, chạy bằng dịch vụ systemd (unit file sinh từ form), docker compose, container hoặc file tĩnh, sau một site nginx trên tên miền của bạn kèm chứng chỉ Let's Encrypt. Mọi file và lệnh hiện ra trước khi chạy; sau đó chạy từng bước trong Terminal, dừng ở bước đầu tiên bị lỗi. Trang cuối liệt kê những gì đã tạo và một lệnh gỡ toàn bộ để làm lại.

**Báo khi xong qua** một kênh [Notify](#notify): deploy gửi tin khi xong, hoặc khi dừng vì một bước lỗi. Gửi tin hỏng không làm deploy bị tính là lỗi.

## Notify

Gửi tin từ server tới **Telegram**, **Zalo Bot**, **Discord**, **WeCom** (WeChat công việc), **ntfy** hay một **webhook** bất kỳ, cho cron job, deploy và script của bạn. Davish cài một script nhỏ, `~/.local/bin/davish-notify`, chỉ cần `sh` và `curl`; không có gì chạy nền, và không có dịch vụ nào của Davish đứng giữa: server nói chuyện thẳng với app chat.

Thêm kênh kèm logo và hướng dẫn ngắn lấy token (@BotFather của Telegram, Zalo Bot Manager, webhook nhóm Discord hay WeCom, một topic ntfy). Mỗi kênh là một file trong `~/.config/davish-notify/channels/` chỉ user của bạn đọc được; script đọc từng dòng chứ không chạy file, và đưa secret cho curl qua đầu vào chuẩn nên không bao giờ hiện trong `ps`. Davish không giữ bản sao secret nào: sửa kênh thì phải dán lại. **Gửi thử** gửi một tin ngay và báo dịch vụ có nhận không.

**Cách dùng** có sẵn các dòng để chép cho từng kênh:

```sh
davish-notify -c telegram "Backup xong"
make deploy || davish-notify -c zalo "Deploy lỗi trên $(hostname)"
tail -20 job.log | davish-notify -c discord -
davish-notify -c all "…"
```

Tin nhắn được cắt theo giới hạn của từng dịch vụ. **Dùng trên server khác…** (cho cả app hoặc từng kênh) cài script và chép các kênh đã chọn sang những server được chọn trong một bước; kênh trùng tên ở server đích được hỏi trước khi thay. **Gỡ khỏi server này…** liệt kê các file sẽ xóa, chỉ xóa những file Davish đã ghi, và nói rõ các dòng cron gọi script vẫn còn để bạn tự gỡ.

<img src="assets/screenshots/notify.jpg" alt="App Notify với kênh Telegram và Zalo Bot" width="100%">

## Git

Tìm repo trong home, `/var/www`, `/srv`, `/opt` hoặc thư mục bạn thêm, nhóm theo user hoặc org của remote (của bạn đứng đầu). Nhánh, nhánh remote và số commit chưa đẩy/chưa kéo, file thay đổi kèm diff, biểu đồ commit của mọi nhánh với merge và tag. Fetch, `pull --ff-only` (bị chặn khi repo còn thay đổi chưa commit) và đổi nhánh sau khi xác nhận đúng lệnh; `npm ci` / yarn / pnpm theo lockfile trong Terminal. Remote từ chối key thì dẫn tới tạo deploy key.

Tài khoản ở đầu sidebar cho biết server làm việc với git dưới danh nghĩa ai: người dùng SSH, tên và email git, có lưu token HTTPS không, các key trong `~/.ssh`, và tài khoản GitHub hay GitLab mà key đó đăng nhập được. Phần này chỉ đọc: mỗi host được hỏi riêng bằng `ssh -T`, chỉ tin host key họ công bố, host nào server không kết nối tới thì bỏ qua. **Clone repo…** (SSH hoặc HTTPS, thư mục, nhánh) chạy bằng một nút khi key của server được chấp nhận hoặc repo public, xong thì mở luôn repo mới; repo cần token thì gõ sẵn lệnh vào Terminal để bạn đăng nhập ở đó. Với GitHub và GitLab qua SSH, host key họ công bố được thêm vào `known_hosts` trước; chưa có key được chấp nhận thì có nút dẫn tới tạo deploy key. **git init** và **Đặt remote…** gõ sẵn lệnh vào Terminal. **Deploy…** giữ công thức cho mỗi repo trên máy bạn (pull, cài, build, khởi động lại…) và chạy từng bước trong Terminal, dừng ở bước đầu tiên bị lỗi. Davish xem repo (lockfile, script trong `package.json`, file compose, `go.mod`, `Makefile`) và tìm app đang chạy từ thư mục đó (pm2, systemd, Docker compose), rồi đưa ra các bước bật/tắt được: lấy code mới, cài thư viện, build, khởi động lại app, cộng thêm bước tùy chỉnh. Mỗi bước hiện đúng lệnh sẽ chạy, lựa chọn được nhớ cho lần sau. Bấm Deploy là chạy ngay trong Terminal; có bước cần sudo thì lệnh được gõ sẵn để bạn nhấn Enter và nhập mật khẩu. Terminal hiện từng bước xong, đang chạy hay lỗi kèm thời gian, có thông báo khi deploy xong hoặc lỗi ở bước nào, và repo liệt kê các lần deploy gần đây kèm commit và thời gian chạy.

<table><tr>
  <td><img src="assets/screenshots/git.jpg" alt="Biểu đồ commit của mọi nhánh"></td>
  <td><img src="assets/screenshots/git-changes.jpg" alt="File thay đổi và diff"></td>
</tr></table>

**Tự deploy khi push từ GitHub Actions.** Trong hộp Deploy, **Khi push…** thiết lập để GitHub Actions chạy đúng các bước đó mỗi lần push lên một nhánh: Davish tạo khóa trong bộ nhớ, hiện đúng lệnh thêm khóa vào `authorized_keys` của user deploy (giới hạn bằng `restrict`, gắn tên repository), hiện năm secret để dán vào repository một lần (private key không bao giờ ghi ra đĩa và mất khi đóng hộp thoại), và ghi `.github/workflows/deploy.yml` vào repository (hỏi trước khi thay file đã có). Workflow chỉ dùng `ssh`, kiểm host key mà Davish đã ghim, không chạy action của bên thứ ba. Bước có `sudo` được cảnh báo, vì trên Actions không ai gõ mật khẩu được. **Ngừng deploy từ Actions** liệt kê đúng các dòng `authorized_keys` Davish đã thêm cho repository và chỉ gỡ những dòng đó.

## Cổng và tunnel

Mọi cổng TCP server đang nghe, kèm process hoặc container. Tunnel một cổng về `127.0.0.1` trên máy qua chính kết nối SSH đang có, mở trong trình duyệt hoặc trỏ công cụ database vào, kể cả mở như một tên miền cho site nginx. Không mở cổng nào ra ngoài.

<img src="assets/screenshots/ports.jpg" alt="Cổng đang nghe và tunnel" width="100%">

**Lộ ra Internet** cho biết từng cổng Internet có vào được không, dựa trên nơi cổng đang nghe, luật ufw (đọc bằng `sudo -n` khi cần) và Docker (cổng publish của Docker vượt qua ufw). Mở hoặc đóng cổng bằng `ufw`, gõ sẵn vào Terminal; không bao giờ đóng cổng của phiên SSH đang dùng, đóng 80/443 thì cảnh báo về site nginx. Database và công cụ quản trị đang lộ ra (Redis, PostgreSQL, Grafana…) được liệt kê kèm một lệnh đóng tất cả.

## Trình duyệt

Gõ `localhost:3000` để xem web app đang chạy trên server, ngay trong một cửa sổ Davish: lùi, tới, tải lại, redirect và websocket (hot reload) đều ở lại server, đăng nhập vẫn chạy. Đi qua SSH bằng một proxy nghe `127.0.0.1` ở cổng ngẫu nhiên nên không đụng app nào trên máy, và trang ở origin riêng, không bao giờ chạm được Davish.

<img src="assets/screenshots/browser.jpg" alt="Web app trên server, mở ngay trong Davish" width="100%">

## Ổ đĩa

Ổ đĩa nặng ở đâu, từ một lần quét cả ổ (bằng root qua `sudo` nếu sudo không cần mật khẩu hoặc phiên đã có mật khẩu; nếu chưa thì có **Đo bằng sudo…**). Trang tổng quan chia ổ thành thư mục đo được, file đã xóa mà tiến trình còn giữ, phần chưa đo được và chỗ trống, rồi giải thích phần hụt: các thư mục user này không đọc được, kèm lệnh `sudo du` để chạy trong Terminal, và tiến trình nào giữ file đã xóa nào. Thư mục mở tại chỗ dạng cây, tầng sâu hơn được đo khi mở; tab File lớn liệt kê mọi file từ 50 MB.

Xóa thư mục hoặc file, hoặc làm rỗng file như log để chương trình đang ghi vẫn ghi tiếp, sau khi xem đúng lệnh; từ 1 GB hoặc thư mục có nội dung thì phải gõ tên. Thư mục hệ thống, cơ sở dữ liệu gói, dữ liệu của Docker và database, thư mục home đều bị từ chối; file của root được xóa hoặc làm rỗng qua `sudo` sau khi xác nhận. Đường dẫn đi qua link hay thư mục mà user khác có thể đổi thì Davish gõ sẵn lệnh vào Terminal thay vì chạy. Cleanup cần root cũng chạy qua `sudo`; cache của bạn luôn chạy bằng chính bạn. Mục Dọn dẹp kèm dung lượng lấy lại: image, container dừng, cache build, volume (đánh dấu là dữ liệu) và log container của Docker, journal, log xoay vòng, cache gói, dump lỗi, file tạm cũ, bản snap cũ, `~/.cache` và cache npm, mỗi mục hiện đúng lệnh. Thông báo ổ đầy mở thẳng đúng mount.

<p><img src="assets/screenshots/disk.jpg" alt="Tổng quan ổ đĩa: phần đo được, phần chưa đo được và lý do, file đã xóa còn mở"></p>

<table><tr>
  <td><img src="assets/screenshots/disk-tree.jpg" alt="Thư mục dạng cây, đang chọn containers của Docker"></td>
  <td><img src="assets/screenshots/disk-clean.jpg" alt="Gợi ý dọn dẹp kèm dung lượng lấy lại"></td>
</tr></table>

## An ninh

Ai đăng nhập qua SSH và ai đang dò. Phía trên là số liệu 7 ngày (lần sai, user không tồn tại, số địa chỉ, đã ban, đăng nhập thành công), biểu đồ lần sai theo giờ, địa chỉ và user bị thử nhiều nhất, đánh dấu địa chỉ fail2ban đã ban hoặc ufw đã chặn. Bên dưới là ai đang đăng nhập lúc này, mọi địa chỉ kèm tên user đã thử, đăng nhập gần đây, ufw và fail2ban. Đăng nhập sai và Đã chặn là bảng bôi đen, copy được: mỗi địa chỉ kèm số lần, user đã thử, lần thử cuối, đã chặn hay chưa, nút Chặn hoặc Bỏ chặn ngay trên dòng; tick nhiều dòng để chặn một lần. Mọi lần chặn, bỏ chặn, ban, bỏ ban đều hiện đúng lệnh trước, xác nhận là chạy qua `sudo`, hỏi mật khẩu sudo một lần mỗi phiên; những gì cần root để đọc (`lastb`, ufw, fail2ban) cũng được đọc bằng root. **Cho phép đăng nhập bằng mật khẩu** là một công tắc: tắt thì trước hết thử key đăng nhập được qua một kết nối mới, sao lưu cấu hình sshd, thêm một file đứng trước các file khác, kiểm tra bằng `sshd -t` và `sshd -T`, reload sshd rồi thử lại key, và hoàn tác nếu key không còn đăng nhập được. Không cho tắt khi một khối `Match` hoặc `AuthenticationMethods` sẽ khiến người ta bị khóa hoặc thay đổi không có tác dụng, hoặc khi chính Davish đang đăng nhập bằng mật khẩu. Hộp thoại hiện cả script trước; cùng công tắc đó bật lại.

<img src="assets/screenshots/security.jpg" alt="Lần đăng nhập sai theo giờ, địa chỉ và user bị thử nhiều nhất" width="100%">

**Tường lửa** quản lý ufw. Các rule hiện bằng đúng lệnh đã thêm chúng, kể cả khi ufw đang tắt.

- **Thêm rule…** nhận hành động (Cho phép, Chặn, Từ chối, Giới hạn), một cổng, dải hoặc danh sách cổng, giao thức và địa chỉ nguồn, rồi dựng lệnh `ufw` từ đó. Rule mới nằm sau các rule hiện có, và rule khớp đầu tiên quyết định.
- **Xóa…** gọi rule theo nội dung, không theo số thứ tự, vì số thứ tự có thể đổi giữa chừng. Hộp xác nhận nói rõ xóa rule thì điều gì thay đổi. Chưa xóa được rule `route` từ đây.
- **Bật…** trước hết kiểm tra có rule chắc chắn cho vào cổng SSH Davish đang dùng. Nếu không có, Davish dừng lại và đề nghị thêm rule đó, trừ khi mặc định ufw cho kết nối vào. Sau đó `sudo ufw enable` chạy trong Terminal, nơi ufw có thể tự hỏi lại.
- **Tắt…** hiện lệnh và tác động: mọi cổng server đang nghe đều có thể được truy cập, trừ khi có tường lửa khác đứng trước. Các rule được giữ lại.

Davish từ chối thêm rule chặn hoặc từ chối có thể cắt chính kết nối SSH của nó, và từ chối xóa rule có thể đang cho SSH vào khi không rule nào khác chắc chắn làm việc đó. Khi ấy bạn tự quyết định trong Terminal.

<img src="assets/screenshots/firewall.jpg" alt="Các rule ufw, mỗi rule có nút Xóa, cùng nút thêm rule và tắt ufw" width="100%">

## Khóa SSH

`authorized_keys` của server, đánh dấu key Davish đang đăng nhập; thêm, gỡ key có sao lưu. Tạo deploy key trên server và thử với GitHub, GitLab (kiểm tra đúng host key họ công bố). Tạo key trên máy, đưa lên server rồi chuyển sang đăng nhập bằng nó.

<img src="assets/screenshots/keys.jpg" alt="authorized_keys của server" width="100%">

**Chuyển khóa giữa các thiết bị.** Ở một khóa, **Gửi sang điện thoại** hiện mã QR để điện thoại quét; **Nhận từ điện thoại** (biểu tượng tải xuống trong Trên máy này) hiện mã để điện thoại quét và gửi khóa của nó sang đây. Thiết bị nhận hiện sáu chữ số, gõ trên thiết bị gửi trước khi có gì rời đi, và khóa đi qua davish.app được niêm phong chỉ cho thiết bị đó. Thiết bị thứ hai quét cùng mã thì việc chuyển dừng lại.

Không có mạng thì **Lưu ra file** niêm phong khóa vào một file `.davishkey` chỉ mở được bằng mã sáu từ hiện một lần trên màn hình (Argon2id và XChaCha20-Poly1305; mã không nằm trong file). Chép file qua cáp hoặc USB rồi mở bằng **Mở file khóa…** trong menu của app Khóa SSH, hoặc nút nhập khóa trên điện thoại. Gõ sai một từ được báo ngay, sai mã năm lần thì file đó bị khóa tới khi mở lại Davish. Điện thoại tự xóa bản sao của nó khi bạn đóng hộp; các bản khác hãy xóa khi khóa đã sang.

<img src="assets/screenshots/keys-file.jpg" alt="Khóa được niêm phong vào file, kèm mã sáu từ để mở" width="100%">

## Người dùng

Tài khoản Linux thật của server, những tài khoản người ta đăng nhập mỗi ngày bằng khóa riêng. **Người dùng** (trong Launchpad) liệt kê tài khoản của mọi người: nhóm, số khóa, mật khẩu đã khóa chưa, hết hạn ngày nào, và sshd có cho vào không (dòng `AllowUsers` hay `AllowGroups` không có tài khoản đó thì hiện màu đỏ). Tài khoản do Davish tạo thuộc nhóm `davish-users`.

- **Tài khoản mới**: tên, khóa công khai của người đó, ngày hết hạn nếu muốn. Mật khẩu bị khóa, nên chỉ đăng nhập được bằng khóa.
- **Quyền, mặc định là không**: thư mục được đọc hoặc đọc và ghi (bằng ACL, áp dụng cả cho thứ tạo sau), start, stop, restart hay reload các service bạn chọn, kiểm tra và reload nginx, crontab riêng, log hệ thống, Docker và sudo, hai quyền cuối được ghi rõ là ngang root. Khi lưu, Davish hiện những gì được cấp, những gì bị gỡ và đúng lệnh sẽ chạy; kiểm tra mọi thư mục, nhóm và file sudoers (`visudo`) trước thay đổi đầu tiên, chỉ ghi file riêng `/etc/sudoers.d/davish-u-<tên>`, và không bao giờ gỡ quyền quản trị của chính tài khoản Davish đang dùng.
- **Mời đăng nhập**: link, mã QR (camera điện thoại quét là mở bằng Davish) hoặc email. Người đó mở bằng Davish trên điện thoại hoặc laptop; Davish của họ tạo khóa ngay trên máy họ và chỉ gửi cho bạn phần công khai. Hai bên so dãy 12 số an toàn trước khi khóa được thêm vào tài khoản, nên link có lộ ra cũng không ai khác vào được. Lời mời dùng một lần, trong 7 ngày, không chứa gì bí mật.
- **Gỡ tài khoản** liệt kê trước những gì sẽ mất: tiến trình, crontab, quyền Davish đã cấp, thư mục home (giữ lại trừ khi bạn chọn xóa), và file ở chỗ khác vẫn được giữ.
- **Quyền của chính tài khoản bạn đăng nhập** quyết định Davish gợi ý gì: app tài khoản đó hoàn toàn không dùng được thì bị làm mờ kèm lý do, và Services chỉ bật các thao tác sudo cho phép.

<img src="assets/screenshots/users.jpg" alt="Một tài khoản và quyền của nó trong Người dùng" width="100%">

## Davish Access

Cho một người vào server vài giờ, chỉ để xem, mà không cần đưa mật khẩu hay khóa của bạn: intern cần đọc log, người làm thuê cần kiểm tra bản deploy. Các mục **Quyền truy cập** trong app **Người dùng** (trong Launchpad) thiết lập server một lần và tạo tài khoản cho người đó; mỗi lần họ muốn vào, Davish của họ xin và máy bạn ký một chứng chỉ SSH ngắn hạn, mặc định 1 giờ, tối đa 8 giờ. Hết giờ là hết đường vào. Tài khoản làm được gì do Linux và sshd quyết, không phải Davish: không sudo, không Docker, không chuyển tiếp cổng, chỉ đọc các thư mục bạn chọn, và khóa họ tự thêm vào tài khoản đều bị bỏ qua.

- **Thiết lập server** thêm một file cho sshd và vài file của root trong `/etc/ssh/davish`, có hiện trước. Davish kiểm tra đăng nhập của chính bạn trước và sau, hỏng thì hoàn tác, và server tự hoàn tác sau hai phút nếu Davish không xác nhận. Server đã tin một CA riêng thì Davish để yên.
- **Tạo tài khoản** liệt kê trước những gì mọi tài khoản trên server vốn đọc được: file trông như bí mật, thư mục home để ngỏ, `/proc` lộ dòng lệnh của người khác. Gỡ tài khoản thì liệt kê những gì bị gỡ, dừng tiến trình của nó, và giữ thư mục home nếu còn file.
- **Xin và duyệt.** Bạn gửi lời mời (mã QR hoặc đoạn chữ; lời mời cũng ghim khóa host của server bên họ). Họ xin, bạn so mã an toàn 12 chữ số rồi mới duyệt, bằng Touch ID nếu máy Mac có. Khi cả hai đăng nhập davish.app, yêu cầu và chứng chỉ đi qua tài khoản, mã hóa đầu-cuối, có thông báo khi tới; không thì dùng mã QR hoặc đoạn chữ.
- **Đã cấp** liệt kê mọi chứng chỉ bạn đã ký, có nút **Thu hồi**, cùng các lượt đăng nhập bằng chứng chỉ trong tuần. Bạn cũng gửi được cho người cùng làm một danh sách server và lệnh đã lưu dùng chung; bên họ không tự thêm hay tự chạy gì cho tới khi họ chọn.

Thiết kế và hơn 40 kịch bản tấn công ở [docs/access-spec.md](docs/access-spec.md).

![Duyệt một yêu cầu quyền truy cập, kèm mã an toàn để so](assets/screenshots/access.jpg)

## ~/.ssh/config, Ansible và ProxyJump

Nhập server từ `~/.ssh/config` một lần, kèm key và `ProxyJump`; Davish chỉ đọc file. Server sau bastion kết nối qua nó, mỗi bậc kiểm tra host key riêng, cả chuỗi tự kết nối lại. `ProxyCommand` cũng chạy được: host đi qua một lệnh (ví dụ `websocat` bắt cầu WebSocket) được nhập kèm lệnh của nó, và Davish chạy lệnh đó đúng như ssh, với các token `%h`, `%p` và `%r` như nhau. Lệnh cũng được lấy từ khối `Match host`, như Coder và Devpod viết; chỉ tiêu chí `host` được xét, nên `exec` trên cùng dòng không bao giờ chạy. Lệnh đến từ nhập được hiện trước, đúng dòng sẽ chạy, và Davish hỏi một lần (hỏi lại nếu đổi); lệnh bạn gõ trong hộp thoại thì chạy ngay.

Đã dùng Ansible? Tab **Ansible inventory** đọc inventory dạng INI (tự tìm `/etc/ansible/hosts`, `$ANSIBLE_INVENTORY` hoặc file khai báo trong `~/.ansible.cfg`, hoặc bạn tự chọn file): `ansible_host`, `ansible_user`, `ansible_port`, file key và `ProxyJump` trong `ansible_ssh_common_args`, có tính biến của group và dải như `web[01:03]`. Chọn từng host hoặc cả group một lần; group không được lưu. Mật khẩu trong inventory không bao giờ được đọc; host dùng template, Vault hay kết nối không phải SSH được liệt kê là bỏ qua, kèm lý do. Inventory YAML chưa đọc được.

![Nhập server từ Ansible inventory](assets/screenshots/import-ansible.jpg)

Đang dùng PuTTY? Khi máy này có session PuTTY (registry trên Windows, `~/.putty/sessions` trên Linux và macOS), hộp nhập có thêm tab **PuTTY** liệt kê chúng: host, user, cổng và file key, kể cả `.ppk`. Davish chỉ đọc, không bao giờ sửa cài đặt của PuTTY hay chép key. Session Telnet, serial được bỏ qua kèm lý do; thứ gì không mang theo được (proxy, chuyển tiếp cổng, file key không còn) thì ghi ngay dưới server đó. Mật khẩu proxy PuTTY có thể lưu không bao giờ được đọc.

Dùng Tabby hay Voltius? Hộp nhập còn có tab **Tabby**, đọc `config.yaml` của Tabby (tự tìm thấy, hoặc bạn chọn file cho bản Tabby portable), và tab **Voltius**, đọc file xuất từ Voltius, dạng thường hoặc đã mã hóa: Davish hỏi passphrase, giải mã trong bộ nhớ và không lưu lại. Thư mục thành nhóm, host nhảy (jump host) đi kèm. Davish chỉ đọc, không bao giờ sửa cài đặt của hai app hay chép key. Host đăng nhập bằng mật khẩu sẽ được hỏi khi kết nối, trừ khi bạn bật **Nhập cả mật khẩu** ở tab Voltius: khi đó mật khẩu trong file xuất đi thẳng vào keychain của từng server mà lần nhập thêm vào, và danh sách đánh dấu server nào nhận. Host có key nằm trong app thì thử SSH agent và các key trong `~/.ssh`. Mục Davish không dùng được được liệt kê kèm lý do trước khi lưu bất cứ thứ gì; thứ gì không mang theo được (proxy, chuyển tiếp cổng, port knocking, NetBird) thì ghi ngay dưới server đó. File cấu hình Tabby mã hóa bằng vault của Tabby, hoặc bản rất cũ, bị từ chối kèm thông báo.

Chuyển từ FinalShell sang? Tab **FinalShell** tự tìm thư mục dữ liệu ở chỗ quen thuộc (`~/Library/FinalShell` trên macOS, `~/.finalshell` trên Linux, `%LOCALAPPDATA%\finalshell` trên Windows), hoặc bạn chọn thư mục cài FinalShell. Thư mục trong FinalShell thành nhóm trong All servers. Davish không bao giờ đọc mật khẩu hay khóa mà FinalShell giữ: server dùng mật khẩu sẽ hỏi lại khi kết nối, còn server dùng khóa nằm trong FinalShell sẽ thử SSH agent và các khóa trong `~/.ssh`. Kết nối remote desktop bị bỏ qua, có ghi lý do.

## Xuất và nhập cấu hình

Đổi máy không nên là thêm lại từng server. **Tệp → Xuất cấu hình ra file mã hóa…** lưu danh sách server (tên, địa chỉ, người dùng, nhóm, thẻ, máy nhảy, đường dẫn key và lệnh proxy) cùng vài cài đặt giao diện, như giao diện sáng tối và kiểu Terminal, Editor, vào một file `.davish` khóa bằng passphrase bạn đặt (ít nhất 8 ký tự). Không cần tài khoản, không cần server trung gian: file do bạn tự chép đi, và không có passphrase thì không ai mở được. Davish không khôi phục được passphrase đã mất.

Mật khẩu, passphrase của khóa và khóa riêng không bao giờ có trong file, cả những cài đặt bảo vệ app (khóa app, hỏi sudo, cập nhật), nên một file không thể tắt chúng đi. File được mã hóa bằng Argon2id và XChaCha20-Poly1305, phần đầu file cũng được xác thực: sai passphrase hoặc file bị sửa sau khi tạo đều bị từ chối, và file từ bản Davish mới hơn thì báo rõ thay vì đoán.

![Nhập cấu hình: bản xem trước liệt kê cái gì sẽ đổi trước khi đổi](assets/screenshots/export-import.jpg)

**Nhập cấu hình từ file mã hóa…** hỏi file và passphrase, rồi liệt kê chính xác cái gì sẽ thêm, cập nhật, xóa, giữ nguyên và bỏ qua. Chưa có gì đổi cho tới khi bạn xác nhận, và nếu danh sách server của bạn đổi giữa chừng, Davish từ chối và hiện danh sách mới thay vì làm điều bạn chưa thấy.

- **Gộp** (mặc định) thêm cái còn thiếu và chỉ cập nhật server khi bản trong file chắc chắn mới hơn bản của bạn. Không xóa gì.
- **Thay thế** làm danh sách server khớp với file. Server không có trong file bị xóa khỏi máy này cùng mật khẩu và passphrase đã lưu; nút màu đỏ và danh sách ghi tên từng server sẽ bị xóa.

Những gì file mang tới được kiểm tra lại như thể bạn tự gõ: mục không phải server hợp lệ được liệt kê và bỏ qua, một mục hỏng không làm hỏng các mục khác. Lệnh proxy đến từ file không bao giờ được tin: nó nằm ở mục "Cần kiểm tra sau khi nhập", và Davish hỏi xác nhận ở lần kết nối đầu. Server dùng key cần có key ở cùng đường dẫn trên máy mới, server dùng mật khẩu thì nhập lại mật khẩu.

### Davish portable, lưu dữ liệu cạnh app

Trên Windows và Linux, Davish có thể lưu server và cài đặt cạnh file chạy thay vì trong thư mục người dùng. Tạo một thư mục tên `davish-data` đặt cạnh `Davish.exe` (hoặc file `davish`) rồi mở lại Davish: mọi thứ Davish lưu sẽ nằm ở đó, nên một Davish đặt trong thư mục chia sẻ hoặc đồng bộ sẽ hiện cùng danh sách server trên mọi máy mở nó. **Cài đặt → Giới thiệu → Thư mục dữ liệu** cho biết dữ liệu đang ở đâu và mở thư mục đó.

Mật khẩu và passphrase vẫn nằm trong kho mật khẩu của từng máy, nên lần đầu trên máy mới phải nhập lại một lần. Server đang có không tự chuyển sang: xuất cấu hình rồi nhập vào Davish portable. Tài khoản davish.app bị tắt khi chạy portable, vì các máy dùng chung thư mục sẽ dùng chung một trạng thái sync. Đừng mở Davish từ cùng một thư mục trên hai máy cùng lúc: không có khóa file qua ổ mạng, máy này có thể ghi đè những gì máy kia vừa lưu. Log vẫn nằm trên từng máy. macOS không áp dụng: hệ điều hành có thể chạy app tải về từ một bản sao ở chỗ khác, nơi không có thư mục nào nằm cạnh.

## AI agent (MCP)

Hỏi AI agent bạn đang dùng vì sao server chậm, và để nó tự xem. **Cài đặt → AI agent (MCP)** cho Claude Code, Codex, Cursor hoặc bất kỳ agent nào nói được Model Context Protocol đọc các server bạn đánh dấu, qua Davish đang mở. Davish không gọi nhà cung cấp AI nào và không cần khóa API: agent lo phần trò chuyện, Davish chỉ trả lời câu hỏi của nó.

Bật lên, đánh dấu server, rồi dán dòng lệnh hoặc đoạn cấu hình Cài đặt hiện ra vào agent (`claude mcp add davish -- …/Davish mcp` cho Claude Code, vài dòng TOML cho Codex, JSON cho Cursor và phần lớn agent khác). Agent có mười một tool chỉ đọc: danh sách server, tổng quan (tải, bộ nhớ, thời gian chạy, ổ đĩa), tiến trình nặng nhất, dung lượng ổ đĩa, container và các dòng log cuối, dịch vụ và journal, site nginx, cổng đang mở và cron.

Tính năng tắt mặc định; chỉ server bạn đánh dấu mới đọc được, chỉ khi đang kết nối và Davish không khóa. Không tool nào thay đổi server, chạy lệnh do agent tự nghĩ ra, đọc file hay đọc biến môi trường, và không gì chạy bằng sudo. Mọi lệnh tool chạy đều có trong [Nhật ký lệnh](#nhật-ký-lệnh) với tên *AI agent (MCP)*. Agent nối tới Davish qua một socket trong thư mục cấu hình của bạn, kèm token đổi mỗi lần bật tính năng, không mở cổng mạng nào. Những gì tool trả về sẽ đi tới nhà cung cấp AI mà agent dùng, và log hay dòng lệnh có thể chứa bí mật, nên chỉ đánh dấu những server bạn thấy ổn khi chia sẻ.

## Trợ lý AI

Hỏi về một server mà không rời Davish. **Trợ lý AI** (trong Launchpad) là khung chat về server đang mở: hỏi "vì sao chậm?" hay "cái gì làm đầy ổ đĩa?", Claude Code đã cài và đăng nhập trên máy bạn sẽ đọc server bằng đúng mười một công cụ chỉ đọc của [AI agent (MCP)](#ai-agent-mcp), rồi giải thích những gì nó thấy. Không cần khóa API trong Davish, cũng không phải bật MCP: mỗi cuộc trò chuyện có quyền đọc riêng cho đúng server này, hết khi cuộc trò chuyện kết thúc.

Mỗi bước hiện ngay trong câu trả lời (Đã đọc dung lượng ổ đĩa, Đã đọc journal…), bấm vào để xem nó đọc được gì; các lệnh có trong [Nhật ký lệnh](#nhật-ký-lệnh). Lệnh một dòng trong câu trả lời có nút **Chạy trong Terminal**: lệnh được gõ sẵn ở dấu nhắc của server đó, bạn tự nhấn Enter; lệnh dài hơn thì sao chép. Davish chạy Claude Code không kèm công cụ nào của chính nó (không shell, không đọc hay ghi file, không web), không dùng cài đặt, hook hay MCP server khác của bạn, trong một thư mục rỗng và không lưu gì ra đĩa, nên agent chỉ đọc được server này, qua Davish. Những gì công cụ đọc được đi tới nhà cung cấp AI mà Claude Code của bạn dùng và tính vào gói của bạn; Davish không tự gửi gì.

![Trợ lý AI trả lời vì sao server chậm, kèm các công cụ nó đã dùng](assets/screenshots/assistant.jpg)

## Spotlight & Launchpad

`⌘K` (hoặc kính lúp trên menu bar) để mở app, dịch vụ, container, thư mục, một `/đường/dẫn`, hoặc `> một lệnh` gõ sẵn vào Terminal. Launchpad (`⌘⇧A`) mở đầu bằng 5 app bạn mở gần nhất, rồi tới mọi app chia theo nhóm (tệp & terminal, giám sát, web & container, bảo mật & truy cập, phát triển, hệ thống), mỗi nhóm một tab, ô tìm kiếm tìm trên mọi nhóm; `+` ghim app vào Dock ở mọi server hoặc chỉ ở server đang mở, `−` bỏ ra cũng theo cách đó (dấu `−` viền rỗng là app chỉ ghim ở server này), và một nút đưa Dock về như lúc mới cài, ở mọi server hoặc chỉ server này. Menu chuột phải của Dock có cùng các lựa chọn, và thứ tự Dock giống nhau ở mọi server.

<table><tr>
  <td><img src="assets/screenshots/spotlight.jpg" alt="Spotlight"></td>
  <td><img src="assets/screenshots/launchpad.jpg" alt="Launchpad"></td>
</tr></table>

## Menu bar và trợ giúp

Menu bar thật (Tệp, Xem, Đi tới, Cửa sổ, Trợ giúp và lệnh của app đang mở), mọi phím tắt trong `⌘/`, nút `?` trên mỗi app giải thích app làm gì và chạy lệnh nào trên server, hướng dẫn nhanh lần đầu và chế độ xem thử với dữ liệu mẫu.

Menu bar còn hiện CPU, RAM, ổ đĩa và mạng của server đang dùng dưới dạng vòng nhỏ (rê chuột vào để xem 15 phút gần nhất). Khi chưa có server nào kết nối, đó là số liệu của chính máy này, có nhãn **Máy này**, và trước khi có server đầu tiên, desktop hiện widget Monitor của máy này cạnh trang chào. Davish chỉ đọc bộ đếm hệ điều hành vốn có; không chạy lệnh nào, không gửi gì đi đâu. **Cài đặt → Chung → Khi mở Davish** chọn cái gì hiện lúc khởi động: **Tất cả server**, **server cuối** (mở và kết nối như Davish vẫn làm) hoặc **không gì** (mở workspace của server cuối mà không kết nối, cho server sau VPN hoặc đang chạy thật). Bản cài mới mở Tất cả server; nếu bạn đã có server thì giữ server cuối.

<table><tr>
  <td><img src="assets/screenshots/menu.jpg" alt="Menu Đi tới với phím tắt"></td>
  <td><img src="assets/screenshots/help.jpg" alt="Trợ giúp của một app"></td>
</tr></table>

## Khóa app

Touch ID hoặc mật khẩu riêng che mọi thứ khi bạn rời máy. Đặt ở **Cài đặt → Tài khoản**, cùng họ tên và ảnh đại diện: chỉ lưu trên máy này, hiện ở màn hình khóa và màn hình ngủ. Đã bật khóa thì thức dậy từ màn hình ngủ sẽ hỏi mật khẩu. Quên mật khẩu thì đặt lại, nhưng Davish xóa mật khẩu server đã lưu trước, nên đặt lại không mở được đường vào server. Cửa sổ mở, đóng, thu nhỏ về Dock bằng hiệu ứng Genie.

<table><tr>
  <td><img src="assets/screenshots/lock.jpg" alt="Màn khóa"></td>
  <td><img src="assets/screenshots/genie.jpg" alt="Hiệu ứng Genie"></td>
</tr></table>

## Cập nhật

Davish tìm bản mới trên GitHub lúc mở và mỗi 6 giờ (tắt được trong Cài đặt, vẫn kiểm tra tay được từ menu). Có bản mới thì hiện những gì thay đổi, kèm **Cập nhật**, **Để sau** và **Bỏ qua bản này**. Cập nhật tải đúng bản cho máy bạn, đối chiếu với danh sách checksum được ký bằng khóa phát hành của Davish, thay bản đang chạy rồi khởi động lại. Không phải gỡ hay cài lại; bản cũ được giữ tới lần mở sau phòng khi bản mới không chạy. Chuột phải icon trên Dock để mở, giữ trên Dock hoặc đóng, như macOS.

## Trên điện thoại (Android và iPhone, bản xem trước)

Vẫn là Davish, chạy trên điện thoại Android từ file APK đính kèm mỗi bản phát hành, hoặc trên iPhone khi build từ mã nguồn (xem phần cài đặt trong README): mã Go và các app là của bản desktop, được sắp xếp lại cho màn hình nhỏ chứ không thu nhỏ. Mỗi server có một màn hình chính kính mờ với widget trực tiếp (CPU, dịch vụ, ổ đĩa, Docker), lưới app và Dock bốn app: Terminal, Services, Docker và Logs. Chạm tay nắm ở mép để mở danh sách server. App mở toàn màn hình; nút Back của Android đóng thứ đang mở rồi về màn hình chính. Các danh sách như Services và SSH keys hiện bộ lọc thành hàng chip, chạm một dòng thì phần chi tiết trượt lên trên. Terminal có hàng phím phụ trên bàn phím (Esc, Ctrl, Tab, mũi tên, `|`, `~`), và hộp xác nhận vẫn hiện đúng lệnh sẽ chạy. Mật khẩu đã lưu được mã hóa bằng khóa trong Android Keystore; khóa app mở bằng vân tay và tự khóa khi nằm nền quá lâu. Có thể nhập khóa riêng từ file trên điện thoại, hoặc tạo ngay trên máy, rồi chép lên server trong **SSH keys**. Davish tự kết nối lại khi quay về từ nền.

Những gì khác app làm được trên điện thoại:

- **Tab Terminal trong tmux** khi server có tmux, nên rớt mạng thì việc đang chạy vẫn còn và tab vào lại được. Hàng phím phụ có Alt, chạm đúp để khóa Ctrl hoặc Alt, tự sắp xếp trong Settings, dán từ clipboard của điện thoại, tăng giảm cỡ chữ, và mở được các lệnh đã lưu. Văn bản chia sẻ từ app khác vào sẵn dấu nhắc, chỉ gõ chứ không chạy.
- **Files**: tải lên file chọn trên điện thoại, hoặc file chia sẻ sang Davish từ app khác, vào thư mục bạn chọn (trên iPhone, bảng chia sẻ giữ file tới khi bạn mở Davish); file tải về đi qua bảng chia sẻ, file văn bản nhỏ mở kèm nút Lưu.
- **Trang web của server** mở trong app Browser của Davish qua SSH: gõ `localhost:<cổng>` như khi đang ở trên server, hoặc bấm **Mở trong trình duyệt** ở một tunnel trong Ports. HTTP không mã hóa chỉ được phép tới địa chỉ nội bộ của chính điện thoại.
- **Cảnh báo khi chạy nền** thành thông báo của điện thoại; chạm vào thì mở đúng server và thứ cảnh báo nói tới, như log của dịch vụ lỗi. Banner trên màn hình vuốt lên là đóng. Trên Android Davish tiếp tục theo dõi kèm một thông báo thường trực, tắt được trong Settings → Alerts; khi bật khóa app thì không ghi tên server.
- **Widget**: trạng thái server lần cuối trên màn hình chính, dạng danh sách hoặc mỗi widget một server, và cả trên màn hình khóa iPhone. Icon app có phím tắt mở Terminal. Khi bật khóa app thì widget không hiện gì.
- **Mất mạng**: màn hình chính hiện số liệu lần cuối của từng server kèm thời điểm, và Davish tự kết nối lại khi có mạng.
- **Từ máy tính**: All servers → **Gửi sang điện thoại** hiện mã QR để điện thoại quét và thêm đúng các server đó. Trong mã không có mật khẩu, khóa hay passphrase.
- **Wake-on-LAN**, **chia sẻ trạng thái server thành ảnh** (không có host hay địa chỉ), **đồng bộ** với tài khoản davish.app, và hỏi vân tay hoặc Face ID trước hành động phá hủy nếu bạn bật.
- **Máy tính bảng và bàn phím rời**: danh sách và chi tiết nằm cạnh nhau trên máy tính bảng hoặc khi xoay ngang, phím tắt của các app từ bàn phím rời (⌘/Ctrl+1…9 chọn server, ⌘/Ctrl+M về màn hình chính), và chia đôi màn hình.
- **Dock của bạn**: chọn bốn app trong Settings → Appearance; app bỏ khỏi Dock nằm ở lưới app.
- **Mascot trên thanh đầu**: CPU, RAM và Disk hiện mascot như menu bar desktop, biểu cảm đổi theo mức tải; chọn mascot, hoặc tắt để hiện số, trong Cài đặt → Thanh menu.
- **Thêm app cho lúc trực ca**: Security (đăng nhập lỗi, phiên đang mở, luật ufw, gỡ chặn fail2ban), Web server (kiểm tra và reload, bật tắt site), Database (danh sách rồi từng bảng) và Nhật ký lệnh.
- **Siri** trên iPhone trả lời "Trạng thái server trong Davish" bằng trạng thái app thấy lần cuối. Chỉ đọc, không chạy gì trên server.

<table><tr>
  <td><img src="assets/screenshots/phone-home.jpg" alt="Màn hình chính của một server trên điện thoại, có widget và Dock"></td>
  <td><img src="assets/screenshots/en/phone-terminal.jpg" alt="The Terminal on a phone with its row of extra keys"></td>
  <td><img src="assets/screenshots/en/phone-services.jpg" alt="A failed service's detail on a phone"></td>
  <td><img src="assets/screenshots/en/phone-keys.jpg" alt="A key imported on the phone, ready to copy to the server"></td>
</tr></table>

## Sáng và tối

Davish có giao diện sáng và tối. Mặc định theo máy và tự đổi khi hệ điều hành đổi; muốn giữ một kiểu thì chọn Sáng hoặc Tối trong Cài đặt → Giao diện → Chế độ. Terminal và Logs vẫn tối như cũ, màu hình nền đã chọn được giữ và dịu đi cho nền tối. Cài đặt → Giao diện còn cho dùng một **ảnh** từ máy bạn làm hình nền (PNG, JPEG hoặc WebP, thu nhỏ và giữ trên máy này, không tải lên đâu) kèm mức làm tối để icon vẫn dễ đọc; mức hiệu năng Light ẩn ảnh, và khi chưa chọn ảnh thì không đổi gì.

Cài đặt → Hiệu năng chọn mức Davish dành cho hiệu ứng của chính nó: **Đẹp** (kính mờ), **Cân bằng** (bỏ độ mờ), **Nhẹ** (nền đặc, bóng ngắn, hình nền phẳng, không chuyển động), hoặc **Tự động**: giữ giao diện đầy đủ và gợi ý Nhẹ khi máy vẽ chậm. **Nâng cao** chỉnh từng hiệu ứng riêng. Đóng góp bởi @tian2992. **Kéo cửa sổ** chọn cách cửa sổ đi theo chuột: **Trực tiếp** (cả cửa sổ), **Đơn giản** (cũng vậy, nhưng tắt kính cho tới khi thả) hoặc **Viền** (chỉ một đường viền di chuyển, thả ra thì cửa sổ mới nhảy tới đó), cho máy kéo thấy chậm. Viền mặc định có nền mờ bên trong; **Tô nền viền** tắt nền đó để kéo nhẹ nhất.

Dock mặc định nằm dưới; Cài đặt → Dock cho chuyển sang cạnh trái, phải hoặc trên (cửa sổ chừa chỗ cho Dock, thu nhỏ cửa sổ thì nó co vào icon của mình) và bỏ lớp kính để chỉ còn các icon trên hình nền.

<img src="assets/screenshots/dark.jpg" alt="Davish ở giao diện tối">

<table><tr>
  <td><img src="assets/screenshots/dark-settings.jpg" alt="Cài đặt với lựa chọn chế độ"></td>
  <td><img src="assets/screenshots/dark-git.jpg" alt="Git ở giao diện tối"></td>
</tr><tr>
  <td><img src="assets/screenshots/dark-docker.jpg" alt="Docker ở giao diện tối"></td>
  <td><img src="assets/screenshots/dark-spotlight.jpg" alt="Spotlight ở giao diện tối"></td>
</tr></table>

## Ngôn ngữ

Toàn bộ giao diện có tiếng Việt, tiếng Anh, tiếng Trung giản thể, tiếng Tây Ban Nha (Tây Ban Nha), tiếng Đức, tiếng Hàn, tiếng Pháp và tiếng Nga: menu, hộp thoại, trợ giúp, thông báo lỗi, ngày tháng và số. Lần đầu Davish theo ngôn ngữ của máy; sau đó chọn trong Cài đặt → Chung → Ngôn ngữ. Davish khởi động lại để đổi, server tự kết nối lại.
