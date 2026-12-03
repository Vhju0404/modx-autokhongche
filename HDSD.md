# HƯỚNG DẪN SỬ DỤNG — MOD X · H TEAM AUTO KHỐNG CHẾ

## 1. Cài đặt nhanh
1. Tải file `ModX_HTeam_AutoKhongChe_Public.zip` từ **https://antibug.online** hoặc mục **Releases** trên GitHub.
2. Chuột phải vào file `.zip` → chọn **Extract All (Giải nén toàn bộ)** ra thư mục riêng (ví dụ `C:\ModX_AutoKhongChe\`). **Không mở chạy trực tiếp bên trong WinRAR.**
3. Chạy **`ModX_HTeam_AutoKhongChe.exe`** — giao diện Bàn Combat ngang tự mở tại `http://127.0.0.1:20295`.

## 2. Thêm tài khoản & Mở game
- **Thêm lẻ:** Bấm `+ Thêm Acc`, nhập Tài khoản, Mật khẩu, chọn Máy chủ (có sẵn đủ 22 server NRO) và Proxy nếu cần.
- **Nhập hàng loạt:** Bấm `Nhập nhanh`, dán mỗi dòng 1 acc theo dạng `taikhoan|matkhau|so_sv|proxy` (ví dụ `0202010604|123456|7`).
- Tích chọn các acc muốn chạy rồi bấm **`▶ Mở Game`** (hoặc bấm nút `▶` ngay trên từng dòng).
- **Double-click** vào bất kỳ dòng acc nào để đưa ngay cửa sổ game của acc đó lên trên cùng.

## 3. Gán Map · Khu · Auto Goback · Chế độ Combat
Trên thanh **GÁN NHANH** phía trên bảng acc:
1. Chọn **Map** (đủ 165 map NRO, nhóm Map NRD & Boss ghim sẵn lên đầu) và nhập **Khu (`-1..200`)** (`-1` là tự do không ép khu).
2. Tích tùy chọn:
   - **Goback:** Tự quay lại đúng Map & Khu khi chết, về làng hay rớt mạng kết nối lại.
   - **Đánh thường:** Bồi thêm skill sát thương thường khi mục tiêu đã dính CC hoặc chiêu khống chế đang hồi.
   - **Bám đuổi:** Tự DCTT bám theo `CharID` ưu tiên đầu tiên trong danh sách ghim.
3. Bấm **`Áp dụng (Sync ngay)`** — cấu hình được đẩy tức thì xuống các tab game đang mở.

## 4. Radar Quét Khu & Ghim mục tiêu 1-Click
- Click vào 1 dòng acc bên trái → Cột phải hiển thị **Radar Khu Trực Tiếp** của acc đó.
- Bấm **`📡 Quét (F5)`** (hoặc nhấn phím **`F5`** trên bàn phím) để quét lại người chơi trong khu.
- Ngay trên từng người trong Radar có 3 nút bấm 1 chạm:
  - **`Acc`**: Ghim riêng cho acc đang chọn.
  - **`All`**: Ghim dùng chung cho **TẤT CẢ** acc đang chạy.
  - **`Bang`**: Ghim cả **ClanID** của người đó cho tất cả acc.
- Hoặc gõ thẳng vào **ô nhập nhanh 1 dòng** bên dưới (chọn `CharID / Tên NV / ClanID`) rồi bấm `Enter` / `+ Acc này` / `+ Tất cả`.
- Bấm dấu `×` trên chip mục tiêu bất kỳ để gỡ ngay lập tức.

## 5. Toàn quyền thao tác tay trong tab game
- Bạn có toàn quyền bấm phím tắt, di chuyển hoặc chuyển map trong cửa sổ game.
- Khi bạn bấm phím tắt hoặc di chuyển tay, Auto tự tạm nhường (`3 giây`, chỉnh được trong tab Cài đặt).
- Khi bạn chủ động chuyển sang map khác bằng tay, Auto chuyển sang **`Nhường tay (đổi map)`** và **không tự Goback kéo ngược về map cũ** cho đến khi bạn bấm **`🔄 Tiếp tục`** (hoặc gán lại Map/Khu mới).

## 6. Hỗ trợ & Báo lỗi
- Cổng tải & trạng thái 21 Server NRO: **https://antibug.online**
- Mã nguồn mở GitHub: **https://github.com/Vhju0404/modx-autokhongche**
