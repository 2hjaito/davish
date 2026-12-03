---
title: "Ollama"
description: "Các model Ollama trên server, mở từ Launchpad hoặc Spotlight."
sidebar:
  order: 6.5
---

Các model Ollama trên server, mở từ Launchpad hoặc Spotlight. **Tìm** dò (chỉ đọc) container của image `ollama`, ở cổng host publish cổng của Ollama (container chạy với `-p 11435:11434` được tìm thấy ở 11435), và tiến trình `ollama` chạy ngay trên server, với cổng lấy từ `OLLAMA_HOST` của nó. Instance khác thì thêm theo cổng, và theo địa chỉ khi nó chạy trên một máy khác trong mạng của server: Davish hỏi phiên bản của nó trước rồi mới nhớ cho server đó. Khi Docker cần sudo, Tìm báo điều đó và dò container sau khi bạn nhập mật khẩu sudo.

Mỗi instance liệt kê model kèm dung lượng, số tham số, lượng tử hoá, lần sửa gần nhất và model nào đang nằm trong bộ nhớ. **Tải model…** nhận tên trên ollama.com/library và hiện tiến độ; việc tải chạy trên server và vẫn tiếp tục khi bạn đóng cửa sổ. **Cập nhật** tải lại một model và **Xoá** gỡ một model, đều sau khi hiện request chính xác. **Playground** chat với một model, câu trả lời hiện dần, phần suy nghĩ của model suy luận được thu gọn, kèm số token mỗi giây; không có gì được lưu.

Davish gọi API của Ollama qua kết nối SSH của bạn, bằng một kênh tới cổng như server thấy: không cài gì lên server và không có gì lắng nghe trên máy của bạn. SSH của server phải cho chuyển tiếp cổng (`AllowTcpForwarding`, mặc định bật). Tải và xoá được ghi vào nhật ký lệnh dưới dạng lệnh `curl` làm điều tương tự từ server.
