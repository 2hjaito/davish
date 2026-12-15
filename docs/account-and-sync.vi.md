# Dùng local, tài khoản davish.app và đồng bộ

Davish chạy đầy đủ mà không cần tài khoản. Tài khoản và đồng bộ là tùy chọn, đang ở giai đoạn beta, và tắt trừ khi bạn bật. Trang này nói rõ trong từng trường hợp thì những gì rời khỏi máy bạn, và server davish.app làm được gì, không làm được gì với chúng.

[English](account-and-sync.md)

## Không có tài khoản (chỉ chạy local)

Mọi thứ nằm trên máy bạn. Davish chỉ nói chuyện với:

- **Server của chính bạn**, qua SSH và SFTP, từ máy này. Không cài gì lên server.
- **GitHub, để kiểm tra bản mới** (`api.github.com`, và máy chủ tải của GitHub khi bạn cài bản mới). Tắt ở Cài đặt → Về Davish → **Tự kiểm tra bản mới**. Trước khi cài, Davish kiểm tra file tải về với danh sách checksum được ký bằng khóa của dự án.
- **github.com, để lấy ảnh đại diện**, chỉ khi bạn thêm tài khoản GitHub trong app Git.

Chỉ vậy thôi: không telemetry, không thống kê, không gì gửi tới davish.app. Thông tin server nằm trong thư mục dữ liệu; mật khẩu, passphrase và bí mật của khóa app nằm trong keychain của hệ thống.

## Có tài khoản và đồng bộ (beta)

Đăng nhập davish.app và bật đồng bộ thì server, cài đặt và lệnh đã lưu sẽ giống nhau trên các máy của bạn. Khi đó Davish nói chuyện thêm với **`api.davish.app`**, và chỉ để gửi, nhận những gì đồng bộ cần.

### Những gì được đồng bộ

- **Server:** tên, host, cổng, user, cách đăng nhập, đường dẫn file khóa (không phải chính khóa), màu, tag, nhóm, jump host, proxy command.
- **Cài đặt** thuộc một danh sách cố định gồm những cài đặt hợp lý trên máy khác.
- **Lệnh đã lưu.**

Không bao giờ đồng bộ: mật khẩu, passphrase, khóa SSH riêng, khóa app, mọi thứ trong keychain, file trên server của bạn, lịch sử terminal, log.

### Mã hóa đầu cuối

Mọi thứ đồng bộ đều được mã hóa **trên máy bạn**, trước khi rời đi, bằng khóa mà server không bao giờ có:

- **Passphrase** của bạn (không phải mật khẩu davish.app) cùng một **Secret Key** tạo trên máy bạn mở được khóa của tài khoản. **Recovery key** cũng mở được. Cả hai khóa nằm trong **Emergency Kit**, chỉ hiện một lần khi bạn bật đồng bộ.
- Mỗi bản ghi được niêm phong bằng XChaCha20-Poly1305 và gắn với tài khoản, id, phiên bản và epoch của khóa, nên server không thể đưa bản ghi này vào chỗ bản ghi khác, hay sửa nó, mà app không phát hiện và từ chối.
- Davish không bao giờ gửi passphrase, Secret Key hay recovery key đi đâu cả.

### Server thấy được gì

Server lưu các bản ghi đã mã hóa mà nó không đọc được. Nó có thấy: địa chỉ e-mail của bạn, tên, hệ điều hành và phiên bản Davish của các máy đang đăng nhập cùng lần cuối chúng hoạt động, số bản ghi, kích thước đã được đệm của chúng, và lúc chúng thay đổi. Nó không thấy tên server, host, user, lệnh hay cài đặt.

### Nếu server bị tấn công hay hoạt động sai

Giả sử điều tệ nhất: có người kiểm soát davish.app. Khi đó:

- **Họ không đọc được dữ liệu của bạn.** Họ chỉ có bản mã, không có khóa để mở.
- **Họ không cài được khóa của riêng họ vào.** Mỗi máy nhớ dấu vân tay khóa của tài khoản và từ chối khóa khác; khóa mới chỉ được nhận khi có bằng chứng làm bằng khóa cũ (khi chính bạn đổi khóa). Có gì không khớp thì đồng bộ dừng với trạng thái đỏ và không ghi gì.
- **Họ không sửa được những gì gửi tới.** Bản ghi không mở được, hoặc không khớp id của nó, sẽ bị từ chối. Server đến qua đồng bộ có proxy command ở trạng thái chưa xác nhận: nó không chạy cho tới khi bạn xem và đồng ý.
- **Họ không xóa sạch được máy bạn.** Những gì trên máy bạn vẫn ở đó. Lệnh xóa gửi tới cho nhiều hơn vài mục sẽ bị giữ lại chờ bạn quyết, mục bị xóa có thể lấy lại bằng Hoàn tác, và bản bị đồng bộ thay thế được giữ trong lịch sử ở máy.
- **Họ làm được gì:** dừng đồng bộ, hoặc xóa bản mã hóa họ đang giữ. Các máy của bạn vẫn giữ dữ liệu; bạn có thể đăng xuất và tiếp tục dùng local.

### Khóa của bạn, trách nhiệm của bạn

Vì không ai khác giữ khóa, nên không ai khôi phục được khóa giúp bạn:

- Quên passphrase hay mất Secret Key? Dùng **recovery key**: bạn đặt passphrase mới và nhận Secret Key mới.
- Mất một máy? Vào Cài đặt → Tài khoản, đăng xuất máy đó và **đổi khóa của tài khoản**: máy đó không đọc được những gì đồng bộ sau đó nữa. Nó vẫn giữ những gì đã tải về trước đó.
- Mất cả passphrase **lẫn** recovery key? Không ai mở được dữ liệu đã đồng bộ, kể cả davish.app. Những gì trên các máy của bạn không bị ảnh hưởng.

### Tắt đi

Cài đặt → Bảo mật có thể tắt mọi tính năng tài khoản. Đăng xuất vẫn giữ mọi thứ trên máy này. Chi tiết thiết kế nằm trong [sync-spec.md](sync-spec.md) (tiếng Anh).
