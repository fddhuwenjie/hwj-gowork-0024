package service_test

import (
	"errors"
	"testing"
	"time"

	"underwater-conservation/internal/domain"
	"underwater-conservation/internal/service"
	"underwater-conservation/internal/store"
)

func setupService(t *testing.T) (*service.Service, *store.MemoryStore) {
	t.Helper()
	st := store.NewMemoryStore()
	svc := service.New(st)
	return svc, st
}

func TestFullBusinessChain(t *testing.T) {
	svc, _ := setupService(t)

	// 创建库房、容器、批次
	wh, err := svc.CreateWarehouse("一号库房", 5)
	if err != nil {
		t.Fatal(err)
	}
	cont, err := svc.CreateContainer(domain.ContainerMaterialPlastic, 3, wh.ID)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := svc.CreateBatch(time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC), "南海", "宋代商船")
	if err != nil {
		t.Fatal(err)
	}

	// 入库器物
	art, err := svc.IngestArtifact("青花瓷盘", domain.MaterialCeramic, batch.ID, domain.RiskHigh)
	if err != nil {
		t.Fatal(err)
	}
	if art.Status != domain.StatusPending {
		t.Fatalf("期望状态 pending，实际 %s", art.Status)
	}

	// 分配容器
	err = svc.AssignContainer(art.ID, cont.ID)
	if err != nil {
		t.Fatal(err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.Status != domain.StatusAssigned {
		t.Fatalf("期望状态 assigned，实际 %s", art.Status)
	}
	if art.ContainerID != cont.ID {
		t.Fatalf("容器ID不匹配，期望 %s，实际 %s", cont.ID, art.ContainerID)
	}
	cont, _ = svc.GetContainer(cont.ID)
	if cont.CurrentCount != 1 {
		t.Fatalf("容器计数应为1，实际 %d", cont.CurrentCount)
	}

	// 三次正常观察
	baseTime := time.Date(2024, 2, 1, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		obsTime := baseTime.Add(time.Duration(i) * 24 * time.Hour)
		_, err = svc.AddObservation(art.ID, obsTime, 20.0-float64(i)*2, false, "正常")
		if err != nil {
			t.Fatalf("第 %d 次观察失败: %v", i+1, err)
		}
	}

	art, _ = svc.GetArtifact(art.ID)
	if art.Status != domain.StatusRegular {
		t.Fatalf("期望状态 regular，实际 %s", art.Status)
	}
	if art.ConsecutiveGoodCount != 3 {
		t.Fatalf("连续达标次数应为3，实际 %d", art.ConsecutiveGoodCount)
	}

	// 转段后禁止补写观察
	_, err = svc.AddObservation(art.ID, baseTime.Add(10*24*time.Hour), 10, false, "尝试补写")
	if !errors.Is(err, domain.ErrArtifactAlreadyRegular) {
		t.Fatalf("期望 ErrArtifactAlreadyRegular，实际 %v", err)
	}
}

func TestAssignContainerFailureStateUnchanged(t *testing.T) {
	svc, _ := setupService(t)

	wh, _ := svc.CreateWarehouse("库房", 5)
	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "遗址", "批次")
	art, _ := svc.IngestArtifact("陶瓷盘", domain.MaterialCeramic, batch.ID, domain.RiskMedium)

	// 容量不足：创建容量为0的容器（会被拒绝创建），改为容量为1并占满
	contSmall, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 1, wh.ID)
	art2, _ := svc.IngestArtifact("占位器物", domain.MaterialMetal, batch.ID, domain.RiskLow)
	err := svc.AssignContainer(art2.ID, contSmall.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 尝试分配满容器
	err = svc.AssignContainer(art.ID, contSmall.ID)
	if !errors.Is(err, domain.ErrCapacityExceeded) {
		t.Fatalf("期望容量不足错误，实际 %v", err)
	}
	artAfter, _ := svc.GetArtifact(art.ID)
	if artAfter.Status != domain.StatusPending {
		t.Fatalf("失败后状态应保持 pending，实际 %s", artAfter.Status)
	}
	contAfter, _ := svc.GetContainer(contSmall.ID)
	if contAfter.CurrentCount != 1 {
		t.Fatalf("容器计数不应变化，实际 %d", contAfter.CurrentCount)
	}

	// 材质不兼容：金属容器，陶瓷器物
	contMetal, _ := svc.CreateContainer(domain.ContainerMaterialMetal, 2, wh.ID)
	err = svc.AssignContainer(art.ID, contMetal.ID)
	if !errors.Is(err, domain.ErrMaterialIncompatible) {
		t.Fatalf("期望材质不兼容错误，实际 %v", err)
	}
	artAfter, _ = svc.GetArtifact(art.ID)
	if artAfter.Status != domain.StatusPending {
		t.Fatalf("失败后状态应保持 pending，实际 %s", artAfter.Status)
	}
	contAfter, _ = svc.GetContainer(contMetal.ID)
	if contAfter.CurrentCount != 0 {
		t.Fatalf("容器计数不应变化，实际 %d", contAfter.CurrentCount)
	}
}

