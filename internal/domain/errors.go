package domain

import "errors"

var (
	ErrNotFound                     = errors.New("记录不存在")
	ErrInvalidInput                 = errors.New("无效输入")
	ErrCapacityExceeded             = errors.New("容器容量不足")
	ErrMaterialIncompatible        = errors.New("材质不兼容")
	ErrNoFreeSlot                   = errors.New("目标库房无空闲库位")
	ErrArtifactNotPending           = errors.New("器物状态不是待处理")
	ErrArtifactNotAssigned          = errors.New("器物未分配容器")
	ErrArtifactAlreadyRegular       = errors.New("器物已转入常规保管，不能补写早期观察")
	ErrObservationTimeNotIncreasing = errors.New("观察时间必须严格递增")
	ErrSameWarehouse                = errors.New("源库房与目标库房相同")
)
