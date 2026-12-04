// Package mediaplayer 负责把解码后的 PCM 通过 oto 播放。
//
// 链路（docs/028 第 7 节）：
//
//	mediaengine.DecodeAudio（s16le PCM）→ mediaplayer.Player.Play → oto
//
// 本包刻意不依赖 internal/mediaengine：解码器通过 Decoder 接口注入，
// 只要方法签名匹配即可集成，避免与另一团队的进度耦合。
//
// 约束：纯 Go 无 cgo。oto v3 在 darwin/linux/windows 目标上走各平台原生音频 API，
// 仅 nintendosdk/playstation5/android 目标含 cgo 文件，本项目不发布这些目标。
package mediaplayer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/oto/v3"
)

// DefaultSampleRate 是播放上下文的采样率，也是 PlayFile 请求解码的目标采样率。
// 语音消息常见为 8k/16k，统一重采样到 48k 后可被同一个 oto.Context 播放。
const DefaultSampleRate = 48000

// ErrClosed 表示 Player 已关闭，不能再播放。
var ErrClosed = errors.New("mediaplayer: player is closed")

// Decoder 是播放层需要的解码能力，签名与 mediaengine.Engine.DecodeAudio 一致。
// mediaengine.Engine 无需实现此接口类型，只要方法签名匹配即可传入 PlayFile。
type Decoder interface {
	DecodeAudio(path string, rate int) ([]int16, int, error)
}

// DecodedAudio 是待播放的一段解码音频。
// PCM 为单声道 s16le 采样；SampleRate 为其采样率，播放时会重采样到上下文采样率。
type DecodedAudio struct {
	PCM        []int16
	SampleRate int
}

// Player 持有一个 oto 播放上下文与当前播放状态。
// oto.Context 是进程级单例，New 在重复创建时会返回错误，上层应复用同一个 Player。
type Player struct {
	ctx *oto.Context

	mu      sync.Mutex
	current *oto.Player // 当前正在播放的实例；同一时间只保留一个
	closed  bool
}

// New 创建并初始化播放器。若系统没有可用音频设备，返回错误，
// 上层应优雅降级（仅展示时长/波形，不播放）。
func New() (*Player, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   DefaultSampleRate,
		ChannelCount: 1,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, fmt.Errorf("mediaplayer: 初始化音频输出失败: %w", err)
	}
	// oto 在部分平台异步打开设备；等待就绪后才能创建 player。
	<-ready
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("mediaplayer: 音频设备就绪失败: %w", err)
	}
	return &Player{ctx: ctx}, nil
}

// Play 播放一段 PCM。新播放会先停止并关闭上一段，保证同一时间只播一个。
// 空数据（或无效采样率）直接视为停止当前播放并返回 nil。
func (p *Player) Play(d DecodedAudio) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}
	// 零值 Player（无 ctx）表示上层降级为「不播放」，直接忽略。
	if p.ctx == nil {
		return nil
	}
	p.stopLocked()
	if len(d.PCM) == 0 || d.SampleRate <= 0 {
		return nil
	}

	pcm := d.PCM
	if d.SampleRate != DefaultSampleRate {
		pcm = resample(pcm, d.SampleRate, DefaultSampleRate)
	}
	if len(pcm) == 0 {
		return nil
	}

	reader := bytes.NewReader(pcmToBytes(pcm))
	player := p.ctx.NewPlayer(reader)
	p.current = player
	player.Play()
	return nil
}

// PlayFile 先用 dec 解码文件到上下文采样率，再播放。
// dec 通常是 *mediaengine.Engine（方法签名匹配即可），本包不直接依赖该包。
func (p *Player) PlayFile(dec Decoder, path string) error {
	if dec == nil {
		return errors.New("mediaplayer: Decoder 为 nil")
	}
	pcm, rate, err := dec.DecodeAudio(path, DefaultSampleRate)
	if err != nil {
		return fmt.Errorf("mediaplayer: 解码 %q 失败: %w", path, err)
	}
	return p.Play(DecodedAudio{PCM: pcm, SampleRate: rate})
}

// Stop 停止当前播放。
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

func (p *Player) stopLocked() {
	if p.current != nil {
		_ = p.current.Close()
		p.current = nil
	}
}

// IsPlaying 报告当前是否有音频正在播放。
func (p *Player) IsPlaying() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current != nil && p.current.IsPlaying()
}

// Close 停止播放并释放资源。Close 之后 Play 返回 ErrClosed。
// 注意：oto.Context 不提供 Close，进程退出时由运行时释放底层设备。
func (p *Player) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	p.stopLocked()
	return nil
}

// pcmToBytes 把 int16 采样编码为小端字节流（s16le），oto 要求的格式。
func pcmToBytes(pcm []int16) []byte {
	out := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(s))
	}
	return out
}

// resample 做线性插值重采样，避免采样率不一致导致音调变化。
// 目标采样率由调用方保证大于 0。
func resample(pcm []int16, from, to int) []int16 {
	if from == to || len(pcm) == 0 {
		return pcm
	}
	outLen := len(pcm) * to / from
	if outLen == 0 {
		return nil
	}
	out := make([]int16, outLen)
	for i := range out {
		src := float64(i) * float64(from) / float64(to)
		idx := int(src)
		if idx >= len(pcm)-1 {
			out[i] = pcm[len(pcm)-1]
			continue
		}
		frac := src - float64(idx)
		a, b := float64(pcm[idx]), float64(pcm[idx+1])
		out[i] = int16(a + (b-a)*frac)
	}
	return out
}
