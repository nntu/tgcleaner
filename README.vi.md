# TG Cleaner

> **Ngôn ngữ / Language:** [English](README.md) | Tiếng Việt

**TG Cleaner** là ứng dụng desktop chạy cục bộ trên máy cá nhân, xây dựng bằng **Go + Wails v3 + Svelte 5 + gotd/td** (không có backend bên ngoài).

## Mục đích dự án

Sau một thời gian sử dụng Telegram, tài khoản cá nhân thường tích tụ nhiều hội thoại riêng tư "rác" và spam như: tài khoản đã bị xoá (`Deleted Account`), tài khoản lừa đảo/giả mạo (`Scam`/`Fake`), và tin nhắn rác không mong muốn (cờ bạc, tài xỉu, nạp tiền nhận thưởng, việc nhẹ lương cao, airdrop...). **TG Cleaner** giúp bạn quét, phân loại, xem trước, bảo vệ (whitelist) và xoá sạch các hội thoại rác này ở phía tài khoản của bạn một cách an toàn — tuyệt đối không đụng tới group, channel, bot, danh bạ, chat đã ghim hay tài khoản đã bảo vệ.

## Tính năng chính

- **Đăng nhập linh hoạt**:
  - **Mã QR (Khuyên dùng)**: Quét trực tiếp bằng ứng dụng Telegram trên điện thoại (*Settings → Devices → Link Desktop Device*), hỗ trợ mật khẩu 2FA.
  - **Số điện thoại + OTP**: Phương án dự phòng.
  - **Tự động kết nối lại**: Tự khôi phục phiên nếu đã có `session.json` và thông tin API.
- **Quét & Phân loại ưu tiên**:
  - **Quét chat**: Quét cả hộp thư chính và thư mục lưu trữ (`Archived`), chỉ lấy chat riêng tư (`PeerUser`) và sắp xếp theo thứ tự ưu tiên: `Đã xoá` → `Lừa đảo/Giả mạo` → `Cần xem xét` → `Bình thường` → `Đã bảo vệ`.
  - **Xem trước 10 tin nhắn gần nhất**: Bấm vào bất kỳ tài khoản nào để xem 10 tin gần nhất (chỉ giữ trên RAM, không ghi file) và tự gắn cờ nghi ngờ nếu chứa từ khoá cờ bạc/nạp tiền.
  - **Lọc 10 tin gần nhất hàng loạt**: Quét các chat người lạ còn lại với nhịp nghỉ chống rate-limit.
  - **Tuỳ chỉnh từ khoá**: Thêm, xoá hoặc khôi phục danh sách từ khoá nghi ngờ ngay trên giao diện (`keywords.json`).
- **Xoá an toàn & Tôn trọng giới hạn Telegram**:
  - Checkbox **Check all** ở đầu bảng hoặc nút **Chọn mục gợi ý**.
  - **Bảo vệ**: Thêm ID vào whitelist riêng của từng tài khoản (`whitelist_<accountID>.json`).
  - **Xoá mục đã chọn**: Bắt buộc gõ `DELETE` để xác nhận, kiểm tra lại điều kiện trên server ngay trước khi xoá, tuỳ chọn chặn tài khoản trước khi xoá, và chỉ xoá lịch sử phía bạn (`Revoke: false`).
  - Tự động chờ theo `FLOOD_WAIT` của Telegram (có thể huỷ giữa chừng bằng **Huỷ tác vụ**), giãn cách nhịp xoá và ghi log kiểm toán `audit.jsonl` (`started` / `deleted` / `failed`).
- **Giao diện song ngữ & Hỗ trợ gỡ lỗi**:
  - Chuyển đổi nhanh **Tiếng Việt / English (`VI` / `EN`)** trong 1 màn hình gọn nhẹ.
  - Tích hợp sẵn trang **Hướng dẫn lấy API ID & Hash**, **Nhật ký lỗi (`errors.log`)** (chỉ ghi thời gian, tên tác vụ và lỗi — không ghi OTP, 2FA, session hay nội dung tin nhắn) để sao chép gửi dev, và trang **Thông tin tác giả**.