func TestHandoverFailureStateUnchanged(t *testing.T) {
	svc, _ := setupService(t)

	wh1, _ := svc.CreateWarehouse("库房1", 2)
	wh2, _ := svc.CreateWarehouse("库房2", 1)
	cont, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 2, wh1.ID)

	// 填满 wh2
	_, err := svc.CreateContainer(domain.ContainerMaterialGlass, 1, wh2.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 尝试交接 cont 到 wh2，应失败
	err = svc.HandoverContainer(cont.ID, wh2.ID, "测试员")
	if !errors.Is(err, domain.ErrNoFreeSlot) {
		t.Fatalf("期望无空闲库位错误，实际 %v", err)
	}

	wh1After, _ := svc.GetWarehouse(wh1.ID)
	wh2After, _ := svc.GetWarehouse(wh2.ID)
	contAfter, _ := svc.GetContainer(cont.ID)
	if wh1After.UsedSlots != 1 {
		t.Fatalf("源库房库位不应变化，期望1，实际 %d", wh1After.UsedSlots)
	}
	if wh2After.UsedSlots != 1 {
		t.Fatalf("目标库房库位不应变化，期望1，实际 %d", wh2After.UsedSlots)
	}
	if contAfter.WarehouseID != wh1.ID {
		t.Fatalf("容器位置不应变化，期望 %s，实际 %s", wh1.ID, contAfter.WarehouseID)
	}
}

func TestCompositeConstraint(t *testing.T) {
	svc, _ := setupService(t)

	wh, _ := svc.CreateWarehouse("库房", 5)
	batch, _ := svc.CreateBatch(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), "遗址", "批次")
	art, _ := svc.IngestArtifact("陶瓷罐", domain.MaterialCeramic, batch.ID, domain.RiskMedium)

	// 兼容且容量足够 -> 成功
	contGood, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 2, wh.ID)
	err := svc.AssignContainer(art.ID, contGood.ID)
	if err != nil {
		t.Fatalf("正常分配失败: %v", err)
	}

	// 材质不兼容但容量足够 -> 失败
	art2, _ := svc.IngestArtifact("金属剑", domain.MaterialMetal, batch.ID, domain.RiskLow)
	contBadMaterial, _ := svc.CreateContainer(domain.ContainerMaterialCeramic, 2, wh.ID)
	err = svc.AssignContainer(art2.ID, contBadMaterial.ID)
	if !errors.Is(err, domain.ErrMaterialIncompatible) {
		t.Fatalf("期望材质不兼容，实际 %v", err)
	}

	// 材质兼容但容量不足 -> 失败
	art3, _ := svc.IngestArtifact("玻璃瓶", domain.MaterialGlass, batch.ID, domain.RiskLow)
	contSmall, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 1, wh.ID)
	art4, _ := svc.IngestArtifact("占位", domain.MaterialMetal, batch.ID, domain.RiskLow)
	if err := svc.AssignContainer(art4.ID, contSmall.ID); err != nil {
		t.Fatal(err)
	}
	err = svc.AssignContainer(art3.ID, contSmall.ID)
	if !errors.Is(err, domain.ErrCapacityExceeded) {
		t.Fatalf("期望容量不足，实际 %v", err)
	}

	// 验证成功分配的器物状态正确
	artAfter, _ := svc.GetArtifact(art.ID)
	if artAfter.Status != domain.StatusAssigned {
		t.Fatalf("期望已分配，实际 %s", artAfter.Status)
	}
}

