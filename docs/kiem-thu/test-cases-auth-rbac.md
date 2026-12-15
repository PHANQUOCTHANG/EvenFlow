# Bảng Test Case — Xác thực & Phân quyền (Auth + RBAC)

| Mục | Giá trị |
|---|---|
| Chức năng | Đăng nhập, Đăng ký OTP (Email / Telegram), Quên mật khẩu, Google OAuth, Device Fingerprint, Phân quyền `RoleGuard` |
| Tham chiếu nghiệp vụ | `docs/01-nghiep-vu.md` §2.2 (`BR-Q3`), §3 (Ma trận quyền RBAC), `AGENTS.md` |
| Công cụ kiểm thử | Vitest + React Testing Library (`apps/web`), Playwright E2E (`tests/e2e/specs/auth-flow.spec.ts`), Go `go test` (`services/identity`) |
| Nhánh chứa bộ test mở rộng | `feature/EV-180-frontend-unit-tests` (Vitest) & `feature/EV-198-e2e-full-journeys` (Playwright) |
| Ngày cập nhật | 2026-12-15 |

---

## 1. Phạm vi và Giả định

- **Được kiểm thật ở tầng UI/E2E:** Toàn bộ form (`LoginForm`, `RegisterForm`, `OTPVerification`, `ForgotPasswordForm`), validation schema Zod, lưu trữ phiên (`localStorage` vs `sessionStorage`), cơ chế sinh `device_fingerprint`, bảo vệ route qua `RoleGuard` (`OpsOnly`) và trang lỗi `403` (`/unauthorized`).
- **Được giả lập ở E2E:** Endpoint `/api/v1/auth/*` trả lời qua `tests/e2e/fixtures/api-mock.ts`; script bên thứ ba `https://accounts.google.com/gsi/client` được trả về rỗng (200 JS) để không gọi mạng ngoài.
- **Ở tầng Backend (`services/identity`):** Logic OTP, mật khẩu, JWT (`access_token` / `refresh_token`), RBAC và thiết bị được kiểm bằng `go test -race`.

---

## 2. Cách chạy lại

```powershell
# Frontend unit + component tests (trên nhánh feature/EV-180-frontend-unit-tests hoặc sau khi merge)
npm --prefix apps/web test -- src/components/auth src/lib/device.test.ts src/app/unauthorized/page.test.tsx

# Playwright E2E Auth + RBAC (trên nhánh feature/EV-198-e2e-full-journeys, web production chạy ở 127.0.0.1:3000)
$env:BASE_URL = "http://127.0.0.1:3000"
npx --prefix tests/e2e playwright test specs/auth-flow.spec.ts
```

---

## 3. Bảng Test Case Tổng hợp

| ID | Tên test case | Loại | Ưu tiên | Kỹ thuật | Test tự động |
|---|---|---|---|---|---|
| `TC-AU-01` | Đăng nhập email/mật khẩu hợp lệ → lưu phiên và chuyển `/events` | Chức năng | Cao | Scenario / E2E | `auth-flow.spec.ts`, `LoginForm.test.tsx` |
| `TC-AU-02` | Đăng nhập tắt "Ghi nhớ đăng nhập" → chỉ lưu `sessionStorage` | Chức năng | TB | Equivalence | `LoginForm.test.tsx` |
| `TC-AU-03` | Đăng nhập sai thông tin (`401`) → toast lỗi, không lưu token | Ngoại lệ | Cao | Equivalence | `LoginForm.test.tsx` |
| `TC-AU-04` | Đăng nhập vượt giới hạn (`429`) → cảnh báo và khóa toàn bộ form | Bảo mật / Ngoại lệ | Cao | Boundary / E2E | `auth-flow.spec.ts`, `LoginForm.test.tsx` |
| `TC-AU-05` | Đăng ký email 2 bước: gửi OTP → xác thực 6 số → auto-login | Chức năng | Cao | Scenario / E2E | `auth-flow.spec.ts`, `RegisterForm.test.tsx`, `OTPVerification.test.tsx` |
| `TC-AU-06` | Đăng ký SĐT Việt Nam → luồng Telegram OTP & kiểm lỗi Zod | Chức năng / Validation | TB | Equivalence / BVA | `RegisterForm.test.tsx` |
| `TC-AU-07` | Đăng ký xong nhưng auto-login lỗi (`REGISTERED_LOGIN_FAILED`) | Ngoại lệ | TB | Error path | `RegisterForm.test.tsx` |
| `TC-AU-08` | Quên mật khẩu 2 bước: gửi OTP → nhập OTP & MK mới → thành công | Chức năng | Cao | Scenario / E2E | `auth-flow.spec.ts`, `ForgotPasswordForm.test.tsx` |
| `TC-AU-09` | Quên mật khẩu thiếu 6 số OTP hoặc MK xác nhận lệch → chặn gửi | Validation | TB | BVA / Negative | `ForgotPasswordForm.test.tsx` |
| `TC-AU-10` | Đăng nhập Google OAuth → gắn `/devices` và refresh token lấy `did` | Chức năng / Bảo mật | TB | Integration mock | `LoginForm.test.tsx` |
| `TC-AU-11` | Sinh & giữ ổn định `device_fingerprint`, fallback khi storage lỗi | Miền tiện ích | Cao | Unit / Fallback | `lib/device.test.ts` |
| `TC-AU-12` | RBAC: chưa đăng nhập vào `/ops/events` → chuyển `/auth/sign-in?redirect=...` | Phân quyền (RBAC) | Cao | Security / E2E | `auth-flow.spec.ts`, `RoleGuard.test.tsx` |
| `TC-AU-13` | RBAC: tài khoản `buyer` vào `/ops/events` → chuyển `/unauthorized` (403) | Phân quyền (RBAC) | Cao | Security / E2E | `auth-flow.spec.ts`, `RoleGuard.test.tsx`, `unauthorized/page.test.tsx` |
| `TC-AU-14` | Đăng xuất xóa sạch phiên (kể cả khi API lỗi) & component `SignInRequired` | Chức năng / Ngoại lệ | TB | Negative / Recovery | `unauthorized/page.test.tsx`, `SignInRequired.test.tsx`, `use-auth.test.ts` |

