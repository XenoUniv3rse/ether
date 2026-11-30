package usenet

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	queryPerfCounter = kernel32.NewProc("QueryPerformanceCounter")
	queryPerfFreq    = kernel32.NewProc("QueryPerformanceFrequency")
	perfFreq         = sync.OnceValue(func() int64 {
		if queryPerfFreq.Find() != nil || queryPerfCounter.Find() != nil {
			return 0
		}
		var f int64
		if r, _, _ := queryPerfFreq.Call(uintptr(unsafe.Pointer(&f))); r == 0 || f <= 0 {
			return 0
		}
		return f
	})
	speedClockOrigin = time.Now()
)

// speedTransferTime is a high-resolution monotonic clock. A buffered BODY can
// start and end on the same Go timer tick, so the speed test reads the
// performance counter, which every supported Windows version exports from
// kernel32, and falls back to Go's monotonic clock if it is unavailable.
func speedTransferTime() time.Duration {
	freq := perfFreq()
	if freq == 0 {
		return time.Since(speedClockOrigin)
	}
	var ticks int64
	if r, _, _ := queryPerfCounter.Call(uintptr(unsafe.Pointer(&ticks))); r == 0 {
		return time.Since(speedClockOrigin)
	}
	sec := ticks / freq
	return time.Duration(sec)*time.Second + time.Duration((ticks%freq)*int64(time.Second)/freq)
}
