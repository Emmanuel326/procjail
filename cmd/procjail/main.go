package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

var (
	readWrite   bool
	memoryLimit string
)

func main() {
	flag.BoolVar(&readWrite, "rw", false, "Make root filesystem writable")
	flag.StringVar(&memoryLimit, "memory", "", "Memory limit (e.g., 64M, 512M, 1G)")

	/*
	 * KERNEL TRUTH: The "Re-Execution" Pattern
	 * Linux doesn't have a 'syscall.CreateContainer()'. We must fork the current
	 * process into new namespaces. By re-executing our own binary with a hidden
	 * flag (__procjail_child__), we ensure a clean slate for the jail's PID 1.
	 */
	if len(os.Args) > 1 && os.Args[1] == "__procjail_child__" {
		runInsideJail()
		return
	}

	flag.Parse()
	args := flag.Args()

	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: procjail [--rw] [--memory 512M] <command> [args...]\n")
		os.Exit(1)
	}

	launchJail(args)
}

func launchJail(userArgs []string) {
	self, _ := filepath.Abs(os.Args[0])

	// ... Cgroup setup logic ...
	// (Skipping for brevity, but crucial for resource isolation)

	args := append([]string{"__procjail_child__"}, userArgs...)
	if readWrite {
		// Insert --rw before the user command
		args = append([]string{"__procjail_child__", "--rw"}, userArgs...)
	}

	cmd := exec.Command(self, args...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin

	/*
	 * THE MAGIC: CLONE FLAGS
	 * NEWPID: Provides a private PID tree (starts at 1).
	 * NEWUTS: Allows setting a private hostname.
	 * NEWNS:  Provides a private mount table.
	 * NOTE: Without NEWNS, mounting /proc inside the jail would corrupt the host's /proc.
	 */
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWPID | syscall.CLONE_NEWUTS | syscall.CLONE_NEWNS,
	}

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start jail: %v\n", err)
		os.Exit(1)
	}

	// Wait for the jail (and its PID 1) to finish
	_ = cmd.Wait()
}

func runInsideJail() {
	// Logic to handle flag offset if --rw is present
	isReadWrite := false
	cmdIdx := 2
	if len(os.Args) > 2 && os.Args[2] == "--rw" {
		isReadWrite = true
		cmdIdx = 3
	}

	/*
	 * SIDE EFFECT: Mount Propagation
	 * By default, mounts are 'shared'. If we mount /proc here, it might leak to the host.
	 * MS_PRIVATE ensures that what happens in this jail, stays in this jail.
	 */
	syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, "")

	/*
	 * SYSTEM REQUIREMENT: /proc
	 * 'ps' and other tools don't actually talk to the kernel for process lists;
	 * they read /proc. Since we are in a NEWPID namespace, mounting a fresh /proc
	 * allows 'ps' to only see processes inside this jail.
	 */
	syscall.Mount("proc", "/proc", "proc", 0, "")
	defer syscall.Unmount("/proc", syscall.MNT_DETACH)

	/*
	 * THE SUBREAPER CONTRACT
	 * In a jail, if a process forks and the parent dies, the child is orphaned.
	 * Ordinarily, it would be re-parented to the system's init (PID 1).
	 * We must tell the kernel WE are the new daddy (subreaper) for orphans here.
	 */
	syscall.Prctl(syscall.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)

	// Remount Root as Read-Only for security (unless --rw is passed)
	if !isReadWrite {
		syscall.Mount("", "/", "", syscall.MS_REMOUNT|syscall.MS_RDONLY|syscall.MS_BIND, "")
	}

	userCmd := exec.Command(os.Args[cmdIdx], os.Args[cmdIdx+1:]...)
	userCmd.Stdout, userCmd.Stderr, userCmd.Stdin = os.Stdout, os.Stderr, os.Stdin

	// Create a new Process Group so we can kill all subprocesses at once later
	userCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := userCmd.Start(); err != nil {
		os.Exit(1)
	}

	childPid := userCmd.Process.Pid
	handleSignalsAndReap(childPid)
}

func handleSignalsAndReap(mainChildPid int) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	mainExitStatus := 0

	/*
	 * THE REAPER LOOP: Preventing Zombies
	 * When a process ends, it becomes a 'zombie' until its parent calls wait().
	 * As PID 1, we must loop infinitely, reaping any process that dies.
	 */
	for {
		select {
		case sig := <-sigCh:
			// Forward signals to the entire process group (the negative PID trick)
			_ = syscall.Kill(-mainChildPid, sig.(syscall.Signal))
		default:
			var ws syscall.WaitStatus
			// Wait4 with WNOHANG: "Tell me if anyone died, but don't block if they haven't."
			pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)

			if err == syscall.ECHILD {
				// No more children? The jail is empty. Shutdown.
				os.Exit(mainExitStatus)
			}

			if pid <= 0 {
				time.Sleep(50 * time.Millisecond) // Don't burn the CPU
				continue
			}

			// If the main user command died, we start the jail shutdown
			if pid == mainChildPid {
				if ws.Signaled() {
					mainExitStatus = 128 + int(ws.Signal())
				} else {
					mainExitStatus = ws.ExitStatus()
				}
				// Cleanup: Send SIGTERM to any remaining orphans
				_ = syscall.Kill(-1, syscall.SIGTERM)
			}
		}
	}
}
