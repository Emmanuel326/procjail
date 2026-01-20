package main

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

func main() {
	fmt.Printf("PID inside jail: %d\n", os.Getpid())

	// Spawn children that exit quickly
	for i := 0; i < 3; i++ {
		cmd := exec.Command("sh", "-c", "sleep 1")
		if err := cmd.Start(); err != nil {
			fmt.Println("failed to start child:", err)
		}
	}

	fmt.Println("Spawned children, waiting...")
	time.Sleep(2 * time.Second)

	fmt.Println("Exiting PID 1")
}