## Hướng dẫn build từ mã nguồn

Cài đặt Go 1.26+, Node 22+, và công cụ Wails của hệ điều hành (Xcode Command Line Tools trên macOS; WebView2 và bộ biên dịch trên Windows).

### Script build nhanh
- **macOS / Linux** (build `tgcleaner`, đóng gói `TG Cleaner.app` kèm `AppIcon.icns`, và ký `codesign`):
  ```sh
  ./build.sh
  ```
- **Windows (PowerShell)** (nhúng `appicon.ico` + thông tin phiên bản qua `go-winres`, build `tgcleaner.exe`, và hỗ trợ ký Authenticode):
  ```powershell
  .\build.ps1
  ```

### Tuỳ chọn nhúng sẵn API ID / API Hash lúc build
Mặc định, người dùng tự nhập `API ID` và `API Hash` lấy tại https://my.telegram.org (ứng dụng tự lưu cho các lần sau). Nếu muốn nhúng sẵn cặp key của app lúc build:
1. Copy `.env.example` thành `.env` (đã nằm trong `.gitignore`) và điền `TG_API_ID`, `TG_API_HASH` — `build.sh` và `build.ps1` sẽ tự động nạp `.env`, **hoặc**
2. Truyền trực tiếp qua biến môi trường:
   ```sh
   TG_API_ID=123456 TG_API_HASH=0123456789abcdef0123456789abcdef ./build.sh
   ```

### Chạy unit test
```sh
go test -v ./...
```

## Lưu trữ cục bộ & Bảo mật

Thư mục cấu hình `TGCleaner` (`os.UserConfigDir()/TGCleaner`) lưu:
- `session.json` — phiên đăng nhập Telegram (dạng plaintext ở bản MVP; chỉ dùng trên máy cá nhân tin cậy).
- `config.json` — `api_id` và `api_hash` đã lưu (quyền `0600`).
- `whitelist_<accountID>.json` — danh sách ID được bảo vệ riêng cho từng tài khoản.
- `keywords.json` — danh sách từ khoá nghi ngờ tuỳ chỉnh.
- `audit.jsonl` — nhật ký các thao tác xoá (`id`, `status`, `error`, `time`).
- `errors.log` — nhật ký lỗi an toàn phục vụ kiểm tra sự cố.

Để đổi tài khoản: bấm **Ngắt kết nối**, thoát app, thu hồi phiên trong Telegram *Devices* nếu cần, rồi xoá `session.json`.

## Tác giả

- **Họ tên**: Nguyễn Ngọc Tú
- **Email**: ngoctuct@gmail.com
- **GitHub**: https://github.com/nntu

## Miễn trừ trách nhiệm & Quyền riêng tư

- **100% Cục bộ**: TG Cleaner chạy hoàn toàn trên máy của bạn và chỉ kết nối trực tiếp tới máy chủ chính thức của Telegram. Phần mềm **không bao giờ** gửi danh bạ, danh sách chat, nội dung tin nhắn hay thông tin đăng nhập về bất kỳ server riêng nào.
- **Đọc tin nhắn tạm thời**: Khi bạn xác nhận quét 10 tin nhắn gần nhất (ở mục Xem trước hoặc Lọc 10 tin gần nhất), nội dung chỉ được kiểm tra tạm trên RAM để nhận diện spam/từ khoá nghi ngờ và **hoàn toàn không lưu trữ** xuống ổ đĩa hay file log.
- **Xoá không thể hoàn tác**: Thao tác xoá lịch sử chat không thể khôi phục. Hãy kiểm tra kỹ trước khi gõ `DELETE`; tác giả không chịu trách nhiệm nếu bạn chọn xoá nhầm.

## Giấy phép

Phát hành theo giấy phép [MIT License](LICENSE).
