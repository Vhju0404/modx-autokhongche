<p align="center">
  <img src="build/promo_banner.png" alt="MOD X · H TEAM — Auto Khống Chế (NRO Chính)" width="100%" />
</p>

# MOD X · H TEAM — Auto Khống Chế (Gối Đầu CC + Đánh Thường + Goback)

Công cụ quản lý đa tài khoản & tự động **Khống Chế + Đánh mục tiêu + Auto Goback** với **Bàn Combat ngang 1 màn hình** (không phải chuyển tab khi đang đánh nhau) cho **Ngọc Rồng Online (Teamobi)**, phát triển miễn phí & công khai **100% mã nguồn (Go + Unity Mono C#)** bởi **MOD X · H TEAM**.

> 🔓 **100% FULL MÃ NGUỒN MỞ — NÓI KHÔNG VỚI KEYLOG:**
> Toàn bộ source Go (QLTK) đều công khai tại repo này, không obfuscate, tự build lại được chỉ bằng 1 click (`build.bat`). **Không rành đọc code? Cứ quăng thẳng link GitHub này cho AI (ChatGPT / Gemini / Claude) soi sạch từng dòng trước khi buông lời cay đắng "có keylog"!**

> 📖 **Xem hướng dẫn sử dụng chi tiết từ A → Z:** **[HDSD.md](HDSD.md)** *(hoặc mở file `HDSD.txt` bằng Notepad trong bản ZIP tải về)*

---

## ✨ Điểm nổi bật

- **1 file chạy duy nhất (`ModX_HTeam_AutoKhongChe.exe`, ~6.3 MB):** Viết bằng **Go 1.20.14** thuần stdlib, **không cần cài .NET**, chạy mượt từ **Windows Server 2012 R2** đến **Windows 11**, có khay hệ thống 24/7 và mở dạng cửa sổ app gọn gàng.
- **⚔️ Bàn Combat ngang 1 màn hình — Zero chuyển tab:**
  - Cột trái: bảng dàn acc + thanh **Gán nhanh Map (165 map NRO) · Khu · Goback · Đánh thường · Bám đuổi** đồng bộ tức thì.
  - Cột phải: **Radar Quét Khu trực tiếp (`F5`)** hiện đầy đủ nhân vật trong khu (HP, cờ, trạng thái `TDHS / Thôi miên / Trói / Bất tử`) kèm **3 nút ghim 1-click** (`Acc` / `All` / `Bang`) và ô nhập nhanh 1 dòng Enter ghim liền.
- **🎯 Não Auto Khống Chế gối đầu chuẩn + Đánh skill sát thương thường:**
  - Tự bật **Cờ Đen (`cFlag = 8`)**, lọc mục tiêu theo `CharID` / `Tên` / `ClanID` (riêng từng acc hoặc dùng chung cho cả dàn), né mục tiêu chết & **né bất tử hồi sinh (`3.1s–5s`)**.
  - **Chống chồng CC & kỹ thuật gối đầu:** canh `CanRide()` trước khi hết **TDHS (`< 2s`)**, **Thôi miên / Choáng (`< 1s`)**, **Trói** — vừa hết là bồi liền chiêu kế tiếp.
  - Đủ hành tinh: **Xayda** (Trói `23`), **Trái Đất** (`DCTT 20 → Thôi miên 22 → TDHS 6`), kèm chế độ **bồi skill sát thương thường** khi mục tiêu đã dính CC.
- **📍 Auto Goback & Bám Đuổi (DCTT):** Tự quay về đúng Map & Khu chỉ định khi bị chết, về làng hay rớt mạng kết nối lại; hỗ trợ bám đuổi theo `CharID` ưu tiên.
- **🖐️ Toàn quyền bấm tay trong tab game:** Bấm phím tắt hoặc tự di chuyển/đổi map trong cửa sổ game là Auto tự nhường quyền (`ManualYield` / `ManualMapOverride`), **tuyệt đối không kéo ngược về map cũ** cho đến khi bạn bấm `🔄 Tiếp tục` hoặc gán lại Map/Khu.
- **🔒 Bảo mật cục bộ AES-256-GCM:** Chỉ nối `127.0.0.1` (HTTP UI `20295` + TCP IPC `20296`), máy chủ NRO Teamobi và Proxy bạn tự nhập. Mật khẩu mã hóa cục bộ ngay trên ổ cứng máy bạn.

---

## ⚡ Chạy nhanh trong 3 bước

1. Tải gói nén sạch **`ModX_HTeam_AutoKhongChe_Public.zip`** tại [Releases](https://github.com/Vhju0404/modx-autokhongche/releases/latest) hoặc [https://antibug.online](https://antibug.online) rồi **Giải nén (Extract All)** ra thư mục riêng (ví dụ `C:\ModX_AutoKhongChe\`).
2. Mở **`ModX_HTeam_AutoKhongChe.exe`** → giao diện Bàn Combat ngang tự mở tại `http://127.0.0.1:20295`.
3. Bấm **`+ Thêm Acc`** (hoặc **`Nhập nhanh`**) → chọn Map/Khu & bấm **`▶ Mở Game`** → bấm **`F5`** quét khu và 1-click **`Acc / All / Bang`** để khống chế!

---

## 🛠️ Tự build từ mã nguồn

Cài **Go 1.20+** (khuyến nghị Go 1.20.14 để tương thích Win Server 2012 R2) và `go-winres`, sau đó chạy:

```bat
build.bat
```

## 📂 Cấu trúc mã nguồn

```text
├── main.go, app*.go          # Web UI nội bộ (127.0.0.1:20295) + SSE live + Tray Win32
├── internal/
│   ├── model/                # Account, TargetPin, Settings, JSON-line IPC contracts
│   ├── store/                # Lưu JSON atomic + mã hóa AES-256-GCM + 22 SV NRO
│   ├── auto/                 # TargetMatcher, CombatDecisionEngine, Goback, Coordinator
│   ├── ipc/                  # TCP JSON-line Hub 2 chiều (127.0.0.1:20296)
│   ├── launcher/             # Khởi chạy Unity Mono, Win32 quản lý cửa sổ & Tray
│   └── manager/              # Điều phối đa tab, Watchdog tiến trình & trạng thái realtime
├── frontend/                 # Giao diện Bàn Combat ngang 1 màn hình (nhúng vào .exe)
├── build.bat                 # Chạy unit test Go + nhúng icon + build .exe + checksize
└── pack_release.bat          # Đóng gói file ZIP phát hành sạch 100%
```
