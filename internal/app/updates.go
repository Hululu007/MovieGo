package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const fallbackAppVersion = "0.1.2"

func currentAppVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return fallbackAppVersion
}

func updateStatusText(state, detail, progress string) string {
	switch state {
	case "checking":
		return T("正在检查更新…")
	case "latest":
		return T("已是最新版本")
	case "available":
		return fmt.Sprintf(T("发现新版本 %s"), detail)
	case "disabled":
		return T("当前版本未启用在线更新功能")
	case "downloading":
		if progress != "" {
			return fmt.Sprintf(T("正在下载新版本 %s…（%s）"), detail, progress)
		}
		return fmt.Sprintf(T("正在下载新版本 %s…"), detail)
	case "installing":
		return fmt.Sprintf(T("正在安装新版本 %s…"), detail)
	case "done":
		return T("新版本已安装，即将重启应用")
	case "error":
		return fmt.Sprintf(T("检查更新失败：%s"), detail)
	case "installError":
		return fmt.Sprintf(T("安装更新失败：%s"), detail)
	}
	return ""
}

// checkForUpdates asks the built-in update feed whether a newer version is
// available. An available update is downloaded and installed at once when
// automatic updates are enabled; otherwise it stays pending and the top bar
// shows the update prompt.
func (a *App) checkForUpdates() {
	if a.updateBusy.Peek() {
		return
	}
	c := a.ctx
	a.updateBusy.Set(true)
	a.updateState.Set("checking")
	a.updateDetail.Set("")
	a.updateProgress.Set("")
	a.updateAvail.Set("")
	a.pendingUpdate = nil
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				a.updateBusy.Set(false)
				if errors.Is(err, mygo.ErrUpdatesDisabled) {
					a.updateState.Set("disabled")
					a.updateDetail.Set("")
					return
				}
				a.updateState.Set("error")
				a.updateDetail.Set(friendlyError(err))
				return
			}
			if up == nil {
				a.updateBusy.Set(false)
				a.updateState.Set("latest")
				a.updateDetail.Set("")
				return
			}
			a.pendingUpdate = up
			a.updateAvail.Set(up.Version)
			a.updateDetail.Set(up.Version)
			a.updateState.Set("available")
			if a.autoUpdate.Peek() {
				a.installUpdate(up)
				return
			}
			a.updateBusy.Set(false)
		})
	}()
}

func (a *App) installPendingUpdate() {
	if a.pendingUpdate == nil {
		return
	}
	a.installUpdate(a.pendingUpdate)
}

func (a *App) installUpdate(up *mygo.Update) {
	if up == nil || a.updateBusy.Peek() && a.updateState.Peek() != "available" {
		return
	}
	c := a.ctx
	a.updateBusy.Set(true)
	a.updateState.Set("downloading")
	a.updateDetail.Set(up.Version)
	a.updateProgress.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		// The bridge service runs from the install directory (its jar, the
		// bundled runtime, and its working directory is the bridge folder).
		// Windows refuses to replace those files while it runs, so stop it
		// before installing; resume it if the install fails. Other systems
		// replace the files of a running app without stopping it.
		wasRunning := runtime.GOOS == "windows" && a.bridge != nil && a.bridge.IsRunning()
		a.pauseBridgeForUpdate()
		err := up.Install(ctx, func(downloaded, total int64) {
			if c == nil {
				return
			}
			msg := formatBytes(downloaded)
			if total > 0 {
				msg = formatBytes(downloaded) + " / " + formatBytes(total)
			}
			c.Post(func() {
				a.updateProgress.Set(msg)
				if a.updateState.Peek() == "downloading" {
					a.updateState.Set("downloading")
				}
			})
		})
		if c == nil {
			return
		}
		c.Post(func() {
			a.updateProgress.Set("")
			a.updateBusy.Set(false)
			if err != nil {
				a.updateState.Set("installError")
				a.updateDetail.Set(friendlyError(err))
				a.resumeBridgeAfterUpdate(wasRunning)
				return
			}
			a.pendingUpdate = nil
			a.updateState.Set("done")
			a.toast(T("新版本已安装，即将重启应用"))
			mygo.App.Relaunch()
			// If quitting is cancelled and the app keeps running, let the
			// bridge start again.
			c.After(3*time.Second, func() { a.resumeBridgeAfterUpdate(wasRunning) })
		})
	}()
}

// pauseBridgeForUpdate stops the bridge so its files can be replaced.
func (a *App) pauseBridgeForUpdate() {
	if runtime.GOOS != "windows" || a.bridge == nil {
		return
	}
	a.bridge.PauseForUpdate()
}

// resumeBridgeAfterUpdate undoes pauseBridgeForUpdate when the app keeps
// running after an update attempt.
func (a *App) resumeBridgeAfterUpdate(wasRunning bool) {
	if runtime.GOOS != "windows" || a.bridge == nil {
		return
	}
	a.bridge.Resume()
	if !wasRunning {
		return
	}
	go func() {
		_ = a.bridge.Start()
		if c := a.ctx; c != nil {
			c.Post(a.refreshBridgeStatus)
		}
	}()
}

func (a *App) maybeAutoCheckUpdate() {
	if !mygo.Updater.Enabled() || a.updateBusy.Peek() {
		return
	}
	if c := a.ctx; c != nil {
		// Check on every start: with automatic updates on, the new version
		// downloads and installs at once; otherwise the top bar shows the
		// update prompt and the user decides when to install it.
		c.Post(func() { a.checkForUpdates() })
	}
}

func (a *App) startMaintenance() {
	a.enforceCacheLimit()
	a.refreshCacheSize()
	a.runCacheJanitor()
	a.maybeAutoCheckUpdate()
}