func TestObservationRules(t *testing.T) {
	svc, _ := setupService(t)

	wh, _ := svc.CreateWarehouse("库房", 2)
	cont, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 2, wh.ID)
	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "遗址", "批次")
	art, _ := svc.IngestArtifact("陶片", domain.MaterialCeramic, batch.ID, domain.RiskHigh)
	_ = svc.AssignContainer(art.ID, cont.ID)

	base := time.Date(2024, 2, 1, 8, 0, 0, 0, time.UTC)

	// 第一次观察正常
	_, err := svc.AddObservation(art.ID, base, 20, false, "")
	if err != nil {
		t.Fatal(err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.Status != domain.StatusStabilizing {
		t.Fatalf("期望 stabilizing，实际 %s", art.Status)
	}
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("连续达标应为1，实际 %d", art.ConsecutiveGoodCount)
	}

	// 时间逆序失败
	_, err = svc.AddObservation(art.ID, base.Add(-time.Hour), 18, false, "")
	if !errors.Is(err, domain.ErrObservationTimeNotIncreasing) {
		t.Fatalf("期望时间逆序错误，实际 %v", err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("连续达标不应变化，实际 %d", art.ConsecutiveGoodCount)
	}
	// 失败的补录不得改变已确认的最新观察时间
	if art.LatestObservationAt == nil || !art.LatestObservationAt.Equal(base) {
		t.Fatalf("失败补录不应改变最新观察时间，期望 %v，实际 %v", base, art.LatestObservationAt)
	}

	// 异常观察重置计数
	_, err = svc.AddObservation(art.ID, base.Add(24*time.Hour), 22, true, "异常")
	if err != nil {
		t.Fatal(err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.ConsecutiveGoodCount != 0 {
		t.Fatalf("异常后连续达标应为0，实际 %d", art.ConsecutiveGoodCount)
	}

	// 再次正常观察计数恢复
	_, err = svc.AddObservation(art.ID, base.Add(48*time.Hour), 18, false, "")
	if err != nil {
		t.Fatal(err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("正常后计数应为1，实际 %d", art.ConsecutiveGoodCount)
	}
}

// TestFailedBackfillDoesNotPolluteObservations 复现并锁定回归：
// 先记一条较新的稳定化观察，之后补录更早的记录会因时间逆序被拒，
// 该失败补录不得改变已确认的最新观察时间，也不得让后续早于原始记录的观察通过。
// 连续多次失败补录同样不得累积污染。
func TestFailedBackfillDoesNotPolluteObservations(t *testing.T) {
	svc, _ := setupService(t)

	wh, _ := svc.CreateWarehouse("库房", 2)
	cont, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 2, wh.ID)
	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "遗址", "批次")
	art, _ := svc.IngestArtifact("陶片", domain.MaterialCeramic, batch.ID, domain.RiskHigh)
	_ = svc.AssignContainer(art.ID, cont.ID)

	// 原始记录：较新的稳定化观察，达标
	base := time.Date(2024, 2, 1, 8, 0, 0, 0, time.UTC)
	if _, err := svc.AddObservation(art.ID, base, 18, false, ""); err != nil {
		t.Fatal(err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("初始连续达标应为1，实际 %d", art.ConsecutiveGoodCount)
	}

	// 第一条失败补录：早于 base，应被拒
	if _, err := svc.AddObservation(art.ID, base.Add(-1*time.Hour), 18, false, ""); !errors.Is(err, domain.ErrObservationTimeNotIncreasing) {
		t.Fatalf("期望时间逆序错误，实际 %v", err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.LatestObservationAt == nil || !art.LatestObservationAt.Equal(base) {
		t.Fatalf("失败补录不得改变最新观察时间，期望 %v，实际 %v", base, art.LatestObservationAt)
	}
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("失败补录不得改变连续达标次数，期望1，实际 %d", art.ConsecutiveGoodCount)
	}

	// 第二条失败补录：仍早于原始记录，但晚于上一条被拒时间，必须同样被拒
	// （这正是原 bug 的暴露点：若最新观察时间被上一条失败补录污染为更早值，这里会错误通过）
	if _, err := svc.AddObservation(art.ID, base.Add(-30*time.Minute), 18, false, ""); !errors.Is(err, domain.ErrObservationTimeNotIncreasing) {
		t.Fatalf("早于原始记录的观察应被拒，实际 err=%v", err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.LatestObservationAt == nil || !art.LatestObservationAt.Equal(base) {
		t.Fatalf("连续失败补录不得污染最新观察时间，期望 %v，实际 %v", base, art.LatestObservationAt)
	}
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("连续失败补录不得污染连续达标次数，期望1，实际 %d", art.ConsecutiveGoodCount)
	}

	// 连续多次失败补录（时间逐步更早，且彼此逆序）也不得累积污染
	for i, d := range []time.Duration{-2 * time.Hour, -3 * time.Hour, -4 * time.Hour} {
		if _, err := svc.AddObservation(art.ID, base.Add(d), 18, false, ""); !errors.Is(err, domain.ErrObservationTimeNotIncreasing) {
			t.Fatalf("第 %d 条失败补录应被拒，实际 err=%v", i+3, err)
		}
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.LatestObservationAt == nil || !art.LatestObservationAt.Equal(base) {
		t.Fatalf("多次失败补录后最新观察时间应仍为原始记录，期望 %v，实际 %v", base, art.LatestObservationAt)
	}
	if art.ConsecutiveGoodCount != 1 {
		t.Fatalf("多次失败补录后连续达标次数应仍为1，实际 %d", art.ConsecutiveGoodCount)
	}

	// 失败补录后，合法的更晚观察仍应正常追加并累加计数
	if _, err := svc.AddObservation(art.ID, base.Add(24*time.Hour), 18, false, ""); err != nil {
		t.Fatalf("失败补录后合法观察不应失败: %v", err)
	}
	art, _ = svc.GetArtifact(art.ID)
	if art.ConsecutiveGoodCount != 2 {
		t.Fatalf("合法观察后连续达标应为2，实际 %d", art.ConsecutiveGoodCount)
	}
	if art.LatestObservationAt == nil || !art.LatestObservationAt.Equal(base.Add(24*time.Hour)) {
		t.Fatalf("合法观察后最新观察时间应更新，期望 %v，实际 %v", base.Add(24*time.Hour), art.LatestObservationAt)
	}
}

func TestPendingListSorting(t *testing.T) {
	svc, _ := setupService(t)

	// 创建批次，设置不同的出水时间
	batch1, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "遗址A", "批次1")
	batch2, _ := svc.CreateBatch(time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC), "遗址B", "批次2")
	batch3, _ := svc.CreateBatch(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), "遗址C", "批次3")

	// 创建器物：不同风险等级、出水时间、ID
	// art1: 高风险，批次1（1月1日），最早
	// art2: 高风险，批次3（1月15日），较晚
	// art3: 低风险，批次1（1月1日）
	// art4: 中风险，批次2（2月1日）
	// art5: 高风险，批次1（1月1日），但ID较大（通过创建顺序控制）
	_, _ = svc.IngestArtifact("器物1", domain.MaterialCeramic, batch1.ID, domain.RiskHigh)
	_, _ = svc.IngestArtifact("器物2", domain.MaterialCeramic, batch3.ID, domain.RiskHigh)
	_, _ = svc.IngestArtifact("器物3", domain.MaterialCeramic, batch1.ID, domain.RiskLow)
	_, _ = svc.IngestArtifact("器物4", domain.MaterialCeramic, batch2.ID, domain.RiskMedium)
	_, _ = svc.IngestArtifact("器物5", domain.MaterialCeramic, batch1.ID, domain.RiskHigh)

	list, err := svc.ListPendingArtifacts()
	if err != nil {
		t.Fatal(err)
	}

	if len(list) != 5 {
		t.Fatalf("期望5个待处理器物，实际 %d", len(list))
	}

	// 期望顺序：高风险按出水时间排序（art1, art5 同为1月1日，按ID升序），然后 art2（1月15日），然后中风险 art4，低风险 art3
	expectedIDs := []string{"art-1", "art-5", "art-2", "art-4", "art-3"}
	for i, a := range list {
		if a.ID != expectedIDs[i] {
			t.Fatalf("第 %d 位期望 %s，实际 %s", i+1, expectedIDs[i], a.ID)
		}
	}

	// 验证排序稳定性：art-1 和 art-5 风险、时间相同，ID 小者在前
	if list[0].ID != "art-1" || list[1].ID != "art-5" {
		t.Fatalf("相同风险和时间下应按ID升序，实际顺序: %s, %s", list[0].ID, list[1].ID)
	}
}

func TestMoistureThresholdParticipatesInStabilization(t *testing.T) {
	svc, _ := setupService(t)
	wh, _ := svc.CreateWarehouse("观察库房", 1)
	cont, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 1, wh.ID)
	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "测试遗址", "")
	art, _ := svc.IngestArtifact("木器", domain.MaterialOrganic, batch.ID, domain.RiskHigh)
	if err := svc.AssignContainer(art.ID, cont.ID); err != nil {
		t.Fatal(err)
	}

	base := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	for i, moisture := range []float64{18, 19, 21, 18, 19, 20} {
		obs, err := svc.AddObservation(art.ID, base.Add(time.Duration(i)*time.Hour), moisture, false, "")
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 && !obs.IsAbnormal {
			t.Fatal("含水率超过阈值时应记为异常观察")
		}
	}

	got, _ := svc.GetArtifact(art.ID)
	if got.Status != domain.StatusRegular || got.ConsecutiveGoodCount != 3 {
		t.Fatalf("超过阈值后应重新累计三次达标，实际状态 %s、次数 %d", got.Status, got.ConsecutiveGoodCount)
	}
}

func TestReturnedValuesDoNotExposeStoreState(t *testing.T) {
	svc, _ := setupService(t)
	wh, _ := svc.CreateWarehouse("隔离库房", 2)
	wh.UsedSlots = 99
	storedWarehouse, _ := svc.GetWarehouse(wh.ID)
	if storedWarehouse.UsedSlots != 0 {
		t.Fatalf("创建结果不应暴露内部库房状态，实际库位数 %d", storedWarehouse.UsedSlots)
	}

	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "测试遗址", "")
	art, _ := svc.IngestArtifact("瓷器", domain.MaterialCeramic, batch.ID, domain.RiskHigh)
	art.Status = domain.StatusRegular
	storedArtifact, _ := svc.GetArtifact(art.ID)
	if storedArtifact.Status != domain.StatusPending {
		t.Fatalf("创建结果不应暴露内部器物状态，实际 %s", storedArtifact.Status)
	}

	list, _ := svc.ListPendingArtifacts()
	list[0].RiskLevel = domain.RiskLow
	storedArtifact, _ = svc.GetArtifact(art.ID)
	if storedArtifact.RiskLevel != domain.RiskHigh {
		t.Fatalf("列表结果不应暴露内部器物状态，实际风险 %s", storedArtifact.RiskLevel)
	}
}

