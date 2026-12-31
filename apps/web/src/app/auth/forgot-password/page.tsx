import ForgotPasswordForm from "@/components/auth/ForgotPasswordForm";
import { AuthOrbitalBackdrop } from "@/components/auth/AuthOrbitalBackdrop";

export const metadata = {
  title: "Quên mật khẩu — EventFlow Secure",
  description: "Khôi phục tài khoản của bạn để tiếp tục sử dụng EventFlow.",
};

export default function ForgotPasswordPage() {
  return (
    <AuthOrbitalBackdrop>
      <ForgotPasswordForm />
    </AuthOrbitalBackdrop>
  );
}
