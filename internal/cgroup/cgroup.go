package cgroup

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	cgroupRoot = "/sys/fs/cgroup"
)

// ParseMemoryLimit converts strings like "64M", "1G" to bytes
func ParseMemoryLimit(limit string) (int64, error) {
	if limit == "" {
		return 0, nil
	}

	limit = strings.TrimSpace(limit)
	if len(limit) < 2 {
		return 0, fmt.Errorf("invalid memory limit: %s", limit)
	}

	unitIdx := len(limit) - 1
	unit := strings.ToUpper(string(limit[unitIdx]))
	valueStr := limit[:unitIdx]

	value, err := strconv.ParseInt(valueStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid memory value: %s", valueStr)
	}

	var multiplier int64
	switch unit {
	case "K":
		multiplier = 1024
	case "M":
		multiplier = 1024 * 1024
	case "G":
		multiplier = 1024 * 1024 * 1024
	default:
		return 0, fmt.Errorf("invalid memory unit: %s (use K, M, or G)", unit)
	}

	return value * multiplier, nil
}

func Create(name string, memoryBytes int64) (string, error) {
	cgroupPath := filepath.Join(cgroupRoot, "procjail", name)

	if err := os.MkdirAll(cgroupPath, 0755); err != nil {
		return "", fmt.Errorf("failed to create cgroup: %w", err)
	}

	if memoryBytes > 0 {
		memoryMaxPath := filepath.Join(cgroupPath, "memory.max")
		if err := os.WriteFile(memoryMaxPath, []byte(fmt.Sprintf("%d", memoryBytes)), 0644); err != nil {
			return "", fmt.Errorf("failed to set memory.max: %w", err)
		}
	}

	return cgroupPath, nil
}

func AddProcess(cgroupPath string, pid int) error {
	procsPath := filepath.Join(cgroupPath, "cgroup.procs")
	if err := os.WriteFile(procsPath, []byte(fmt.Sprintf("%d", pid)), 0644); err != nil {
		return fmt.Errorf("failed to add process to cgroup: %w", err)
	}
	return nil
}

func Cleanup(cgroupPath string) error {
	return os.Remove(cgroupPath)
}