func TestPublicInputValidation(t *testing.T) {
	svc, _ := setupService(t)
	wh, _ := svc.CreateWarehouse("输入校验库房", 2)
	if _, err := svc.CreateContainer(domain.ContainerMaterial("paper"), 1, wh.ID); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("未知容器材质应返回 ErrInvalidInput，实际 %v", err)
	}
	if _, err := svc.CreateBatch(time.Now(), " ", ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("空遗址应返回 ErrInvalidInput，实际 %v", err)
	}

	batch, _ := svc.CreateBatch(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "测试遗址", "")
	if _, err := svc.IngestArtifact("器物", domain.Material("wood"), batch.ID, domain.RiskLow); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("未知器物材质应返回 ErrInvalidInput，实际 %v", err)
	}
	cont, _ := svc.CreateContainer(domain.ContainerMaterialPlastic, 1, wh.ID)
	art, _ := svc.IngestArtifact("木器", domain.MaterialOrganic, batch.ID, domain.RiskLow)
	_ = svc.AssignContainer(art.ID, cont.ID)
	if _, err := svc.AddObservation(art.ID, time.Time{}, 10, false, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("零时间观察应返回 ErrInvalidInput，实际 %v", err)
	}
	if err := svc.HandoverContainer(cont.ID, wh.ID, " "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("空操作人应返回 ErrInvalidInput，实际 %v", err)
	}
}
