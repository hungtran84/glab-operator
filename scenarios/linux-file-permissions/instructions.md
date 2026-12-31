# Fix File Permissions on a Linux Host

The file `app.conf` in your home directory is readable and writable by everyone.

## Tasks

1. Inspect the current permissions:
   ```bash
   ls -l ~/app.conf
   ```
2. Change the permissions so that only the owner can read and write the file (mode `600`).
3. Confirm the owner is `student` and the mode is `-rw-------`.
4. Click **Check** to verify your work.
