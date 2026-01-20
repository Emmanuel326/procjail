# procjail

procjail is a small Go-based tool for running processes in isolated Linux namespaces
with explicit cgroup resource limits.

## Why this exists

This project exists to understand and reproduce common Day-2 infrastructure failures
related to containers, such as:

- Out-of-memory kills
- Broken signal handling
- PID 1 behavior
- Misleading process visibility

This is **not** a container runtime and does not aim to replace Docker or Kubernetes.

## Non-goals

- Image management
- Networking beyond basic isolation
- Production-grade security hardening

