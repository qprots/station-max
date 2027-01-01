import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;

public class SweepPlayer {
    private static final int FS = 48000;
    private static final int LEAD_SILENCE = 14400;  // 0.3s
    private static final int SWEEP_LEN    = 192000; // 4.0s
    private static final int TAIL_SILENCE = 24000;  // 0.5s
    private static final int TOTAL_FRAMES = LEAD_SILENCE + SWEEP_LEN + TAIL_SILENCE;
    private static final double SWEEP_F1  = 35.0;
    private static final double SWEEP_F2  = 16000.0;
    private static final double SWEEP_AMP = 0.55;

    private static byte[] generateSweepStereoPcm16() {
        byte[] pcm = new byte[TOTAL_FRAMES * 4];
        double T = (double) SWEEP_LEN / (double) FS;
        double lnRatio = Math.log(SWEEP_F2 / SWEEP_F1);
        double L = T / lnRatio;
        double K = T * 2.0 * Math.PI * SWEEP_F1 / lnRatio;
        int fadeN = (int) (0.10 * FS);
        for (int i = 0; i < SWEEP_LEN; i++) {
            double t = (double) i / (double) FS;
            double env = 1.0;
            if (i < fadeN) env = 0.5 * (1.0 - Math.cos(Math.PI * i / (double) fadeN));
            else if (i >= SWEEP_LEN - fadeN) {
                int r = SWEEP_LEN - 1 - i;
                env = 0.5 * (1.0 - Math.cos(Math.PI * r / (double) fadeN));
            }
            double val = SWEEP_AMP * env * Math.sin(K * (Math.exp(t / L) - 1.0));
            short s = (short) Math.round(val * 32767.0);
            int idx = (LEAD_SILENCE + i) * 4;
            byte lo = (byte) (s & 0xFF);
            byte hi = (byte) ((s >> 8) & 0xFF);
            pcm[idx] = lo;
            pcm[idx + 1] = hi;
            pcm[idx + 2] = lo;
            pcm[idx + 3] = hi;
        }
        return pcm;
    }

    public static void main(String[] args) throws Exception {
        byte[] pcm = generateSweepStereoPcm16();
        int minOut = AudioTrack.getMinBufferSize(FS, AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_16BIT);
        int outBufBytes = Math.max(minOut * 2, 16384);
        AudioTrack track = new AudioTrack.Builder()
                .setAudioAttributes(new AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                        .build())
                .setAudioFormat(new AudioFormat.Builder()
                        .setSampleRate(FS)
                        .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
                        .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                        .build())
                .setBufferSizeInBytes(outBufBytes)
                .setTransferMode(AudioTrack.MODE_STREAM)
                .build();
        if (track.getState() != AudioTrack.STATE_INITIALIZED) {
            System.out.println("SWEEP_ERR state=" + track.getState());
            System.exit(1);
        }
        track.play();
        int off = 0;
        final int chunk = 8192;
        while (off < pcm.length) {
            int len = Math.min(chunk, pcm.length - off);
            int w = track.write(pcm, off, len, AudioTrack.WRITE_BLOCKING);
            if (w <= 0) {
                System.out.println("SWEEP_ERR write=" + w + " off=" + off);
                break;
            }
            off += w;
        }
        try { track.stop(); } catch (Throwable ignored) {}
        try { track.release(); } catch (Throwable ignored) {}
        System.out.println("SWEEP_PLAYED bytes=" + off);
    }
}
