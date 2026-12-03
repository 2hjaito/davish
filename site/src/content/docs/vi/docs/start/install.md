---
title: Cài đặt
description: Cài Davish trên macOS, Windows hoặc Linux.
sidebar:
  order: 1
---

Bản build sẵn cho macOS (universal), Windows và Linux nằm trong từng [release](https://github.com/2hjaito/davish/releases), hoặc dùng các nút ở [trang chủ](/vi/#download). Davish miễn phí và mã nguồn mở (GPL-3.0).

## Trình quản lý gói

```sh
brew install --cask daeviz/davish/davish      # macOS
scoop bucket add davish https://github.com/daeviz/scoop-davish
scoop install davish                          # Windows
sudo apt install ./Davish-…-linux-amd64.deb   # Debian, Ubuntu: tải file .deb trước
```

Homebrew 7 từ chối cask của tap bên thứ ba nếu bạn mới chỉ chạy `brew tap`. Lệnh một dòng ở trên tự tin cậy nó khi cài; nếu đã chạy `brew tap daeviz/davish` trước thì chạy thêm `brew trust daeviz/davish`. Tap và bucket được cập nhật theo từng bản phát hành. Homebrew cũng gỡ chặn của macOS cho app chưa ký. File `.deb` do apt quản lý nên bản sau hãy cài theo cùng cách.

## macOS

macOS 12 trở lên, Apple silicon hoặc Intel. Mở `Davish-…-macos-universal.pkg` để cài vào Applications.

Davish chưa được ký số nên macOS sẽ chặn lần đầu:

1. Bấm **Done**.
2. Mở **Cài đặt hệ thống → Quyền riêng tư & Bảo mật**.
3. Bấm **Vẫn mở** ở dòng nhắc tới Davish (làm lại cho `Davish.app` nếu bị chặn).

Hoặc chạy `xattr -dr com.apple.quarantine` trên file đã tải.

## Windows

Windows 10 trở lên, 64-bit. Chạy `Davish-…-windows-amd64-setup.exe`, hoặc `Davish-…-windows-arm64-setup.exe` trên máy ARM (Snapdragon); bộ cài đặt Davish cho riêng bạn vào `%LOCALAPPDATA%\Programs\Davish`, không cần quyền admin, nhờ vậy app tự cập nhật được, và tự cài WebView2 runtime nếu máy chưa có. SmartScreen có thể cảnh báo nhà phát hành không xác định: chọn **More info → Run anyway**.

File `.zip` là bản portable: giải nén rồi chạy `Davish.exe`, không cần cài.

## Linux

x86-64, có GTK 3 và WebKitGTK 4.1 (trên Debian và Ubuntu: `libgtk-3-0` và `libwebkit2gtk-4.1-0`). Giải nén `Davish-…-linux-amd64.tar.gz` rồi chạy `Davish`.

Gói cũng có `davish.png` và `install-desktop.sh`. Chạy `./install-desktop.sh` một lần để thêm Davish vào menu ứng dụng cùng icon. Việc này cần thiết trên Wayland (KDE, GNOME), nơi icon của cửa sổ lấy từ một mục desktop chứ không phải từ chính chương trình: không có nó thì cửa sổ và thanh tác vụ không hiện icon. Sau đó hãy mở Davish từ menu. Script chỉ ghi một file, `~/.local/share/applications/Davish.desktop`, trỏ tới thư mục nơi bạn chạy nó (chạy lại nếu bạn dời thư mục), và `./install-desktop.sh --remove` gỡ nó đi. Không cần root.

## Cập nhật

Davish tự kiểm tra bản mới. Có bản mới thì hiện thay đổi kèm **Cập nhật**, **Để sau** và **Bỏ qua bản này**; Davish tự tải, kiểm chữ ký rồi khởi động lại vào bản mới. Xem [Cập nhật](/vi/docs/the-desktop/updates/).
