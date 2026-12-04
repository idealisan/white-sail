package mediaplayer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sync"
	"testing"
)

// 本测试全部使用合成数据，不读取任何真实用户消息或媒体内容。
// oto 在无音频设备的 CI 环境中初始化会失败，因此播放相关断言在设备不可用时跳过。

func TestPCMToBytes(t *testing.T) {
	tests := []struct {
		name string
		pcm  []int16
		want []byte
	}{
		{name: "nil", pcm: nil, want: nil},
		{name: "empty", pcm: []int16{}, want: []byte{}},
		{
			name: "little endian samples",
			pcm:  []int16{0, 1, -1, 32767, -32768, 0x1234},
			want: []byte{
				0x00, 0x00, // 0
				0x01, 0x00, // 1
				0xff, 0xff, // -1
				0xff, 0x7f, // 32767
				0x00, 0x80, // -32768
				0x34, 0x12, // 0x1234
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pcmToBytes(tt.pcm)
			if !bytes.Equal(got, tt.want) {
				t.Fatalf("pcmToBytes(%v) = % x, want % x", tt.pcm, got, tt.want)
			}
			if len(got) != len(tt.pcm)*2 {
				t.Fatalf("pcmToBytes 长度 = %d, want %d", len(got), len(tt.pcm)*2)
			}
		})
	}
}

func TestPCMToBytesRoundTrip(t *testing.T) {
	pcm := []int16{0, 100, -100, 12345, -23456, 32767, -32768}
	raw := pcmToBytes(pcm)
	if len(raw)%2 != 0 {
		t.Fatalf("字节数为奇数: %d", len(raw))
	}
	for i, want := range pcm {
		got := int16(binary.LittleEndian.Uint16(raw[i*2:]))
		if got != want {
			t.Fatalf("采样 %d: 往返得到 %d, want %d", i, got, want)
		}
	}
}

func TestResample(t *testing.T) {
	if got := resample([]int16{1, 2, 3}, 48000, 48000); !bytes.Equal(asBytes(got), asBytes([]int16{1, 2, 3})) {
		t.Fatalf("相同采样率应原样返回, got %v", got)
	}
	if got := resample(nil, 48000, 44100); got != nil {
		t.Fatalf("nil 输入应返回 nil, got %v", got)
	}
	// 16k → 48k：3 倍升采样，输出长度约为输入 3 倍，端点值保持。
	got := resample([]int16{0, 1000, -1000}, 16000, 48000)
	if len(got) != 9 {
		t.Fatalf("升采样长度 = %d, want 9", len(got))
	}
	if got[0] != 0 || got[len(got)-1] != -1000 {
		t.Fatalf("端点值错误: 首=%d 末=%d", got[0], got[len(got)-1])
	}
	// 48k → 16k：降采样不应越界，输出长度约为输入 1/3。
	down := resample([]int16{0, 1000, 0, -1000, 0, 1000}, 48000, 16000)
	if len(down) != 2 {
		t.Fatalf("降采样长度 = %d, want 2", len(down))
	}
}

func asBytes(pcm []int16) []byte {
	out := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(s))
	}
	return out
}

// fakeDecoder 记录调用参数并返回合成 PCM，不含任何真实数据。
type fakeDecoder struct {
	mu      sync.Mutex
	calls   int
	gotPath string
	gotRate int
	pcm     []int16
	rate    int
	err     error
}

func (f *fakeDecoder) DecodeAudio(path string, rate int) ([]int16, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.gotPath = path
	f.gotRate = rate
	return f.pcm, f.rate, f.err
}

func (f *fakeDecoder) snapshot() (calls int, path string, rate int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.gotPath, f.gotRate
}

// newTestPlayer 尝试创建播放器；无音频设备时返回 nil，调用方跳过播放断言。
// oto.Context 是进程级单例，整个测试进程只尝试创建一次。
var (
	playerOnce sync.Once
	playerInst *Player
	playerErr  error
)

func newTestPlayer(t *testing.T) *Player {
	t.Helper()
	playerOnce.Do(func() {
		playerInst, playerErr = New()
	})
	if playerErr != nil {
		t.Skipf("无可用音频设备，跳过播放断言: %v", playerErr)
	}
	if playerInst == nil {
		t.Skip("无可用音频设备，跳过播放断言")
	}
	t.Cleanup(func() { playerInst.Stop() })
	return playerInst
}

func TestPlayFileDecoderInterface(t *testing.T) {
	dec := &fakeDecoder{
		pcm:  []int16{0, 1000, 2000, 3000, 4000},
		rate: DefaultSampleRate,
	}

	// 零值 Player（无 ctx）走优雅降级路径：PlayFile 仍应完整调用 Decoder，
	// 只是 Play 阶段不播放。这样本用例不依赖音频设备。
	p := &Player{}
	if err := p.PlayFile(dec, "synthetic.ogg"); err != nil {
		t.Fatalf("PlayFile 失败: %v", err)
	}
	calls, path, rate := dec.snapshot()
	if calls != 1 || path != "synthetic.ogg" || rate != DefaultSampleRate {
		t.Fatalf("PlayFile 未正确调用 Decoder: calls=%d path=%q rate=%d", calls, path, rate)
	}
}

func TestPlayFileWithAudioDevice(t *testing.T) {
	// 有音频设备时，完整验证 PlayFile 走通「解码 → 播放」。
	p := newTestPlayer(t)
	dec := &fakeDecoder{
		pcm:  []int16{0, 1000, 2000, 3000, 4000},
		rate: DefaultSampleRate,
	}
	if err := p.PlayFile(dec, "synthetic.ogg"); err != nil {
		t.Fatalf("PlayFile 失败: %v", err)
	}
	calls, path, rate := dec.snapshot()
	if calls != 1 || path != "synthetic.ogg" || rate != DefaultSampleRate {
		t.Fatalf("PlayFile 未正确调用 Decoder: calls=%d path=%q rate=%d", calls, path, rate)
	}
}

func TestPlayFileDecodeError(t *testing.T) {
	// 解码错误在到达 oto 之前返回，不依赖音频设备。
	dec := &fakeDecoder{err: errors.New("合成解码失败")}
	p := &Player{} // 无需 ctx：解码失败即在 Play 之前返回
	err := p.PlayFile(dec, "bad.ogg")
	if err == nil {
		t.Fatal("PlayFile 在解码失败时应返回错误")
	}
}

func TestPlayClosedPlayer(t *testing.T) {
	// 已关闭的 Player 不需要 ctx；Play 应返回 ErrClosed。
	p := &Player{closed: true}
	if err := p.Play(DecodedAudio{PCM: []int16{1, 2}, SampleRate: DefaultSampleRate}); !errors.Is(err, ErrClosed) {
		t.Fatalf("已关闭 Player 的 Play 应返回 ErrClosed, got %v", err)
	}
}

func TestStopAndCloseWithoutContext(t *testing.T) {
	// Stop/Close/IsPlaying/Play 在无 ctx 时也应安全（优雅降级路径）。
	p := &Player{}
	if err := p.Play(DecodedAudio{PCM: []int16{1, 2}, SampleRate: DefaultSampleRate}); err != nil {
		t.Fatalf("零值 Player 的 Play 应被忽略, got %v", err)
	}
	p.Stop()
	if p.IsPlaying() {
		t.Fatal("无 ctx 的 Player 不应报告正在播放")
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("重复 Close 应成功: %v", err)
	}
}
