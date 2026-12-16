package domain

import "fmt"

// VerifyPaidAmount doi chieu so tien cong thanh toan bao da thu voi tong gia tri don (EV-200, DEF-EXP-001).
//
// Webhook bao thanh cong chi duoc chuyen don sang PAID khi so tien khop chinh xac. Cong khong gui so tien
// thi paidCents = 0 va bi coi la khong khop (tru don mien phi tong = 0): khong co ngoai le "bo qua doi chieu".
func VerifyPaidAmount(paidCents, orderTotalCents int64) error {
	if paidCents != orderTotalCents {
		return fmt.Errorf("%w: don yeu cau %d nhung cong bao da thu %d", ErrAmountMismatch, orderTotalCents, paidCents)
	}
	return nil
}
