package components

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ElasticScrollState 是弹性滚动的跨帧状态，由调用方持有。
type ElasticScrollState struct {
	target   float32   // 越界滚轮累积量（DIP）
	lastTime time.Time // 最近一次越界滚轮时间
}

// ElasticScrollProps 是 ElasticScroll 的输入。
type ElasticScrollProps struct {
	State *ElasticScrollState
	// Scroll 是内部列表的滚动状态，用于判断是否已在顶部/底部。
	Scroll *ui.ScrollState
	// Child 渲染内部的滚动容器。
	Child func(c *ui.Context)
}

// ElasticScroll 给已有滚动容器加「到边界橡皮筋回弹」：
// 用户继续往越界方向滚时，整体位移按阻尼逐渐变大（越拉越紧），
// 停手后用弹簧弹回原位。界内的滚动仍交给内部列表处理。
func ElasticScroll(c *ui.Context, p ElasticScrollProps) {
	if p.State == nil {
		p.Child(c)
		return
	}
	s := p.State
	outer := ui.Box(c).Grow(1)
	outer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		atTop := p.Scroll == nil || p.Scroll.Y <= 0.5
		atBottom := p.Scroll == nil || p.Scroll.Y >= p.Scroll.MaxY-0.5
		if ev.DY < 0 && atTop {
			s.target += ev.DY
			s.lastTime = ev.Time
			return true
		}
		if ev.DY > 0 && atBottom {
			s.target += ev.DY
			s.lastTime = ev.Time
			return true
		}
		return false
	})

	// 视图尺寸 d：苹果公式里越界位移随视图高度渐近封顶。
	_, winH := c.Size()
	if winH <= 0 {
		winH = 600
	}

	// 刚越界滚动时用 Jump 立即跟随滚轮；停手后用 Spring 弹回 0。
	// 用 UI 时钟（c.Now()）比较，保证测试与 ReduceMotion 下一致。
	active := s.target != 0 && c.Now().Sub(s.lastTime) < 90*time.Millisecond
	var shown float32
	if active {
		shown = outer.Jump("elasticPull", elasticPull(s.target, winH))
	} else {
		s.target = 0
		// 回弹干脆：临界阻尼（Bounce=0 不过冲）+ 较短时长 + 较大收敛阈值，
		// 砍掉弹簧末尾指数衰减的「慢慢爬回」拖尾（用户反馈结尾太慢）。
		shown = outer.Spring("elasticPull", 0, ui.SpringOptions{
			Duration:  180 * time.Millisecond,
			Bounce:    0,
			Precision: 0.5,
		})
	}
	outer.Translate(0, shown).Children(func() {
		p.Child(c)
	})
}

// elasticPull 用 iOS UIScrollView 的 rubber-band 公式计算越界位移：
//
//	b = (1 − 1 / (x·c/d + 1)) · d
//
// x=超界距离（滚轮累积），c=0.55（UIScrollView 常量），d=视图高度。
// 符号约定：向上滚越界（target<0，顶部继续上滚）=> 内容向下移动（正位移）；
// 向下滚越界（target>0，底部继续下滚）=> 内容向上移动（负位移）。
func elasticPull(target, d float32) float32 {
	const c = 0.55
	band := func(x float32) float32 {
		if d <= 0 {
			return d
		}
		return (1 - 1/(x*c/d+1)) * d * 0.5 // ×0.5：DIP 与触控板手感的经验缩放
	}
	if target >= 0 {
		return -band(target)
	}
	return band(-target)
}
