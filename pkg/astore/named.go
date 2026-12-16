package astore

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	"golang.org/x/sync/singleflight"
)

// LookupFunc confirms one key against the source when the snapshot does not
// hold it. It reports ErrNotFound (or a configured equivalent) for a row that
// genuinely does not exist.
type LookupFunc[T any] func(ctx context.Context, key string) (*T, error)

// NamedConfig configures a Named store.
type NamedConfig[T any] struct {
	// Options are shared with Store.
	Options
	// Load fetches the full list. It is required.
	Load func(ctx context.Context) ([]*T, error)
	// Key derives the lookup key for an entity. An empty key excludes it from
	// by-key lookup but keeps it in List.
	Key func(*T) string
	// Clone returns an isolated copy of an entity for mutation-safe readers
	// (GetClone, Filter, Find, Map). When nil, a shallow struct copy (*v) is used.
	Clone func(*T) *T
	// Lookup enables read-through for a key the snapshot does not hold. A nil
	// Lookup, or a non-positive TTL, disables it.
	Lookup LookupFunc[T]
	// NotFound is what GetE returns for a row that does not exist. It defaults
	// to ErrNotFound; a caller with its own sentinel can set it so errors.Is
	// keeps working for its consumers.
	NotFound error
	// IsNotFound recognizes the source's not-found error. It defaults to
	// errors.Is against NotFound and ErrNotFound.
	IsNotFound func(error) bool
}

// Named is a stale-while-revalidate cache over a keyed list of entities.
//
// The list is loaded as one immutable snapshot, which serves O(1) keyed lookups
// and full listings. A lookup for a key the snapshot does not hold can be
// confirmed against the source (see NamedConfig.Lookup): a snapshot describes
// one instant, and a row written after that instant is absent from it until the
// next refresh.
//
// A nil *Named is usable and answers "not found", which spares call sites a nil
// check for a dependency a deployment may omit.
type Named[T any] struct {
	store         *Store[*snapshot[T]]
	ttl           time.Duration
	key           func(*T) string
	clone         func(*T) *T
	lookup        LookupFunc[T]
	lookupTimeout time.Duration
	notFound      error
	isNotFound    func(error) bool
	sf            singleflight.Group
}

// snapshot is an immutable keyed view of a resource list.
type snapshot[T any] struct {
	byKey map[string]*T
	all   []*T
}

// absent marks "the source says this row does not exist" inside singleflight,
// where a nil value cannot mean success.
type absent struct{}

// NewNamed builds a Named store.
func NewNamed[T any](cfg NamedConfig[T]) *Named[T] {
	opts := cfg.Options.withDefaults()

	notFound := cfg.NotFound
	if notFound == nil {
		notFound = ErrNotFound
	}
	isNotFound := cfg.IsNotFound
	if isNotFound == nil {
		isNotFound = func(err error) bool {
			return errors.Is(err, notFound) || errors.Is(err, ErrNotFound)
		}
	}

	key := cfg.Key
	if key == nil {
		key = func(*T) string { return "" }
	}
	clone := cfg.Clone
	if clone == nil {
		clone = func(v *T) *T {
			if v == nil {
				return nil
			}
			cp := *v
			return &cp
		}
	}

	build := func(ctx context.Context) (*snapshot[T], error) {
		items, err := cfg.Load(ctx)
		if err != nil {
			return nil, err
		}
		byKey := make(map[string]*T, len(items))
		for _, item := range items {
			if item == nil {
				continue
			}
			if k := key(item); k != "" {
				byKey[k] = item
			}
		}
		return &snapshot[T]{byKey: byKey, all: items}, nil
	}

	return &Named[T]{
		store:         New(opts, build),
		ttl:           opts.TTL,
		key:           key,
		clone:         clone,
		lookup:        cfg.Lookup,
		lookupTimeout: opts.LookupTimeout,
		notFound:      notFound,
		isNotFound:    isNotFound,
	}
}

// Start loads the first snapshot if none is published yet, then refreshes it on
// the configured interval. It is idempotent.
func (n *Named[T]) Start(ctx context.Context) error {
	if n == nil {
		return nil
	}
	return n.store.Start(ctx)
}

// Refresh reloads the full list synchronously.
func (n *Named[T]) Refresh(ctx context.Context) error {
	if n == nil {
		return nil
	}
	return n.store.Refresh(ctx)
}

// Status reports when the snapshot was loaded and why the last refresh failed.
func (n *Named[T]) Status() (time.Time, error) {
	if n == nil {
		return time.Time{}, nil
	}
	return n.store.Status()
}

// Len returns the number of entities currently published in the snapshot without
// triggering a load.
func (n *Named[T]) Len() int {
	if n == nil {
		return 0
	}
	gen, ok := n.store.Current()
	if !ok || gen.Value == nil {
		return 0
	}
	return len(gen.Value.all)
}

