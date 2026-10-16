package balancer

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeStore struct {
	rotation Rotation
	native   NativeWeight
	smooth   SmoothWeights
	saved    string
}

func (f *fakeStore) LoadRotation(context.Context, uuid.UUID) (Rotation, error) {
	return f.rotation, nil
}
func (f *fakeStore) SaveRotation(_ context.Context, _ uuid.UUID, st Rotation) error {
	f.rotation, f.saved = st, "rotation"
	return nil
}

func (f *fakeStore) LoadNativeWeight(context.Context, uuid.UUID) (NativeWeight, error) {
	return f.native, nil
}
func (f *fakeStore) SaveNativeWeight(_ context.Context, _ uuid.UUID, st NativeWeight) error {
	f.native, f.saved = st, "native"
	return nil
}

func (f *fakeStore) LoadSmoothWeights(context.Context, uuid.UUID) (SmoothWeights, error) {
	return f.smooth, nil
}
func (f *fakeStore) SaveSmoothWeights(_ context.Context, _ uuid.UUID, st SmoothWeights) error {
	f.smooth, f.saved = st, "smooth"
	return nil
}

// Неизвестное имя не должно валить проход: CHECK в миграции посторонних значений не
// пустит, а падать из-за настройки нельзя.
func TestLoad_UnknownStrategyFallsBackToLeastLoaded(t *testing.T) {
	b, save, err := Load(context.Background(), "nonsense", &fakeStore{}, uuid.New())
	if err != nil {
		t.Fatalf("неизвестная стратегия не должна давать ошибку: %v", err)
	}
	if _, ok := b.(*leastLoaded); !ok {
		t.Fatalf("ожидался least_loaded, got %T", b)
	}
	if err := save(context.Background()); err != nil {
		t.Fatalf("save у стратегии без состояния — no-op: %v", err)
	}
}

// Каждая стратегия сохраняется в СВОЮ таблицу: замыкание берётся из той же ветки, что
// и загрузка, поэтому разъехаться они не могут.
func TestLoad_SavesIntoOwnStore(t *testing.T) {
	for strategy, want := range map[string]string{
		RoundRobin:               "rotation",
		WeightedRoundRobin:       "native",
		SmoothWeightedRoundRobin: "smooth",
	} {
		store := &fakeStore{smooth: SmoothWeights{}}
		b, save, err := Load(context.Background(), strategy, store, uuid.New())
		if err != nil {
			t.Fatalf("%s: %v", strategy, err)
		}
		b.Record(dev("A", 1, 10, 0))
		if err := save(context.Background()); err != nil {
			t.Fatalf("%s: save: %v", strategy, err)
		}
		if store.saved != want {
			t.Fatalf("%s должна сохраняться в %s, записалось в %q", strategy, want, store.saved)
		}
	}
}

// Нулевая map читается как пустая, но пишется паникой — Load обязан её доинициализировать.
func TestLoad_SmoothHandlesNilState(t *testing.T) {
	b, _, err := Load(context.Background(), SmoothWeightedRoundRobin, &fakeStore{smooth: nil}, uuid.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	b.Record(dev("A", 1, 10, 0)) // паника здесь означала бы незакрытый nil-случай
}
