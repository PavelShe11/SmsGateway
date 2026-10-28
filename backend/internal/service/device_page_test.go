package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type pageRepo struct {
	DeviceRepository
	status, search, countSearch string
	limit, offset               int32
}

func (r *pageRepo) FindPage(_ context.Context, _ uuid.UUID, status, search string, limit, offset int32) ([]*entity.Device, error) {
	r.status, r.search, r.limit, r.offset = status, search, limit, offset
	return []*entity.Device{{Name: "a"}}, nil
}

func (r *pageRepo) CountByStatus(_ context.Context, _ uuid.UUID, search string) (entity.DeviceCounts, error) {
	r.countSearch = search
	return entity.DeviceCounts{All: 7}, nil
}

// Номер страницы переводится в смещение, а поиск доходит и до строк, и до счётчиков.
func TestDeviceService_ListDevicesPage(t *testing.T) {
	repo := &pageRepo{}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Log: zap.NewNop()})

	page, err := svc.ListDevicesPage(context.Background(), uuid.New(), "online", "pix", 3, 15)
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if repo.limit != 15 || repo.offset != 30 || repo.status != "online" || repo.search != "pix" || repo.countSearch != "pix" {
		t.Fatalf("repo got limit=%d offset=%d status=%q search=%q countSearch=%q", repo.limit, repo.offset, repo.status, repo.search, repo.countSearch)
	}
	if len(page.Devices) != 1 || page.Counts.All != 7 {
		t.Fatalf("page = %+v", page)
	}
}