---

## 4. Chi tiết Test Case

### TC-AU-01 — Đăng nhập thành công lưu phiên và chuyển `/events`
| | |
|---|---|
| Tiền điều kiện | Chưa có phiên đăng nhập. `POST /api/v1/auth/login` trả `200` kèm `access_token`, `refresh_token`, thông tin user `role: "buyer"`. |
| Bước | 1. Mở `/auth/sign-in`<br>2. Nhập `e2e@example.com` và `SecurePass123!`<br>3. Bấm `"Đăng nhập"` |
| Kết quả mong đợi | Có đúng 1 request `POST /api/v1/auth/login` mang `identifier`, `password`, và `device_fingerprint` khác rỗng. `localStorage.getItem("ef_token")` có giá trị. URL chuyển sang `/events`. |

### TC-AU-02 — Tùy chọn "Ghi nhớ đăng nhập"
| | |
|---|---|
| Tiền điều kiện | Ở màn hình `/auth/sign-in`, ô `"Ghi nhớ đăng nhập"` được bỏ chọn. |
| Bước | 1. Bỏ chọn checkbox `"Ghi nhớ đăng nhập"`<br>2. Đăng nhập thành công |
| Kết quả mong đợi | `loginUser` được gọi với `{ persist: "session" }`; token lưu tại `sessionStorage` thay vì `localStorage` để phiên tự hết khi đóng trình duyệt. |

### TC-AU-03 — Đăng nhập sai mật khẩu (`401`)
| | |
|---|---|
| Tiền điều kiện | `POST /api/v1/auth/login` trả `401 Unauthorized` với `detail` problem+JSON. |
| Bước | 1. Nhập email/mật khẩu sai và bấm `"Đăng nhập"` |
| Kết quả mong đợi | Toast `"Lỗi đăng nhập"` hiển thị thông báo lỗi; form không chuyển trang; `ef_token` không được tạo. |

### TC-AU-04 — Đăng nhập bị giới hạn tần suất (`429 Rate Limited`)
| | |
|---|---|
| Tiền điều kiện | `POST /api/v1/auth/login` trả `429 Too Many Requests` (`type: "/problems/rate-limited"`). |
| Bước | 1. Mở `/auth/sign-in`<br>2. Điền thông tin và bấm `"Đăng nhập"` |
| Kết quả mong đợi | Hiển thị toast cảnh báo `"Giới hạn đăng nhập"`. Ô `#login-identifier`, `#login-password` và nút `button[type="submit"]` chuyển trạng thái `disabled`. |

### TC-AU-05 — Đăng ký tài khoản qua Email (2 bước OTP)
| | |
|---|---|
| Tiền điều kiện | `POST /register/request-otp` trả `200`; `POST /register/verify` trả `201`; `POST /login` trả `200`. |
| Bước | 1. Mở `/auth/sign-up`, nhập `newbuyer@example.com`, mật khẩu `StrongPass123!`, xác nhận khớp, tick đồng ý điều khoản<br>2. Bấm `"Tiếp tục"`<br>3. Nhập 6 ô OTP `123456` và bấm `"Xác nhận tài khoản"` |
| Kết quả mong đợi | Màn hình chuyển sang `"Xác thực OTP"` rồi `"Xác thực thành công!"`. API `verify` nhận đúng `{ identifier, password, otp: "123456" }` và tự gọi `login` lưu phiên. |

### TC-AU-06 — Đăng ký bằng SĐT Việt Nam & Validation
| | |
|---|---|
| Tiền điều kiện | Mở form `/auth/sign-up`. |
| Bước | 1. Nhập định dạng sai (vd: `"abc"`) → kiểm tra thông báo lỗi Zod<br>2. Nhập SĐT VN hợp lệ (`0901234567`), mật khẩu đạt ≥ 8 ký tự, tick điều khoản và bấm `"Tiếp tục"` |
| Kết quả mong đợi | Hiện thông báo Telegram trước khi gửi; sau khi `request-otp` thành công thì mở màn hình `"Xác thực qua Telegram"` thay vì form OTP email. |

