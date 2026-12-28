package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const prefAutoUpdateHours = "auto_update_hours"

func (a *App) initAutoUpdate() {
	if hours := a.AutoUpdateHours(); hours > 0 {
		a.restartAutoUpdate(hours)
	}
}

func (a *App) AutoUpdateHours() int {
	val, ok := a.Pref(prefAutoUpdateHours)
	if !ok {
		return 0
	}
	hours, err := strconv.Atoi(val)
	if err != nil || hours < 0 {
		return 0
	}
	return hours
}

func (a *App) SetAutoUpdateHours(hours int) error {
	if hours < 0 {
		hours = 0
	}
	if err := a.SetPref(prefAutoUpdateHours, strconv.Itoa(hours)); err != nil {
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

func (a *App) stopAutoUpdate() {
	a.autoUpdateMu.Lock()
	cancel := a.autoUpdateStop
	a.autoUpdateStop = nil
	a.autoUpdateMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) restartAutoUpdate(hours int) {
	a.autoUpdateMu.Lock()
	if a.autoUpdateStop != nil {
		a.autoUpdateStop()
		a.autoUpdateStop = nil
	}
	if hours <= 0 {
		a.autoUpdateMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.autoUpdateStop = cancel
	a.autoUpdateMu.Unlock()

	go func() {
		ticker := time.NewTicker(time.Duration(hours) * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.refreshRemoteSubscriptions()
			}
		}
	}()
}

func (a *App) refreshRemoteSubscriptions() {
	details, err := a.SubscriptionDetails()
	if err != nil {
		a.logger.Warn("自动更新读取订阅列表失败: " + err.Error())
		return
	}
	updated := 0
	for id, detail := range details {
		lower := strings.ToLower(strings.TrimSpace(detail.Source))
		if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
			continue
		}
		if _, err := a.RefreshSubscription(id); err != nil {
			a.logger.Warn(fmt.Sprintf("自动更新订阅「%s」失败: %v", id, err))
		} else {
			updated++
		}
	}
	if updated > 0 {
		a.logger.Info(fmt.Sprintf("已自动更新 %d 个远程订阅", updated))
	}
}
