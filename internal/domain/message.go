package domain

import (
	"hash/fnv"
	"time"
)

// 本文件：跨消息的纯函数。充血 Message 的展示行为见 model.go。

// TodayKey 返回 now 当天的日期键 "2006-01-02"。
func TodayKey(now time.Time, loc *time.Location) string {
	return now.In(loc).Format("2006-01-02")
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// AvatarColor 按标题与 ID 的 FNV 哈希生成确定性浅色（0xRRGGBB）。
func AvatarColor(title string, id int64) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(title + "#" + itoa(id)))
	v := h.Sum32()
	r := 0x80 + int((v>>16)&0x7f)
	g := 0x80 + int((v>>8)&0x7f)
	b := 0x80 + int(v&0x7f)
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
