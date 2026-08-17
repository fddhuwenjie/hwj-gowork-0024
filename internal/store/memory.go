package store

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"underwater-conservation/internal/domain"
)

func cloneArtifact(a *domain.Artifact) *domain.Artifact {
	copy := *a
	if a.LatestObservationAt != nil {
		latest := *a.LatestObservationAt
		copy.LatestObservationAt = &latest
	}
	return &copy
}

func cloneBatch(batch *domain.Batch) *domain.Batch {
	copy := *batch
	return &copy
}

func cloneContainer(container *domain.Container) *domain.Container {
	copy := *container
	return &copy
}

func cloneWarehouse(warehouse *domain.Warehouse) *domain.Warehouse {
	copy := *warehouse
	return &copy
}

func cloneObservation(observation *domain.Observation) *domain.Observation {
	copy := *observation
	return &copy
}

func hasRemainingContainerCapacity(container *domain.Container, warehouse *domain.Warehouse) bool {
	return container.CurrentCount+warehouse.UsedSlots < container.Capacity
}

type MemoryStore struct {
	mu sync.RWMutex

	artifacts    map[string]*domain.Artifact
	batches      map[string]*domain.Batch
	containers   map[string]*domain.Container
	warehouses   map[string]*domain.Warehouse
	handovers    []*domain.HandoverRecord
	observations map[string]*domain.Observation

	nextArtifactID    int
	nextBatchID       int
	nextContainerID   int
	nextWarehouseID   int
	nextHandoverID    int
	nextObservationID int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		artifacts:         make(map[string]*domain.Artifact),
		batches:           make(map[string]*domain.Batch),
		containers:        make(map[string]*domain.Container),
		warehouses:        make(map[string]*domain.Warehouse),
		handovers:         make([]*domain.HandoverRecord, 0),
		observations:      make(map[string]*domain.Observation),
		nextArtifactID:    1,
		nextBatchID:       1,
		nextContainerID:   1,
		nextWarehouseID:   1,
		nextHandoverID:    1,
		nextObservationID: 1,
	}
}

