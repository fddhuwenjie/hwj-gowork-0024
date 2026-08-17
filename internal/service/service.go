package service

import (
	"time"

	"underwater-conservation/internal/domain"
	"underwater-conservation/internal/store"
)

type Service struct {
	store *store.MemoryStore
}

func New(store *store.MemoryStore) *Service {
	return &Service{store: store}
}

func (s *Service) CreateWarehouse(name string, totalSlots int) (*domain.Warehouse, error) {
	return s.store.CreateWarehouse(name, totalSlots)
}

func (s *Service) CreateContainer(material domain.ContainerMaterial, capacity int, warehouseID string) (*domain.Container, error) {
	return s.store.CreateContainer(material, capacity, warehouseID)
}

func (s *Service) CreateBatch(divedAt time.Time, location, description string) (*domain.Batch, error) {
	return s.store.CreateBatch(divedAt, location, description)
}

func (s *Service) IngestArtifact(name string, material domain.Material, batchID string, riskLevel domain.RiskLevel) (*domain.Artifact, error) {
	return s.store.IngestArtifact(name, material, batchID, riskLevel)
}

func (s *Service) AssignContainer(artifactID, containerID string) error {
	return s.store.AssignContainer(artifactID, containerID)
}

func (s *Service) HandoverContainer(containerID, toWarehouseID, operator string) error {
	return s.store.HandoverContainer(containerID, toWarehouseID, operator)
}

func (s *Service) AddObservation(artifactID string, recordedAt time.Time, moistureContent float64, isAbnormal bool, note string) (*domain.Observation, error) {
	return s.store.AddObservation(artifactID, recordedAt, moistureContent, isAbnormal, note)
}

func (s *Service) ListPendingArtifacts() ([]*domain.Artifact, error) {
	return s.store.ListPendingArtifacts()
}

func (s *Service) GetArtifact(id string) (*domain.Artifact, error) {
	return s.store.GetArtifact(id)
}

func (s *Service) GetContainer(id string) (*domain.Container, error) {
	return s.store.GetContainer(id)
}

func (s *Service) GetWarehouse(id string) (*domain.Warehouse, error) {
	return s.store.GetWarehouse(id)
}

func (s *Service) GetBatch(id string) (*domain.Batch, error) {
	return s.store.GetBatch(id)
}
