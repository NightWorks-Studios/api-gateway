package gateway

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"api-gateway/internal/model"

	"gorm.io/gorm"
)

type RouterSnapshot struct {
	Version  int64
	LoadedAt time.Time
	Matcher  *PathMatcher
}

// SnapshotManager maintains a lock-free immutable RouterSnapshot via atomic.Pointer.
type SnapshotManager struct {
	db      *gorm.DB
	current atomic.Pointer[RouterSnapshot]
	version atomic.Int64
}

func NewSnapshotManager(db *gorm.DB) *SnapshotManager {
	m := &SnapshotManager{db: db}
	m.current.Store(&RouterSnapshot{
		Version:  0,
		LoadedAt: time.Now(),
		Matcher:  NewPathMatcher(),
	})
	return m
}

func (m *SnapshotManager) Current() *RouterSnapshot {
	return m.current.Load()
}

func (m *SnapshotManager) Reload(ctx context.Context) error {
	var upstreams []model.Upstream
	if err := m.db.WithContext(ctx).Where("status = ?", model.StatusEnabled).Find(&upstreams).Error; err != nil {
		return err
	}
	upstreamMap := make(map[uint]model.Upstream, len(upstreams))
	for _, u := range upstreams {
		upstreamMap[u.ID] = u
	}

	var routes []model.Route
	if err := m.db.WithContext(ctx).Where("status = ?", model.StatusEnabled).Find(&routes).Error; err != nil {
		return err
	}

	var bindings []model.RouteBinding
	if err := m.db.WithContext(ctx).Where("status = ?", model.StatusEnabled).Find(&bindings).Error; err != nil {
		return err
	}

	bindingsByRoute := make(map[uint][]CompiledBinding)
	for _, b := range bindings {
		u, ok := upstreamMap[b.UpstreamID]
		if !ok {
			continue
		}
		bindingsByRoute[b.RouteID] = append(bindingsByRoute[b.RouteID], CompiledBinding{
			Binding:  b,
			Upstream: u,
		})
	}

	matcher := NewPathMatcher()
	for _, r := range routes {
		methods := make(map[string]struct{}, len(r.Methods.Data))
		for _, method := range r.Methods.Data {
			methods[strings.ToUpper(strings.TrimSpace(method))] = struct{}{}
		}
		matcher.Add(&CompiledRoute{
			Route:    r,
			Bindings: bindingsByRoute[r.ID],
			Methods:  methods,
		})
	}

	snap := &RouterSnapshot{
		Version:  m.version.Add(1),
		LoadedAt: time.Now(),
		Matcher:  matcher,
	}
	m.current.Store(snap)
	return nil
}