func (s *MemoryStore) CreateWarehouse(name string, totalSlots int) (*domain.Warehouse, error) {
	if name == "" || totalSlots <= 0 {
		return nil, domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	wh := &domain.Warehouse{
		ID:         fmt.Sprintf("wh-%d", s.nextWarehouseID),
		Name:       name,
		TotalSlots: totalSlots,
		UsedSlots:  0,
	}
	s.nextWarehouseID++
	s.warehouses[wh.ID] = wh
	return cloneWarehouse(wh), nil
}

func (s *MemoryStore) CreateContainer(material domain.ContainerMaterial, capacity int, warehouseID string) (*domain.Container, error) {
	if !domain.IsValidContainerMaterial(material) || capacity <= 0 || warehouseID == "" {
		return nil, domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	wh, ok := s.warehouses[warehouseID]
	if !ok {
		return nil, fmt.Errorf("%w: 库房 %s", domain.ErrNotFound, warehouseID)
	}
	if wh.UsedSlots >= wh.TotalSlots {
		return nil, domain.ErrNoFreeSlot
	}

	c := &domain.Container{
		ID:           fmt.Sprintf("cont-%d", s.nextContainerID),
		Material:     material,
		Capacity:     capacity,
		CurrentCount: 0,
		WarehouseID:  warehouseID,
	}
	s.nextContainerID++
	s.containers[c.ID] = c
	wh.UsedSlots++
	return cloneContainer(c), nil
}

func (s *MemoryStore) CreateBatch(divedAt time.Time, location, description string) (*domain.Batch, error) {
	if divedAt.IsZero() || strings.TrimSpace(location) == "" {
		return nil, domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	b := &domain.Batch{
		ID:          fmt.Sprintf("batch-%d", s.nextBatchID),
		DivedAt:     divedAt,
		Location:    location,
		Description: description,
	}
	s.nextBatchID++
	s.batches[b.ID] = b
	return cloneBatch(b), nil
}

func (s *MemoryStore) IngestArtifact(name string, material domain.Material, batchID string, riskLevel domain.RiskLevel) (*domain.Artifact, error) {
	if strings.TrimSpace(name) == "" || !domain.IsValidMaterial(material) || batchID == "" {
		return nil, domain.ErrInvalidInput
	}
	if _, ok := domain.RiskRank(riskLevel); !ok {
		return nil, domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	batch, ok := s.batches[batchID]
	if !ok {
		return nil, fmt.Errorf("%w: 批次 %s", domain.ErrNotFound, batchID)
	}

	a := &domain.Artifact{
		ID:                   fmt.Sprintf("art-%d", s.nextArtifactID),
		Name:                 name,
		Material:             material,
		BatchID:              batchID,
		RiskLevel:            riskLevel,
		Status:               domain.StatusPending,
		ContainerID:          "",
		DivedAt:              batch.DivedAt,
		CreatedAt:            time.Now(),
		ConsecutiveGoodCount: 0,
		LatestObservationAt:  nil,
	}
	s.nextArtifactID++
	s.artifacts[a.ID] = a
	return cloneArtifact(a), nil
}

func (s *MemoryStore) AssignContainer(artifactID, containerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	a, ok := s.artifacts[artifactID]
	if !ok {
		return fmt.Errorf("%w: 器物 %s", domain.ErrNotFound, artifactID)
	}
	if a.Status != domain.StatusPending {
		return domain.ErrArtifactNotPending
	}

	c, ok := s.containers[containerID]
	if !ok {
		return fmt.Errorf("%w: 容器 %s", domain.ErrNotFound, containerID)
	}
	if c.CurrentCount >= c.Capacity {
		return domain.ErrCapacityExceeded
	}
	if c.CurrentCount > 0 {
		warehouse := s.warehouses[c.WarehouseID]
		if !hasRemainingContainerCapacity(c, warehouse) {
			return domain.ErrCapacityExceeded
		}
	}
	if !domain.IsMaterialCompatible(a.Material, c.Material) {
		return domain.ErrMaterialIncompatible
	}

	a.Status = domain.StatusAssigned
	a.ContainerID = containerID
	c.CurrentCount++
	return nil
}

func (s *MemoryStore) HandoverContainer(containerID, toWarehouseID, operator string) error {
	if containerID == "" || toWarehouseID == "" || strings.TrimSpace(operator) == "" {
		return domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.containers[containerID]
	if !ok {
		return fmt.Errorf("%w: 容器 %s", domain.ErrNotFound, containerID)
	}

	fromWarehouse, ok := s.warehouses[c.WarehouseID]
	if !ok {
		return fmt.Errorf("%w: 源库房 %s", domain.ErrNotFound, c.WarehouseID)
	}

	toWarehouse, ok := s.warehouses[toWarehouseID]
	if !ok {
		return fmt.Errorf("%w: 目标库房 %s", domain.ErrNotFound, toWarehouseID)
	}

	if c.WarehouseID == toWarehouseID {
		return domain.ErrSameWarehouse
	}
	if toWarehouse.UsedSlots >= toWarehouse.TotalSlots {
		return domain.ErrNoFreeSlot
	}

	fromWarehouse.UsedSlots--
	toWarehouse.UsedSlots++
	c.WarehouseID = toWarehouseID

	rec := &domain.HandoverRecord{
		ID:              fmt.Sprintf("hand-%d", s.nextHandoverID),
		ContainerID:     containerID,
		FromWarehouseID: fromWarehouse.ID,
		ToWarehouseID:   toWarehouseID,
		HandoverAt:      time.Now(),
		Operator:        operator,
	}
	s.nextHandoverID++
	s.handovers = append(s.handovers, rec)
	return nil
}

func (s *MemoryStore) AddObservation(artifactID string, recordedAt time.Time, moistureContent float64, isAbnormal bool, note string) (*domain.Observation, error) {
	if artifactID == "" || recordedAt.IsZero() || moistureContent < 0 || math.IsNaN(moistureContent) || math.IsInf(moistureContent, 0) {
		return nil, domain.ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	a, ok := s.artifacts[artifactID]
	if !ok {
		return nil, fmt.Errorf("%w: 器物 %s", domain.ErrNotFound, artifactID)
	}
	if a.Status == domain.StatusRegular {
		return nil, domain.ErrArtifactAlreadyRegular
	}
	if a.Status == domain.StatusPending {
		return nil, domain.ErrArtifactNotAssigned
	}

	if a.LatestObservationAt != nil && !recordedAt.After(*a.LatestObservationAt) {
		return nil, domain.ErrObservationTimeNotIncreasing
	}

	observationAbnormal := isAbnormal || moistureContent > domain.MaxStableMoistureContent
	obs := &domain.Observation{
		ID:              fmt.Sprintf("obs-%d", s.nextObservationID),
		ArtifactID:      artifactID,
		RecordedAt:      recordedAt,
		MoistureContent: moistureContent,
		IsAbnormal:      observationAbnormal,
		Note:            note,
	}
	s.nextObservationID++
	s.observations[obs.ID] = obs

	a.LatestObservationAt = &recordedAt
	if a.Status == domain.StatusAssigned {
		a.Status = domain.StatusStabilizing
	}

	if observationAbnormal {
		a.ConsecutiveGoodCount = 0
	} else {
		a.ConsecutiveGoodCount++
		if a.ConsecutiveGoodCount >= 3 {
			a.Status = domain.StatusRegular
		}
	}

	return cloneObservation(obs), nil
}

func (s *MemoryStore) ListPendingArtifacts() ([]*domain.Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*domain.Artifact, 0)
	for _, a := range s.artifacts {
		if a.Status != domain.StatusRegular {
			result = append(result, cloneArtifact(a))
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		ai, aj := result[i], result[j]
		ri, _ := domain.RiskRank(ai.RiskLevel)
		rj, _ := domain.RiskRank(aj.RiskLevel)
		if ri != rj {
			return ri > rj // 高风险在前
		}
		if !ai.DivedAt.Equal(aj.DivedAt) {
			return ai.DivedAt.Before(aj.DivedAt) // 出水时间早的在前
		}
		return ai.ID < aj.ID // 编号升序
	})

	return result, nil
}

func (s *MemoryStore) GetArtifact(id string) (*domain.Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.artifacts[id]
	if !ok {
		return nil, fmt.Errorf("%w: 器物 %s", domain.ErrNotFound, id)
	}
	return cloneArtifact(a), nil
}

func (s *MemoryStore) GetContainer(id string) (*domain.Container, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.containers[id]
	if !ok {
		return nil, fmt.Errorf("%w: 容器 %s", domain.ErrNotFound, id)
	}
	return cloneContainer(c), nil
}

func (s *MemoryStore) GetWarehouse(id string) (*domain.Warehouse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	wh, ok := s.warehouses[id]
	if !ok {
		return nil, fmt.Errorf("%w: 库房 %s", domain.ErrNotFound, id)
	}
	return cloneWarehouse(wh), nil
}

func (s *MemoryStore) GetBatch(id string) (*domain.Batch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.batches[id]
	if !ok {
		return nil, fmt.Errorf("%w: 批次 %s", domain.ErrNotFound, id)
	}
	return cloneBatch(b), nil
}
