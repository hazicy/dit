package remote

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func ServiceName(sid string) string { return "DitKernel-" + sid }
func pipeName(sid string) string    { return `\\.\pipe\` + ServiceName(sid) + "-v1" }

func Listen(sid string) (net.Listener, error) {
	// No FILE_CREATE_PIPE_INSTANCE for the interactive account.
	return winio.ListenPipe(pipeName(sid), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;0x12019b;;;" + sid + ")"})
}

func DialService(ctx context.Context) (net.Conn, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(scm)
	name, err := windows.UTF16PtrFromString(ServiceName(sid))
	if err != nil {
		return nil, err
	}
	h, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return nil, err
	}
	service := mgr.Service{Handle: h}
	defer service.Close()
	for {
		state, err := service.Query()
		if err != nil {
			return nil, err
		}
		if state.State == svc.Running {
			conn, err := dialVerified(ctx, pipeName(sid), state.ProcessId)
			if err == nil {
				return conn, nil
			}
			if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				return nil, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("TUN 服务未就绪，请检查或重新安装服务")
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func dialVerified(ctx context.Context, path string, expectedPID uint32) (net.Conn, error) {
	conn, err := winio.DialPipeAccess(ctx, path, windows.GENERIC_READ|windows.FILE_WRITE_DATA)
	if err != nil {
		return nil, err
	}
	var pid uint32
	file, ok := conn.(interface{ Fd() uintptr })
	if !ok || windows.GetNamedPipeServerProcessId(windows.Handle(file.Fd()), &pid) != nil || pid != expectedPID || pid == 0 {
		conn.Close()
		return nil, errors.New("TUN 服务进程身份校验失败")
	}
	return conn, nil
}
