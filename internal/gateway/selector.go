package gateway

import (
	"math/rand"
	"sort"
	"sync"
	"time"
)

type cbState struct {
	failures  int
	openUntil time.Time
}

// Selector picks healthy bindings by priority (desc) and weight, with simple circuit breaking.
type Selector struct {
	mu       sync.Mutex
	breakers map[uint]*cbState
	cooldown time.Duration
}

func NewSelector(cooldown time.Duration) *Selector {
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	return &Selector{
		breakers: make(map[uint]*cbState),
		cooldown: cooldown,
	}
}

func (s *Selector) Select(bindings []CompiledBinding) (CompiledBinding, bool) {
	if len(bindings) == 0 {
		return CompiledBinding{}, false
	}

	healthy := make([]CompiledBinding, 0, len(bindings))
	for _, b := range bindings {
		if !s.isOpen(b.Upstream.ID) {
			healthy = append(healthy, b)
		}
	}
	if len(healthy) == 0 {
		healthy = append(healthy, bindings...)
	}

	sort.SliceStable(healthy, func(i, j int) bool {
		return healthy[i].Binding.Priority > healthy[j].Binding.Priority
	})

	topPriority := healthy[0].Binding.Priority
	tier := healthy[:0]
	totalWeight := 0
	for _, b := range healthy {
		if b.Binding.Priority != topPriority {
			break
		}
		w := b.Binding.Weight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
		tier = append(tier, b)
	}

	if len(tier) == 1 {
		return tier[0], true
	}
	r := rand.Intn(totalWeight)
	for _, b := range tier {
		w := b.Binding.Weight
		if w <= 0 {
			w = 1
		}
		r -= w
		if r < 0 {
			return b, true
		}
	}
	return tier[0], true
}

func (s *Selector) RecordSuccess(upstreamID uint) {
	s.mu.Lock()
	delete(s.breakers, upstreamID)
	s.mu.Unlock()
}

func (s *Selector) RecordFailure(upstreamID uint, threshold int) {
	if threshold <= 0 {
		threshold = 5
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.breakers[upstreamID]
	if !ok {
		st = &cbState{}
		s.breakers[upstreamID] = st
	}
	st.failures++
	if st.failures >= threshold {
		st.openUntil = time.Now().Add(s.cooldown)
		st.failures = 0
	}
}

func (s *Selector) isOpen(upstreamID uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.breakers[upstreamID]
	if !ok || st.openUntil.IsZero() {
		return false
	}
	if time.Now().After(st.openUntil) {
		st.openUntil = time.Time{}
		return false
	}
	return true
}
