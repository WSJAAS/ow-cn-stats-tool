// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"math"
	"time"
	"unsafe"
)

// All transitions use elapsed time on the window thread. A missed frame
// advances to the current position; no work is scheduled while at rest.
const miniTransition = 167 * time.Millisecond

type miniScene struct {
	player, mode, role string
	matches            [miniMatchCount]string
}

type miniFrame struct {
	slider, reveal float64
	highlight      [3]float64
}

type miniMotion struct {
	scene    miniScene
	started  time.Time
	from, to miniFrame
	armed    bool
}

func clientAnimationsEnabled() bool {
	var enabled int32
	return first(user.NewProc("SystemParametersInfoW").Call(0x1042, 0, uintptr(unsafe.Pointer(&enabled)), 0)) != 0 && enabled != 0
}

func (m *miniMotion) sample(now time.Time) (miniFrame, bool) {
	t := float64(now.Sub(m.started)) / float64(miniTransition)
	if t >= 1 || m.started.IsZero() {
		return m.to, false
	}
	p := 1 - math.Pow(1-max(0, t), 3)
	blend := func(a, b float64) float64 { return a + (b-a)*p }
	f := miniFrame{slider: blend(m.from.slider, m.to.slider), reveal: blend(m.from.reveal, 1)}
	for i := range f.highlight {
		f.highlight[i] = blend(m.from.highlight[i], m.to.highlight[i])
	}
	return f, true
}

func (m *miniMotion) frame(now time.Time, scene miniScene, enabled bool) (miniFrame, bool) {
	if scene != m.scene || m.started.IsZero() {
		// Retarget a rapid second click from the last interpolated position.
		m.from, _ = m.sample(now)
		m.to = miniFrame{reveal: 1}
		if scene.mode == "leisure" {
			m.to.slider = 1
		}
		for i, key := range roleKeys {
			if key == scene.role {
				m.to.highlight[i] = 1
			}
		}
		if m.started.IsZero() {
			m.from = m.to
		}
		// Network and archive responses replace the text immediately. Only
		// an explicit mode or role change animates the visible rows.
		m.from.reveal = 1
		if !m.started.IsZero() && (m.scene.role != scene.role || m.scene.mode != scene.mode) {
			m.from.reveal = 0
		}
		m.scene, m.started = scene, now
	}
	if !enabled {
		m.started = now.Add(-miniTransition)
		return m.to, false
	}
	return m.sample(now)
}

func (u *nativeUI) miniFrameFor(s miniScene) miniFrame {
	f, moving := u.motion.frame(time.Now(), s, u.animations)
	if moving != u.motion.armed {
		if moving {
			u.timer(motionTimer, 15)
		} else {
			u.timer(motionTimer, 0)
		}
		u.motion.armed = moving
	}
	return f
}

func (u *nativeUI) stopMotion() {
	if u.motion.armed {
		u.timer(motionTimer, 0)
	}
	u.motion = miniMotion{}
}

func mixMiniColor(a, b colorRef, p float64) colorRef {
	if p >= 1 {
		return b
	}
	if p <= 0 {
		return a
	}
	var result colorRef
	for shift := 0; shift < 24; shift += 8 {
		x, y := float64((a>>shift)&255), float64((b>>shift)&255)
		result |= colorRef(math.Round(x+(y-x)*p)) << shift
	}
	return result
}
