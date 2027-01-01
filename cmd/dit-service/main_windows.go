// dit-service is a per-owner Windows SCM service. It never opens the user's
// database, resolves a user-provided home, or accepts commands to launch programs.
package main

import (
	"dit/internal/kernel/mihomo"
	"dit/internal/kernel/remote"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 3 {
		return errors.New("expected install, remove or serve and owner SID")
	}
	sid, err := windows.StringToSid(os.Args[2])
	if err != nil {
		return err
	}
	owner := sid.String()
	name := remote.ServiceName(owner)
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return err
	}
	dir := filepath.Join(base, name)
	if os.Args[1] == "serve" {
		return svc.Run(name, &host{owner, filepath.Join(dir, "runtime")})
	}
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !token.IsElevated() || user.User.Sid.String() != owner {
		return errors.New("service owner must match the elevated user")
	}
	scm, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer scm.Disconnect()
	exe := filepath.Join(dir, "dit-service.exe")
	switch os.Args[1] {
	case "install":
		if err := stage(dir, exe); err != nil {
			return err
		}
		service, err := scm.CreateService(name, exe, mgr.Config{DisplayName: "dit TUN (" + owner + ")", StartType: mgr.StartAutomatic}, "serve", owner)
		if err != nil {
			return err
		}
		defer service.Close()
		err = service.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: time.Second}, {Type: mgr.ServiceRestart, Delay: 5 * time.Second}, {Type: mgr.NoAction}}, 86400)
		if err == nil {
			err = service.Start()
		}
		if err == nil {
			err = waitState(service, svc.Running)
		}
		if err != nil {
			service.Delete()
		}
		return err
	case "remove":
		service, err := scm.OpenService(name)
		if err != nil {
			return err
		}
		defer service.Close()
		if _, err = service.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return err
		}
		if err = waitState(service, svc.Stopped); err != nil {
			return err
		}
		if err = service.Delete(); err != nil {
			return err
		}
		// Retain cached provider assets for a later installation.
		_ = os.Remove(exe)
		return nil
	default:
		return errors.New("unsupported service operation")
	}
}

func stage(dir, exe string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	if err = windows.CreateDirectory(path, &sa); err != nil {
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return err
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			return err
		}
		if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
			nil, nil, dacl, nil); err != nil {
			return err
		}
	}
	attrs, err := windows.GetFileAttributes(path)
	if err != nil {
		return err
	}
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("invalid service directory")
	}
	src, err := os.Executable()
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, "install-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	return os.Rename(out.Name(), exe)
}

func waitState(s *mgr.Service, want svc.State) error {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		state, err := s.Query()
		if err != nil {
			return err
		}
		if state.State == want {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("service transition timed out")
}

type host struct{ owner, root string }

func (h *host) Execute(_ []string, commands <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	if os.MkdirAll(h.root, 0700) != nil {
		return false, 1
	}
	listener, err := remote.Listen(h.owner)
	if err != nil {
		return false, 2
	}
	defer listener.Close()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- running
	// Exactly one session owns mihomo's process-wide listeners. Wait for
	// shutdown and outstanding calls before accepting the next client.
	var active net.Conn
	accepted := make(chan net.Conn)
	finished := make(chan struct{}, 1)
	quit := make(chan struct{})
	defer close(quit)
	accept := func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				select {
				case <-quit:
					return
				case <-time.After(100 * time.Millisecond):
					continue
				}
			}
			select {
			case accepted <- c:
			case <-quit:
				c.Close()
			}
			return
		}
	}
	go accept()
	for {
		select {
		case c := <-accepted:
			active = c
			go func() { remote.Serve(c, mihomo.NewEmbeddedEngine(h.root)); finished <- struct{}{} }()
		case <-finished:
			active = nil
			go accept()
		case cmd := <-commands:
			switch cmd.Cmd {
			case svc.Interrogate:
				status <- running
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending, WaitHint: 10000}
				if active != nil {
					active.Close()
					select {
					case <-finished:
					case <-time.After(8 * time.Second):
					}
				}
				return false, 0
			}
		}
	}
}
