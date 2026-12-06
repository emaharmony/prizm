package v2

import (
	"sync"
	"time"
)

// Budget pause accounting: wall-clock (and iteration) budgets must not burn
// while the engine is blocked on an external human gate (FEEDBACK_PRE /
// FEEDBACK_POST approval or review). Otherwise a max_total_time that expires
// during a human wait turns every later phase into a hollow shell — exactly
// the 2026-12-05 BlipBop failure mode (runs gl-1796509466 / gl-1796514965).

// budgetClock accumulates wall-clock time spent actually running (excluding
// feedback-gate pauses). It is safe for concurrent use.
type budgetClock struct {
	mu        sync.Mutex
	running   bool
	startedAt time.Time
	elapsed   time.Duration
}

func newBudgetClock() *budgetClock { return &budgetClock{} }

// pause stops the clock (idempotent).
func (c *budgetClock) pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		c.elapsed += time.Since(c.startedAt)
		c.running = false
	}
}

// resume starts the clock again (idempotent).
func (c *budgetClock) resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running {
		c.startedAt = time.Now()
		c.running = true
	}
}

// activeDuration returns total running time.
func (c *budgetClock) activeDuration() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.elapsed
	if c.running {
		d += time.Since(c.startedAt)
	}
	return d
}

// remaining returns the time left before the deadline when measured against
// active (non-paused) time; zero deadline means unlimited.
func (c *budgetClock) remaining(budget time.Duration) time.Duration {
	if budget <= 0 {
		return 0
	}
	return budget - c.activeDuration()
}
