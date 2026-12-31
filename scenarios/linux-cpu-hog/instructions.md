# Find and Stop a CPU-Hogging Process

The host feels slow and a background process is using the CPU.

## Tasks

1. List processes and their CPU usage:
   ```bash
   ps aux --sort=-%cpu | head
   ```
2. Identify the process that keeps the CPU busy. Its command line contains `cpu-hog`.
3. Stop that process.
4. Click **Check** to verify your work.
