package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	fmt.Printf("PID inside jail: %d\n", os.Getpid())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		sig := <-sigCh
		fmt.Println("Received signal:", sig)
		fmt.Println("Cleaning up...")
		time.Sleep(1 * time.Second)
		fmt.Println("Exiting cleanly")
		os.Exit(0)
	}()

	fmt.Println("Running... send SIGTERM to procjail")
	for {
		time.Sleep(1 * time.Second)
	}
}

