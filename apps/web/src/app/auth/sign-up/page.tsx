import RegisterForm from "@/components/auth/RegisterForm";
import { AuthOrbitalBackdrop } from "@/components/auth/AuthOrbitalBackdrop";

export const metadata = {
  title: "Đăng ký tài khoản — EventFlow Secure",
  description: "Tạo tài khoản EventFlow để xác thực định danh và mua vé sự kiện an toàn.",
};

export default function SignUpPage() {
  return (
    <AuthOrbitalBackdrop>
      <RegisterForm />
    </AuthOrbitalBackdrop>
  );
}
