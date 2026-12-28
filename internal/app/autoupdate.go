package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const prefAutoUpdateHours = "auto_update_hours"

func (a *SubscriptionService) initAutoUpdate() {
	if hours := a.AutoUpdateHours(); hours > 0 {
		a.restartAutoUpdate(hours)
	}
}

func (a *SubscriptionService) AutoUpdateHours() int {
	val, ok := a.prefs.Pref(prefAutoUpdateHours)
	if !ok {
		return 0
	}
	hours, err := strconv.Atoi(val)
	if err != nil || hours > int((1<<63-1)/time.Hour) || hours < 0 {
		return 0
	}
	return hours
}

func (a *SubscriptionService) SetAutoUpdateHours(hours int) error {
	if hours > int((1<<63-1)/time.Hour) {
		return fmt.Errorf("invalid update interval")
	}
	if hours < 0 {
		hours = 0
	}
	if err := a.prefs.SetPref(prefAutoUpdateHours, strconv.Itoa(hours)); err != nil {
		return err
	}
	a.restartAutoUpdate(hours)
	if hours > 0 {
		a.logger.Info(fmt.Sprintf("已开启订阅自动更新（每 %d 小时）", hours))
	} else {
		a.logger.Info("已关闭订阅自动更新")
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

func (a *SubscriptionService) restartAutoUpdate(hours int) {
	a.autoUpdateMu.Lock()
	if a.autoUpdateStop != nil {
		a.autoUpdateStop()
		a.autoUpdateStop = nil
	}
	if a.stopped || hours <= 0 {
		a.autoUpdateMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.autoUpdateStop = cancel
	a.workers.Add(1)
	a.autoUpdateMu.Unlock()

	go func() {
		defer a.workers.Done()
		ticker := time.NewTicker(time.Duration(hours) * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.refreshRemoteSubscriptions(ctx)
			}
		}
	}()
}

func (a *SubscriptionService) refreshRemoteSubscriptions(ctx context.Context) {
	details, err := a.SubscriptionDetails()
	if err != nil {
		a.logger.Warn("自动更新读取订阅列表失败: " + err.Error())
		return
	}
	updated := 0
	for id, detail := range details {
		if ctx.Err() != nil {
			return
		}
		lower := strings.ToLower(strings.TrimSpace(detail.Source))
		if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
			continue
		}
		if _, err := a.subscribe(ctx, id, detail.Source); err != nil {
			a.logger.Warn(fmt.Sprintf("自动更新订阅「%s」失败: %v", id, err))
		} else {
			updated++
		}
	}
	if updated > 0 {
		a.logger.Info(fmt.Sprintf("已自动更新 %d 个远程订阅", updated))
	}
}
