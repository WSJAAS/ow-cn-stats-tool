package desktop

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"testing"
)

// Windows can continue using the MSG after it has called back into Go.
// Force stack growth and reclamation while DispatchMessage is on the stack.
func useStack(depth int) int {
	var frame [8192]byte
	frame[depth] = byte(depth)
	sum := 0
	if depth > 0 {
		sum = useStack(depth - 1)
	}
	runtime.KeepAlive(&frame)
	return int(frame[depth]) + sum
}

func TestWin32CallbackStack(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		for i := 0; i < 4; i++ {
			if err := onUI(a, func() error {
				if useStack(32) != 528 {
					return fmt.Errorf("callback stack corrupted")
				}
				debug.FreeOSMemory()
				return nil
			}); err != nil {
				return err
			}
		}
		return onUI(a, func() error { return nativeClick(a.main.(*nativeUI), "settings") })
	})
}
