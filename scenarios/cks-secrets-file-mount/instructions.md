# Migrate Hardcoded Credentials to a Read-Only Mounted Secret

**Exam:** CKS | **Domain:** Secrets Management | **Cluster:** 1 node (`controlplane`)

## Tasks
1. In namespace `vault-lab`, create Secret `db-credentials` with key `password` set to `S3cur3P@ss!`.
2. Update Deployment `billing` in `vault-lab`:
   - Remove the plain-text `DB_PASSWORD` environment variable.
   - Mount Secret `db-credentials` as a read-only volume at `/etc/secrets`.
3. Verify `billing` is `Running` and `Ready`.