// GetClone returns an isolated copy of the entity for name and whether it exists.
func (n *Named[T]) GetClone(ctx context.Context, name string) (*T, bool) {
	item, err := n.GetCloneE(ctx, name)
	if err != nil || item == nil {
		return nil, false
	}
	return item, true
}

// GetCloneE is GetE returning an isolated copy produced by NamedConfig.Clone
// (or a shallow struct copy when Clone is nil).
func (n *Named[T]) GetCloneE(ctx context.Context, name string) (*T, error) {
	item, err := n.GetE(ctx, name)
	if err != nil || item == nil {
		return nil, err
	}
	return n.clone(item), nil
}

// Filter returns cloned copies of all cached entities matching pred (or all
// entities when pred is nil).
func (n *Named[T]) Filter(ctx context.Context, pred func(*T) bool) []*T {
	items, _ := n.FilterE(ctx, pred)
	return items
}

// FilterE is Filter with the snapshot load error preserved.
func (n *Named[T]) FilterE(ctx context.Context, pred func(*T) bool) ([]*T, error) {
	items, err := n.ListE(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*T, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if pred == nil || pred(item) {
			out = append(out, n.clone(item))
		}
	}
	return out, nil
}

// Find returns a cloned copy of the first cached entity matching pred.
func (n *Named[T]) Find(ctx context.Context, pred func(*T) bool) (*T, bool) {
	item, err := n.FindE(ctx, pred)
	if err != nil || item == nil {
		return nil, false
	}
	return item, true
}

// FindE is Find with the snapshot load error preserved. It returns (nil, nil)
// when the snapshot is loaded but no entity matches pred.
func (n *Named[T]) FindE(ctx context.Context, pred func(*T) bool) (*T, error) {
	items, err := n.ListE(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		if pred == nil || pred(item) {
			return n.clone(item), nil
		}
	}
	return nil, nil
}

// Map returns a freshly allocated map of cloned entities keyed by NamedConfig.Key
// matching pred (or all keyed entities when pred is nil).
func (n *Named[T]) Map(ctx context.Context, pred func(*T) bool) map[string]*T {
	m, _ := n.MapE(ctx, pred)
	return m
}

// MapE is Map with the snapshot load error preserved.
func (n *Named[T]) MapE(ctx context.Context, pred func(*T) bool) (map[string]*T, error) {
	if n == nil {
		return nil, nil
	}
	gen, err := n.store.LoadE(ctx)
	if err != nil {
		slog.WarnContext(ctx, "astore: snapshot load failed", "store", n.store.opts.Name, "error", err)
		return nil, err
	}
	if gen.Value == nil {
		return map[string]*T{}, nil
	}
	out := make(map[string]*T, len(gen.Value.byKey))
	for k, item := range gen.Value.byKey {
		if item == nil {
			continue
		}
		if pred == nil || pred(item) {
			out[k] = n.clone(item)
		}
	}
	return out, nil
}

// Get returns the entity for name and whether it exists.
func (n *Named[T]) Get(ctx context.Context, name string) (*T, bool) {
	item, err := n.GetE(ctx, name)
	if err != nil || item == nil {
		return nil, false
	}
	return item, true
}

// GetE is Get with the failure preserved: a row that does not exist reports the
// configured NotFound sentinel, and a read that failed reports its error.
func (n *Named[T]) GetE(ctx context.Context, name string) (*T, error) {
	if n == nil {
		return nil, ErrNotFound
	}

	gen, loadErr := n.store.LoadE(ctx)
	if loadErr == nil && gen.Value != nil {
		if item, ok := gen.Value.byKey[name]; ok {
			return item, nil
		}
	}

	if n.lookup == nil || n.ttl == 0 || name == "" {
		if loadErr != nil {
			return nil, loadErr
		}
		return nil, n.notFound
	}

	// A point read can still succeed when the full-list load failed; trying it
	// keeps a transient list error from failing a by-key read that would work.
	return n.lookupMissing(ctx, name)
}

// List returns all cached entities. The returned slice is shared and must not
// be modified; ListE returns the same slice with the load error preserved.
func (n *Named[T]) List(ctx context.Context) []*T {
	items, _ := n.ListE(ctx)
	return items
}

// ListE returns every cached entity, or the error that prevented a snapshot
// from being loaded at all.
func (n *Named[T]) ListE(ctx context.Context) ([]*T, error) {
	if n == nil {
		return nil, nil
	}
	gen, err := n.store.LoadE(ctx)
	if err != nil {
		slog.WarnContext(ctx, "astore: snapshot load failed", "store", n.store.opts.Name, "error", err)
		return nil, err
	}
	if gen.Value == nil {
		return nil, nil
	}
	return gen.Value.all, nil
}

