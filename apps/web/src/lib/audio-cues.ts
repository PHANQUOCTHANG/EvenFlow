/** Am thanh phan hoi toi gian bang Web Audio API (0 dependency).
 *  Chi phat khi nguoi dung chu dong bat chuong (opt-in); an toan trong SSR va jsdom. */

type AudioContextCtor = typeof AudioContext;

function getAudioContextConstructor(): AudioContextCtor | null {
  if (typeof window === "undefined") return null;
  const win = window as unknown as {
    AudioContext?: AudioContextCtor;
    webkitAudioContext?: AudioContextCtor;
  };
  return win.AudioContext ?? win.webkitAudioContext ?? null;
}

function playNotes(notes: Array<{ freq: number; delaySec: number; durationSec: number; gain: number }>): void {
  const Ctor = getAudioContextConstructor();
  if (!Ctor) return;

  try {
    const ctx = new Ctor();
    const baseTime = ctx.currentTime;

    for (const note of notes) {
      const osc = ctx.createOscillator();
      const gainNode = ctx.createGain();
      osc.type = "sine";
      osc.frequency.setValueAtTime(note.freq, baseTime + note.delaySec);

      gainNode.gain.setValueAtTime(0.0001, baseTime + note.delaySec);
      gainNode.gain.exponentialRampToValueAtTime(note.gain, baseTime + note.delaySec + 0.02);
      gainNode.gain.exponentialRampToValueAtTime(
        0.0001,
        baseTime + note.delaySec + note.durationSec,
      );

      osc.connect(gainNode);
      gainNode.connect(ctx.destination);

      osc.start(baseTime + note.delaySec);
      osc.stop(baseTime + note.delaySec + note.durationSec + 0.02);
    }

    const maxEndMs = Math.max(...notes.map((n) => (n.delaySec + n.durationSec) * 1000)) + 150;
    if (typeof ctx.close === "function") {
      setTimeout(() => {
        void ctx.close().catch(() => {});
      }, maxEndMs);
    }
  } catch {
    // Trinh duyet chan autoplay hoac moi truong khong ho tro AudioContext -> bo qua im lang.
  }
}

/** Chuong nhe khi T0 xao tron quy dao xong va cap so thu tu. */
export function playShuffleCue(): void {
  playNotes([
    { freq: 440, delaySec: 0, durationSec: 0.18, gain: 0.05 },
    { freq: 554.37, delaySec: 0.09, durationSec: 0.2, gain: 0.05 },
    { freq: 659.25, delaySec: 0.18, durationSec: 0.28, gain: 0.06 },
  ]);
}

/** Hop am am ap khi cong ADMITTED mo ra. */
export function playAdmittedCue(): void {
  playNotes([
    { freq: 523.25, delaySec: 0, durationSec: 0.24, gain: 0.07 },
    { freq: 659.25, delaySec: 0.08, durationSec: 0.28, gain: 0.07 },
    { freq: 783.99, delaySec: 0.16, durationSec: 0.34, gain: 0.08 },
    { freq: 1046.5, delaySec: 0.26, durationSec: 0.45, gain: 0.06 },
  ]);
}

/** Tin hieu cuc nhe khi dat cot moc tien trinh moi. */
export function playRankMilestoneCue(): void {
  playNotes([{ freq: 587.33, delaySec: 0, durationSec: 0.16, gain: 0.035 }]);
}
