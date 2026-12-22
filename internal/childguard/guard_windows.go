//go:build windows

package childguard

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// New creates a Job Object configured to kill its members when the last
// handle closes, i.e. when the navi process exits for any reason.
func New() (*Guard, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &Guard{handle: uintptr(h)}, nil
}

// Attach puts p into the guard's job.
func (g *Guard) Attach(p *os.Process) error {
	if g == nil || g.handle == 0 || p == nil {
		return nil
	}
	ph, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(p.Pid),
	)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ph)
	return windows.AssignProcessToJobObject(windows.Handle(g.handle), ph)
}

func (g *Guard) Close() error {
	if g == nil || g.handle == 0 {
		return nil
	}
	err := windows.CloseHandle(windows.Handle(g.handle))
	g.handle = 0
	return err
}
