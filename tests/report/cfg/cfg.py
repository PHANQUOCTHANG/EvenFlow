"""CFG cua 2 ham duoc kiem thu hop trang. Sinh so do Mermaid va tinh V(G) theo 3 cong thuc.
Nut D* la nut quyet dinh (hinh thoi, 2 canh T/F); cac nut so la khoi lenh; E la nut ket thuc chung."""
import json, sys

def graph_create_hold():
    n = {
        "1": "1: IsAdmitted(token)", "D2": "2: err != nil?", "3": "3: return lỗi admit",
        "D4": "4: !admitted?", "5": "5: return ErrNotAdmitted", "6": "6: GetSaleConfig()",
        "D7": "7: err != nil?", "8": "8: return err", "D9": "9: qty <= 0?", "D11": "11: qty > MaxPerOrder?",
        "10": "10: return ErrQuantityNotAllowed", "12": "12: CountPurchased()", "D13": "13: err != nil?",
        "14": "14: return err", "D15": "15: bought+qty > MaxPerIdentity?", "16": "16: GetActiveHold()",
        "D17": "17: herr == nil?", "18": "18: return hold cũ", "D19": "19: herr là ErrOrderNotFound?",
        "20": "20: return ErrPerIdentityLimit", "21": "21: return herr", "22": "22: holdID; gate.Hold()",
        "D23": "23: err != nil?", "24": "24: return lỗi redis gate", "D25": "25: status = SOLD_OUT?",
        "26": "26: return ErrSoldOut", "D27": "27: status = ALREADY_HOLDING?", "28": "28: return GetActiveHold()",
        "D29": "29: status = OK?", "31": "31: return lỗi trạng thái lạ", "30": "30: PersistHold()",
        "D32": "32: err != nil?", "33": "33: gate.Release()", "D34": "34: rerr != nil?", "35": "35: log ERROR",
        "D36": "36: err là ErrInventoryExhausted?", "37": "37: metric + return ErrSoldOut", "39": "39: return err",
        "38": "38: return out", "E": "E: kết thúc",
    }
    e = [("1","D2",""),("D2","3","T"),("D2","D4","F"),("3","E",""),("D4","5","T"),("D4","6","F"),("5","E",""),
         ("6","D7",""),("D7","8","T"),("D7","D9","F"),("8","E",""),("D9","10","T"),("D9","D11","F"),
         ("D11","10","T"),("D11","12","F"),("10","E",""),("12","D13",""),("D13","14","T"),("D13","D15","F"),
         ("14","E",""),("D15","16","T"),("D15","22","F"),("16","D17",""),("D17","18","T"),("D17","D19","F"),
         ("18","E",""),("D19","20","T"),("D19","21","F"),("20","E",""),("21","E",""),("22","D23",""),
         ("D23","24","T"),("D23","D25","F"),("24","E",""),("D25","26","T"),("D25","D27","F"),("26","E",""),
         ("D27","28","T"),("D27","D29","F"),("28","E",""),("D29","30","T"),("D29","31","F"),("31","E",""),
         ("30","D32",""),("D32","33","T"),("D32","38","F"),("38","E",""),("33","D34",""),("D34","35","T"),
         ("D34","D36","F"),("35","D36",""),("D36","37","T"),("D36","39","F"),("37","E",""),("39","E","")]
    return n, e

def graph_poll():
    n = {"D1":"1: state = LOBBY?","2":"2: return 15s","D3":"3: state = ADMITTED?","4":"4: return 3s",
         "D5":"5: state = EXPIRED?","D6":"6: state = SOLD_OUT?","7":"7: return 30s","D8":"8: state = DROPPED?",
         "D9":"9: state = QUEUED?","D10":"10: rank <= 0?","11":"11: return 3s","D12":"12: rank < 500?",
         "D13":"13: rank < 10000?","14":"14: return 10s","15":"15: return 30s","16":"16: return 30s (default)","E":"E: kết thúc"}
    e = [("D1","2","T"),("D1","D3","F"),("2","E",""),("D3","4","T"),("D3","D5","F"),("4","E",""),("D5","4","T"),
         ("D5","D6","F"),("D6","7","T"),("D6","D8","F"),("7","E",""),("D8","7","T"),("D8","D9","F"),
         ("D9","D10","T"),("D9","16","F"),("16","E",""),("D10","11","T"),("D10","D12","F"),("11","E",""),
         ("D12","11","T"),("D12","D13","F"),("D13","14","T"),("D13","15","F"),("14","E",""),("15","E","")]
    return n, e

def mermaid(n, e):
    out = ["flowchart TD"]
    n = {k: (v.split(":")[0] if k != "E" else "E") for k, v in n.items()}  # chi ghi so nut, chu thich nam o bang chu giai
    for k, v in n.items():
        out.append(f'  {k}{{"{v}"}}' if k.startswith("D") else (f'  {k}(["{v}"])' if k == "E" else f'  {k}["{v}"]'))
    for a, b, l in e:
        out.append(f"  {a} -->|{l}| {b}" if l else f"  {a} --> {b}")
    return "\n".join(out)

res = {}
for name, g in [("createhold", graph_create_hold()), ("pollinterval", graph_poll())]:
    n, e = g
    N, E, D = len(n), len(e), sum(1 for k in n if k.startswith("D"))
    for k in n:
        if k.startswith("D"):
            assert sum(1 for a, _, _ in e if a == k) == 2, k
    res[name] = {"N": N, "E": E, "D": D, "VG_E_N_2": E - N + 2, "VG_D_1": D + 1}
    open(f"{name}.mmd", "w", encoding="utf-8").write(mermaid(n, e))
    open(f"{name}_legend.txt", "w", encoding="utf-8").write("; ".join(v for k, v in n.items() if k != "E"))
print(json.dumps(res, indent=1))
