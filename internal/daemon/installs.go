package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/install"
	"github.com/EasyTidy/MeowFlixEmby/internal/tray"
)

// Start-method management for the settings page (Windows only).

func (d *Daemon) installOptions() install.Options {
	exe, _ := os.Executable()
	return install.Options{
		Exe:       exe,
		Config:    d.opts.ConfigPath,
		AsService: d.opts.Mode == ModeService,
		Icon:      tray.Icon(d.iconStyleLocked()),
	}
}

func (d *Daemon) iconStyleLocked() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.iconStyle()
}

// InstallStatus implements ui.Backend.
func (d *Daemon) InstallStatus() install.Status {
	st := install.Get(d.installOptions())
	return st
}

// IsService reports whether this process is the Windows service.
func (d *Daemon) IsService() bool { return d.opts.Mode == ModeService }

// InstallAction implements ui.Backend: it returns a message in lang.
func (d *Daemon) InstallAction(ctx context.Context, action, lang string) (string, error) {
	msg, err := d.installAction(ctx, action)
	if err != nil {
		return "", errors.New(i18n.ErrorIn(err, lang))
	}
	return msg.In(lang), nil
}

// joinMsg concatenates sentences, each translated when rendered.
func joinMsg(parts []string) i18n.Msg {
	format := ""
	args := make([]any, len(parts))
	for i, p := range parts {
		format += "%s"
		args[i] = i18n.M(p)
	}
	return i18n.M(format, args...)
}

func (d *Daemon) installAction(ctx context.Context, action string) (i18n.Msg, error) {
	o := d.installOptions()
	st := install.Get(o)
	if !st.Supported {
		return i18n.Msg{}, install.ErrUnsupported
	}
	d.log.Info("start-method action", slog.String("action", action))
	switch action {
	case "autostart-install":
		if st.Service.Installed {
			return i18n.Msg{}, i18n.Errorf("已安装 Windows 服务。开机自启和服务二选一，请先卸载服务")
		}
		if err := install.InstallAutostart(o); err != nil {
			return i18n.Msg{}, err
		}
		return i18n.M("已添加开机自启：登录 Windows 后在后台自动运行（无控制台窗口）。"), nil
	case "autostart-uninstall":
		if err := install.UninstallAutostart(o); err != nil {
			return i18n.Msg{}, err
		}
		return i18n.M("已移除开机自启。"), nil
	case "shortcut-create":
		if err := install.CreateShortcut(o); err != nil {
			return i18n.Msg{}, err
		}
		return i18n.M("已在桌面创建快捷方式「MeowFlixEmby」：双击打开设置页（未运行时会先启动）。"), nil
	case "shortcut-remove":
		if err := install.RemoveShortcut(o); err != nil {
			return i18n.Msg{}, err
		}
		return i18n.M("已删除桌面快捷方式。"), nil
	case "service-install", "service-start":
		return d.handOverToService(o, st, action == "service-install")
	case "service-stop", "service-uninstall":
		return d.stopService(o, action == "service-uninstall")
	}
	return i18n.Msg{}, fmt.Errorf("unknown action %q", action)
}

// handOverToService installs and/or starts the service, then stops this
// console instance so the service (which waits for it) takes over, and
// reopens the settings page once the service is up.
func (d *Daemon) handOverToService(o install.Options, st install.Status, installIt bool) (i18n.Msg, error) {
	if d.IsService() {
		return i18n.Msg{}, i18n.Errorf("当前已经以 Windows 服务运行")
	}
	if installIt && st.Service.Installed {
		return i18n.Msg{}, i18n.Errorf("Windows 服务已安装")
	}
	if !installIt && !st.Service.Installed {
		return i18n.Msg{}, i18n.Errorf("Windows 服务尚未安装")
	}
	steps := "start"
	if installIt {
		steps = "install,start"
	}
	if err := install.RunElevated(o.Exe, []string{"-service", steps, "-config", o.Config}); err != nil {
		if errors.Is(err, install.ErrCancelled) {
			return i18n.Msg{}, i18n.Errorf("已取消：需要管理员权限才能安装或启动服务")
		}
		return i18n.Msg{}, err
	}
	parts := []string{"Windows 服务已启动。"}
	if installIt {
		parts[0] = "已安装并启动 Windows 服务（开机自动运行，无需登录）。"
	}
	if st.Autostart.Installed && st.Autostart.PointsHere {
		if err := install.UninstallAutostart(o); err == nil {
			parts = append(parts, "开机自启已移除（与服务二选一）。")
		}
	}
	// Hand over: the service waits until this process exits.
	if err := install.SpawnDetached(o.Exe, "-settings", "-config", o.Config, "-after", strconv.Itoa(os.Getpid())); err != nil {
		d.log.Warn("cannot schedule reopening the settings page", slog.String("err", err.Error()))
	}
	go func() {
		time.Sleep(time.Second) // let the HTTP response go out first
		d.log.Info("handing over to the Windows service")
		d.Quit()
	}()
	parts = append(parts, "当前进程即将退出，设置页会在服务就绪后重新打开。")
	return joinMsg(parts), nil
}

// stopService stops (and optionally uninstalls) the service. From inside the
// service this stops ourselves, so it runs after the response is sent.
func (d *Daemon) stopService(o install.Options, uninstallIt bool) (i18n.Msg, error) {
	if d.IsService() {
		go func() {
			time.Sleep(time.Second)
			var err error
			if uninstallIt {
				err = install.UninstallService()
			} else {
				err = install.StopService()
			}
			if err != nil {
				d.log.Error("service control failed", slog.String("err", err.Error()))
			}
		}()
		if uninstallIt {
			return i18n.M("服务正在卸载，MeowFlixEmby 即将停止。之后双击 meowflix.exe 可以普通方式运行，或在设置中添加开机自启。"), nil
		}
		return i18n.M("服务即将停止，设置页会断开。双击 meowflix.exe 可重新打开（会以普通方式运行）。"), nil
	}
	steps := "stop"
	if uninstallIt {
		steps = "uninstall"
	}
	if err := install.RunElevated(o.Exe, []string{"-service", steps, "-config", o.Config}); err != nil {
		if errors.Is(err, install.ErrCancelled) {
			return i18n.Msg{}, i18n.Errorf("已取消：需要管理员权限")
		}
		return i18n.Msg{}, err
	}
	if uninstallIt {
		return i18n.M("Windows 服务已卸载。"), nil
	}
	return i18n.M("Windows 服务已停止。"), nil
}
