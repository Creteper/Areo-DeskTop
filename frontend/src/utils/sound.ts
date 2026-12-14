// Synthesizes a soft, Apple-inspired harmonic glass chime using Web Audio API.
export async function playAppleChime(kind: 'start' | 'break' | 'wrapup' | 'snooze' | 'preview' = 'start') {
  try {
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) return;

    const ctx = new AudioCtx();
    if (ctx.state === 'suspended') {
      await ctx.resume().catch(() => {});
    }
    const now = ctx.currentTime;

    // Gentle pentatonic/major 9th harmonic notes depending on alert kind
    const sequences: Record<string, number[]> = {
      start: [523.25, 659.25, 783.99, 1046.5], // C5 E5 G5 C6
      preview: [523.25, 659.25, 783.99, 1046.5],
      break: [587.33, 739.99, 880.0], // D5 F#5 A5 (soft exhale)
      wrapup: [523.25, 659.25, 783.99, 987.77, 1046.5], // warm celebratory arpeggio
      snooze: [659.25, 783.99],
    };

    const notes = sequences[kind] || sequences.start;

    notes.forEach((freq, idx) => {
      const startTime = now + idx * 0.11;
      const osc = ctx.createOscillator();
      const overtone = ctx.createOscillator();
      const gain = ctx.createGain();
      const overtoneGain = ctx.createGain();

      osc.type = 'sine';
      osc.frequency.setValueAtTime(freq, startTime);

      overtone.type = 'triangle';
      overtone.frequency.setValueAtTime(freq * 2, startTime);

      gain.gain.setValueAtTime(0.0001, startTime);
      gain.gain.exponentialRampToValueAtTime(0.11, startTime + 0.025);
      gain.gain.exponentialRampToValueAtTime(0.0001, startTime + 0.95);

      overtoneGain.gain.setValueAtTime(0.0001, startTime);
      overtoneGain.gain.exponentialRampToValueAtTime(0.022, startTime + 0.02);
      overtoneGain.gain.exponentialRampToValueAtTime(0.0001, startTime + 0.45);

      osc.connect(gain);
      overtone.connect(overtoneGain);
      gain.connect(ctx.destination);
      overtoneGain.connect(ctx.destination);

      osc.start(startTime);
      overtone.start(startTime);
      osc.stop(startTime + 1.0);
      overtone.stop(startTime + 0.5);
    });

    setTimeout(() => {
      ctx.close().catch(() => {});
    }, 2000);
  } catch {
    // Ignore audio errors if audio device is unavailable
  }
}