// Merge adds or replaces one entity without making the rest of the snapshot
// look fresher than it is.
//
// It is what read-through uses. The merge is a copy-on-write publish guarded by
// a compare-and-swap, so a concurrent full refresh is never overwritten with
// data derived from the generation it replaced; Merge may therefore retry, and
// n.key must stay pure.
func (n *Named[T]) Merge(item *T) {
	if n == nil || item == nil {
		return
	}
	for {
		old := n.store.currentPtr()
		if old == nil || old.Value == nil {
			// A cache that has never loaded has nothing to merge into: filling
			// it from one key would turn the next List into a one-item answer.
			return
		}
		next := old.Value.with(item, n.key)
		if next == old.Value {
			return
		}
		if n.store.publish(old, &Generation[*snapshot[T]]{Value: next, LoadedAt: old.LoadedAt}) {
			return
		}
	}
}

// with returns a copy of s that also holds item.
//
// Copy-on-write is not an optimisation here but the correctness argument: Get
// and List read a snapshot without a lock, so writing into the shared map or
// appending to the shared slice would race with every reader alive at that
// moment. A reader holding the old pointer keeps seeing the old view, which is
// the view it asked for.
//
// An item already present in the list is replaced rather than appended: a full
// refresh may have brought the same row in between the miss and the lookup, and
// List must not show it twice.
func (s *snapshot[T]) with(item *T, key func(*T) string) *snapshot[T] {
	k := key(item)
	if k == "" {
		return s
	}

	byKey := make(map[string]*T, len(s.byKey)+1)
	maps.Copy(byKey, s.byKey)
	byKey[k] = item

	all := make([]*T, len(s.all), len(s.all)+1)
	copy(all, s.all)
	for i, it := range all {
		if it != nil && key(it) == k {
			all[i] = item
			return &snapshot[T]{byKey: byKey, all: all}
		}
	}
	return &snapshot[T]{byKey: byKey, all: append(all, item)}
}

// Delete removes one entity by key from the current snapshot without making the
// rest of the snapshot look fresher than it is. Like Merge, it uses copy-on-write
// CAS so a concurrent full refresh is never overwritten.
func (n *Named[T]) Delete(key string) {
	if n == nil || key == "" {
		return
	}
	for {
		old := n.store.currentPtr()
		if old == nil || old.Value == nil {
			return
		}
		if _, ok := old.Value.byKey[key]; !ok {
			return
		}
		next := old.Value.without(key, n.key)
		if n.store.publish(old, &Generation[*snapshot[T]]{Value: next, LoadedAt: old.LoadedAt}) {
			return
		}
	}
}

func (s *snapshot[T]) without(target string, key func(*T) string) *snapshot[T] {
	byKey := make(map[string]*T, len(s.byKey))
	for k, v := range s.byKey {
		if k != target {
			byKey[k] = v
		}
	}
	all := make([]*T, 0, len(s.all))
	for _, it := range s.all {
		if it != nil && key(it) == target {
			continue
		}
		all = append(all, it)
	}
	return &snapshot[T]{byKey: byKey, all: all}
}

// LoadPaged builds a full-list Loader suitable for NamedConfig.Load by repeatedly
// calling fetch(ctx, offset, limit) until a page returns fewer than pageSize items.
// It keeps astore storage-agnostic while avoiding unbounded single-query scans on
// large tables.
func LoadPaged[T any](pageSize int, fetch func(ctx context.Context, offset, limit int) ([]*T, error)) func(context.Context) ([]*T, error) {
	if pageSize <= 0 {
		pageSize = 1000
	}
	return func(ctx context.Context) ([]*T, error) {
		var (
			all    []*T
			offset int
		)
		for {
			page, err := fetch(ctx, offset, pageSize)
			if err != nil {
				return nil, err
			}
			all = append(all, page...)
			if len(page) < pageSize {
				break
			}
			offset += pageSize
		}
		return all, nil
	}
}

// lookupMissing asks the source for one row and merges what it finds.
func (n *Named[T]) lookupMissing(ctx context.Context, name string) (*T, error) {
	// One query per key at a time. Polling for a row that does not exist yet is
	// a normal shape here (a caller retrying until a peer's write lands), and
	// every one of those requests would otherwise ask the same question.
	//
	// The query is detached from this caller's cancellation but still bounded:
	// its answer is shared with waiters that did not cancel, and one abandoned
	// request must not turn their hit into a miss.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), n.lookupTimeout)
	defer cancel()

	v, err, _ := n.sf.Do(name, func() (any, error) {
		item, err := n.lookup(ctx, name)
		if err != nil {
			if n.isNotFound(err) {
				return absent{}, nil
			}
			return nil, err
		}
		if item == nil {
			return absent{}, nil
		}
		// Best effort: a concurrent full refresh may replace this snapshot.
		// Correctness does not depend on the merge surviving — the next miss
		// reads the source again — it only saves the following reader a query.
		n.Merge(item)
		return item, nil
	})
	if err != nil {
		slog.WarnContext(ctx, "astore: read-through failed", "store", n.store.opts.Name, "key", name, "error", err)
		return nil, err
	}
	if _, ok := v.(absent); ok {
		return nil, n.notFound
	}
	item, _ := v.(*T)
	if item == nil {
		return nil, n.notFound
	}
	return item, nil
}
