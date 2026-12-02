//go:build windows

package term

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// localShell is PowerShell 7 when installed, else Windows PowerShell, else
// cmd.exe.
func localShell() (string, []string) {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, []string{"-NoLogo"}
		}
	}
	if c := os.Getenv("ComSpec"); c != "" {
		return c, nil
	}
	return `C:\Windows\System32\cmd.exe`, nil
}

// winProc is a process attached to a ConPTY (Windows 10 1809 and later,
// the same floor as WebView2).
type winProc struct {
	console windows.Handle
	in      *os.File // our end of the input pipe
	out     *os.File // our end of the output pipe
	process windows.Handle

	closeOnce sync.Once
	code      chan int
}

// Windows consoles are UTF-16; there is no locale to set.
func defaultUTF8Locale() string { return "" }

// withPrompt leaves PowerShell and cmd as they are: Davish's prompt is for
// bash and zsh.
func (s *Service) withPrompt(_ string, args, env []string) ([]string, []string) { return args, env }

func startLocal(name string, args []string, dir string, env []string, cols, rows int) (localProc, error) {
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, fmt.Errorf("input pipe: %w", err)
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		closeHandles(inRead, inWrite)
		return nil, fmt.Errorf("output pipe: %w", err)
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(coord(cols, rows), inRead, outWrite, 0, &console)
	// The pseudo console holds its own copies of these two ends.
	closeHandles(inRead, outWrite)
	if err != nil {
		closeHandles(inWrite, outRead)
		return nil, fmt.Errorf("create pseudo console: %w", err)
	}

	process, err := spawn(console, name, args, dir, env)
	if err != nil {
		windows.ClosePseudoConsole(console)
		closeHandles(inWrite, outRead)
		return nil, err
	}

	p := &winProc{
		console: console,
		in:      os.NewFile(uintptr(inWrite), "conpty-in"),
		out:     os.NewFile(uintptr(outRead), "conpty-out"),
		process: process,
		code:    make(chan int, 1),
	}
	// The output pipe does not end when the shell exits, only when the pseudo
	// console closes: wait for the process here and close it then, so the
	// reader sees the end.
	go func() {
		p.code <- waitExit(process)
		p.close()
	}()
	return p, nil
}

// spawn starts the shell attached to console, with no handles inherited.
func spawn(console windows.Handle, name string, args []string, dir string, env []string) (windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, fmt.Errorf("attribute list: %w", err)
	}
	defer attrs.Delete()
	// The attribute's value is the HPCON itself, passed where a pointer goes;
	// read the handle's bits as one rather than converting a uintptr.
	value := *(*unsafe.Pointer)(unsafe.Pointer(&console)) //nolint:gosec // ConPTY takes the handle value, the documented use
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, value, unsafe.Sizeof(console)); err != nil {
		return 0, fmt.Errorf("attach pseudo console: %w", err)
	}

	si := new(windows.StartupInfoEx)
	si.Cb = uint32(unsafe.Sizeof(*si))
	// Davish has no console of its own; without this the shell could pick up
	// whatever standard handles the app was started with.
	si.Flags = windows.STARTF_USESTDHANDLES
	si.ProcThreadAttributeList = attrs.List()

	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{name}, args...)))
	if err != nil {
		return 0, err
	}
	var cwd *uint16
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return 0, err
		}
	}
	block, err := envBlock(env)
	if err != nil {
		return 0, err
	}

	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false, flags, block, cwd, &si.StartupInfo, &pi); err != nil {
		return 0, fmt.Errorf("start %s: %w", name, err)
	}
	windows.CloseHandle(pi.Thread) //nolint:errcheck,gosec // not needed
	return pi.Process, nil
}

// envBlock is env as CreateProcess wants it: NUL-separated, ending in two NULs.
func envBlock(env []string) (*uint16, error) {
	var b []uint16
	for _, kv := range env {
		u, err := windows.UTF16FromString(kv) // ends with its own NUL
		if err != nil {
			return nil, err
		}
		b = append(b, u...)
	}
	b = append(b, 0)
	return &b[0], nil
}

func waitExit(process windows.Handle) int {
	defer windows.CloseHandle(process) //nolint:errcheck // done with it
	if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
		return -1
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return -1
	}
	return int(int32(code)) //nolint:gosec // exit codes are 32-bit; keep the sign
}

func (p *winProc) Read(b []byte) (int, error) { return p.out.Read(b) }

func (p *winProc) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p *winProc) resize(cols, rows int) error {
	return windows.ResizePseudoConsole(p.console, coord(cols, rows))
}

// close ends the pseudo console, which ends the shell attached to it, then
// our input end; the output end closes once the reader has drained it.
func (p *winProc) close() {
	p.closeOnce.Do(func() {
		windows.ClosePseudoConsole(p.console)
		p.in.Close() //nolint:errcheck,gosec // shutting down
	})
}

func (p *winProc) wait() int {
	code := <-p.code
	p.out.Close() //nolint:errcheck,gosec // the reader has finished
	return code
}

func coord(cols, rows int) windows.Coord {
	return windows.Coord{X: int16(cols), Y: int16(rows)} //nolint:gosec // checkSize keeps both within 1..1000
}

func closeHandles(hs ...windows.Handle) {
	for _, h := range hs {
		windows.CloseHandle(h) //nolint:errcheck,gosec // cleanup
	}
}