### TC-AU-07 — Đăng ký thành công nhưng auto-login thất bại (`REGISTERED_LOGIN_FAILED`)
| | |
|---|---|
| Tiền điều kiện | `POST /register/verify` trả `201`, nhưng lệnh `loginUser` tự động sau đó gặp lỗi. |
| Bước | 1. Hoàn tất nhập OTP xác thực tài khoản |
| Kết quả mong đợi | Hiển thị `"Xác thực thành công!"` kèm thông báo `"Tài khoản đã được tạo, vui lòng đăng nhập để tiếp tục."`. Không đưa `identifier` lên URL; lưu tạm qua `sessionStorage["ef:signin:identifier"]`. |

### TC-AU-08 — Quên mật khẩu 2 bước thành công
| | |
|---|---|
| Tiền điều kiện | `POST /forgot-password/request-otp` và `POST /forgot-password/reset` trả `200`. |
| Bước | 1. Mở `/auth/forgot-password`, nhập `buyer@example.com`, bấm `"Gửi mã OTP"`<br>2. Nhập 6 số OTP `654321`, mật khẩu mới `NewSecret123!`, xác nhận khớp<br>3. Bấm `"Cập nhật mật khẩu"` |
| Kết quả mong đợi | Hiện tiêu đề `"Thành công!"` kèm nút `"Về trang Đăng nhập"`. Payload `reset` gửi đúng `{ identifier: "buyer@example.com", otp: "654321", newPassword: "NewSecret123!" }`. |

### TC-AU-09 — Quên mật khẩu thiếu OTP hoặc mật khẩu xác nhận không khớp
| | |
|---|---|
| Tiền điều kiện | Đang ở bước `RESET` của `ForgotPasswordForm`. |
| Bước | 1. Nhập thiếu 6 số OTP hoặc nhập 2 ô mật khẩu khác nhau và bấm gửi |
| Kết quả mong đợi | Client chặn không gọi `POST /forgot-password/reset`, hiển thị cảnh báo `"Vui lòng nhập đủ 6 số OTP"` hoặc `"Mật khẩu xác nhận không khớp"`. |

### TC-AU-10 — Đăng nhập Google OAuth & gắn Device ID
| | |
|---|---|
| Tiền điều kiện | Người dùng đăng nhập qua Google (`POST /api/v1/auth/google`). |
| Bước | 1. Gửi Google credential token |
| Kết quả mong đợi | Frontend gọi tuần tự `/api/v1/auth/google` → `/api/v1/auth/devices` (kèm fingerprint) → `/api/v1/auth/refresh` để lấy token chứa `did`. Nếu gắn thiết bị lỗi, vẫn giữ phiên Google an toàn. |

### TC-AU-11 — Device Fingerprint ổn định & chịu lỗi Storage
| | |
|---|---|
| Tiền điều kiện | Trình duyệt có hoặc bị chặn `localStorage` / `crypto.randomUUID`. |
| Bước | 1. Gọi `getDeviceFingerprint()` nhiều lần liên tiếp<br>2. Mô phỏng `localStorage.setItem` ném exception |
| Kết quả mong đợi | Trong cùng trình duyệt trả về đúng 1 fingerprint nhất quán; khi storage bị chặn vẫn sinh được chuỗi hợp lệ không crash ứng dụng. |

### TC-AU-12 — RBAC chặn người dùng chưa đăng nhập vào trang Ops
| | |
|---|---|
| Tiền điều kiện | Không có session trong storage. |
| Bước | 1. Truy cập trực tiếp URL `/ops/events` |
| Kết quả mong đợi | `RoleGuard` (`OpsOnly`) điều hướng về `/auth/sign-in?redirect=%2Fops%2Fevents`; trang Ops tuyệt đối không render và không gọi API vận hành. |

### TC-AU-13 — RBAC chặn tài khoản sai vai trò (`buyer` vào `/ops/events`)
| | |
|---|---|
| Tiền điều kiện | Đã đăng nhập với `role: "buyer"`. |
| Bước | 1. Truy cập URL `/ops/events` |
| Kết quả mong đợi | Chuyển hướng sang `/unauthorized`. Hiển thị tiêu đề `"403 - Quyền truy cập bị từ chối"` và vai trò hiện tại `"(vai trò: buyer)"`. |

### TC-AU-14 — Đăng xuất an toàn & Component `SignInRequired`
| | |
|---|---|
| Tiền điều kiện | Đang có `ef_token`, `ef_refresh`, hoặc phiên hết hạn tại trang bảo vệ. |
| Bước | 1. Bấm `"Đổi tài khoản khác"` trên `/unauthorized` (ngay cả khi `/auth/logout` lỗi mạng 5xx)<br>2. Kiểm tra hiển thị `SignInRequired` |
| Kết quả mong đợi | Phiên client và dữ liệu mua vé bị xóa sạch trong khối `finally`; chuyển về `/auth/sign-in`. `SignInRequired` hiển thị role `alert` kèm link `/auth/sign-in`. |
