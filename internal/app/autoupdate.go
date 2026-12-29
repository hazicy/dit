package app

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (a *SubscriptionService) initAutoUpdate() {
	a.autoUpdateMu.Lock()
	if a.stopped || a.autoUpdateStop != nil {
		a.autoUpdateMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.autoUpdateStop = cancel
	a.workers.Add(1)
	a.autoUpdateMu.Unlock()

	go func() {
		defer a.workers.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		retryAfter := make(map[string]int64)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.refreshDueSubscriptions(ctx, retryAfter)
			}
		}
	}()
}

func (a *SubscriptionService) SetSubscriptionUpdateHours(id string, hours int) error {
	if hours > int((1<<63-1)/time.Hour) {
		return fmt.Errorf("invalid update interval")
	}
	if hours < 0 {
		hours = 0
	}
	if err := a.store.SetSubscriptionUpdateHours(id, hours); err != nil {
		return err
	}
	if hours > 0 {
		a.logger.Info(fmt.Sprintf("已开启订阅「%s」自动更新（每 %d 小时）", id, hours))
	} else {
		a.logger.Info(fmt.Sprintf("已关闭订阅「%s」自动更新", id))
	}
	return nil
}

func (a *SubscriptionService) stopAutoUpdate() {
	a.autoUpdateMu.Lock()
	a.stopped = true
	cancel := a.autoUpdateStop
	a.autoUpdateStop = nil
	a.autoUpdateMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.workers.Wait()
}

func (a *SubscriptionService) refreshDueSubscriptions(ctx context.Context, retryAfter map[string]int64) {
	details, err := a.SubscriptionDetails()
	if err != nil {
		a.logger.Warn("自动更新读取订阅列表失败: " + err.Error())
		return
	}
	now := time.Now().Unix()
	updated := 0
	for id, detail := range details {
		if ctx.Err() != nil {
			return
		}
		if detail.UpdateHours <= 0 {
			continue
		}
		if until, ok := retryAfter[id]; ok && now < until {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(detail.Source))
		if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
			continue
		}
		interval := int64(detail.UpdateHours) * 3600
		if detail.UpdatedAt > 0 && now-detail.UpdatedAt < interval {
			continue
		}
		if _, err := a.subscribe(ctx, id, detail.Source); err != nil {
			retryAfter[id] = now + 600
			a.logger.Warn(fmt.Sprintf("自动更新订阅「%s」失败: %v", id, err))
		} else {
			delete(retryAfter, id)
			updated++
		}
	}
	if updated > 0 {
		a.logger.Info(fmt.Sprintf("已自动更新 %d 个远程订阅", updated))
	}
}
