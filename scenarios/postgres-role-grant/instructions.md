# Fix a Missing SELECT Grant in PostgreSQL

The terminal opens `psql` connected to the `lab` database as `student`.

The role `reporter` should be able to read the `orders` table, but queries fail with a permission error.

## Tasks

1. Check the current privileges:
   ```sql
   \dp orders
   ```
2. Grant `SELECT` on `orders` to `reporter`.
3. Do not grant `INSERT`, `UPDATE` or `DELETE`.
4. Click **Check** to verify your work.
