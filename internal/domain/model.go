package domain

import "time"

const MaxStableMoistureContent = 20.0

// 风险等级
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// 风险等级排序权重，越大风险越高
func RiskRank(level RiskLevel) (int, bool) {
	switch level {
	case RiskLow:
		return 0, true
	case RiskMedium:
		return 1, true
	case RiskHigh:
		return 2, true
	default:
		return 0, false
	}
}

// 器物状态
type ArtifactStatus string

const (
	StatusPending     ArtifactStatus = "pending"
	StatusAssigned    ArtifactStatus = "assigned"
	StatusStabilizing ArtifactStatus = "stabilizing"
	StatusRegular     ArtifactStatus = "regular"
)

// 器物材质
type Material string

const (
	MaterialCeramic Material = "ceramic"
	MaterialGlass   Material = "glass"
	MaterialMetal   Material = "metal"
	MaterialOrganic Material = "organic"
)

// 容器材质
type ContainerMaterial string

const (
	ContainerMaterialPlastic ContainerMaterial = "plastic"
	ContainerMaterialGlass   ContainerMaterial = "glass"
	ContainerMaterialMetal   ContainerMaterial = "metal"
	ContainerMaterialCeramic ContainerMaterial = "ceramic"
)

// 材质兼容性：塑料容器兼容所有材质；玻璃容器兼容玻璃和陶瓷；金属容器仅兼容金属；陶瓷容器仅兼容陶瓷
func IsMaterialCompatible(artifactMaterial Material, containerMaterial ContainerMaterial) bool {
	switch containerMaterial {
	case ContainerMaterialPlastic:
		return true
	case ContainerMaterialGlass:
		return artifactMaterial == MaterialGlass || artifactMaterial == MaterialCeramic
	case ContainerMaterialMetal:
		return artifactMaterial == MaterialMetal
	case ContainerMaterialCeramic:
		return artifactMaterial == MaterialCeramic
	default:
		return false
	}
}

func IsValidMaterial(material Material) bool {
	switch material {
	case MaterialCeramic, MaterialGlass, MaterialMetal, MaterialOrganic:
		return true
	default:
		return false
	}
}

func IsValidContainerMaterial(material ContainerMaterial) bool {
	switch material {
	case ContainerMaterialPlastic, ContainerMaterialGlass, ContainerMaterialMetal, ContainerMaterialCeramic:
		return true
	default:
		return false
	}
}

// 器物
type Artifact struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	Material             Material       `json:"material"`
	BatchID              string         `json:"batch_id"`
	RiskLevel            RiskLevel      `json:"risk_level"`
	Status               ArtifactStatus `json:"status"`
	ContainerID          string         `json:"container_id"`
	DivedAt              time.Time      `json:"dived_at"`
	CreatedAt            time.Time      `json:"created_at"`
	ConsecutiveGoodCount int            `json:"consecutive_good_count"`
	LatestObservationAt  *time.Time     `json:"latest_observation_at"`
}

// 出水批次
type Batch struct {
	ID          string    `json:"id"`
	DivedAt     time.Time `json:"dived_at"`
	Location    string    `json:"location"`
	Description string    `json:"description"`
}

// 保湿容器
type Container struct {
	ID           string            `json:"id"`
	Material     ContainerMaterial `json:"material"`
	Capacity     int               `json:"capacity"`
	CurrentCount int               `json:"current_count"`
	WarehouseID  string            `json:"warehouse_id"`
}

// 库房
type Warehouse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TotalSlots int    `json:"total_slots"`
	UsedSlots  int    `json:"used_slots"`
}

// 交接记录
type HandoverRecord struct {
	ID              string    `json:"id"`
	ContainerID     string    `json:"container_id"`
	FromWarehouseID string    `json:"from_warehouse_id"`
	ToWarehouseID   string    `json:"to_warehouse_id"`
	HandoverAt      time.Time `json:"handover_at"`
	Operator        string    `json:"operator"`
}

// 稳定化观察
type Observation struct {
	ID              string    `json:"id"`
	ArtifactID      string    `json:"artifact_id"`
	RecordedAt      time.Time `json:"recorded_at"`
	MoistureContent float64   `json:"moisture_content"`
	IsAbnormal      bool      `json:"is_abnormal"`
	Note            string    `json:"note"`
}
