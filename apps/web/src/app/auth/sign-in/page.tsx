import LoginForm from "@/components/auth/LoginForm";
import { AuthOrbitalBackdrop } from "@/components/auth/AuthOrbitalBackdrop";

export const metadata = {
  title: "Đăng nhập Eventflow — EventFlow Secure",
  description: "Xác thực danh tính an toàn trước khi vào phiên phòng chờ mua vé EventFlow.",
};

export default function SignInPage() {
  return (
    <AuthOrbitalBackdrop>
      <LoginForm />
    </AuthOrbitalBackdrop>
  );
}
